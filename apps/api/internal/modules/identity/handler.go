package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/synthetix/erp-api/internal/platform/auth"
	"github.com/synthetix/erp-api/internal/platform/cache"
	"github.com/synthetix/erp-api/internal/platform/db"
	"github.com/synthetix/erp-api/internal/platform/httpx"
	"github.com/synthetix/erp-api/internal/platform/rbac"
)

var slugSanitizer = regexp.MustCompile(`[^a-z0-9-]+`)

// Handler exposes HTTP endpoints for authentication, tenant profile/branding, branches, and RBAC.
type Handler struct {
	pool   *pgxpool.Pool
	rdb    *cache.Client
	jwtSvc *auth.Service
}

// NewHandler creates an identity module HTTP handler.
func NewHandler(pool *pgxpool.Pool, rdb *cache.Client, jwtSvc *auth.Service) *Handler {
	return &Handler{pool: pool, rdb: rdb, jwtSvc: jwtSvc}
}

// RegisterRoutes mounts public auth routes, user workspace routes, and tenant-scoped identity routes.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup, authMW, tenantMW, subMW gin.HandlerFunc) {
	authGroup := v1.Group("/auth")
	{
		authGroup.POST("/register", h.register)
		authGroup.POST("/register-tenant", h.registerTenant)
		authGroup.POST("/login", h.login)
		authGroup.POST("/refresh", h.refresh)
		authGroup.GET("/me", authMW, h.me)
	}

	userGroup := v1.Group("/tenants", authMW)
	{
		userGroup.GET("", h.listTenants)
		userGroup.POST("", h.createTenant)
	}

	idGroup := v1.Group("/identity", authMW, tenantMW)
	{
		idGroup.GET("/tenant", rbac.RequirePermission("identity.users.read"), h.getTenantProfile)
		idGroup.PUT("/tenant", rbac.RequirePermission("identity.tenant.write"), h.updateTenantProfile)
		idGroup.POST("/tenant/offboard", rbac.RequirePermission("identity.tenant.write"), h.offboardTenant)

		idGroup.GET("/branches", subMW, rbac.RequirePermission("identity.branches.read"), h.listBranches)
		idGroup.POST("/branches", subMW, rbac.RequirePermission("identity.branches.write"), h.createBranch)
		idGroup.PATCH("/branches/:id", subMW, rbac.RequirePermission("identity.branches.write"), h.updateBranch)

		idGroup.GET("/members", subMW, rbac.RequirePermission("identity.users.read"), h.listMembers)
		idGroup.POST("/members", subMW, rbac.RequirePermission("identity.users.write"), h.inviteMember)
		idGroup.GET("/roles", rbac.RequirePermission("identity.users.read"), h.listRoles)
	}
}

type registerReq struct {
	FullName     string `json:"full_name" binding:"required,min=2"`
	Email        string `json:"email" binding:"required,email"`
	Password     string `json:"password" binding:"required,min=8"`
	CompanyName  string `json:"company_name" binding:"required,min=2"`
	Currency     string `json:"currency"`
	Plan         string `json:"plan"`
	Subdomain    string `json:"subdomain"`
	ContactPhone string `json:"contact_phone"`
}

type tenantSummary struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Slug           string    `json:"slug"`
	Subdomain      string    `json:"subdomain"`
	CustomDomain   string    `json:"custom_domain"`
	LogoURL        string    `json:"logo_url"`
	BrandColor     string    `json:"brand_color"`
	Plan           string    `json:"plan"`
	Status         string    `json:"status"`
	Currency       string    `json:"currency"`
	RoleName       string    `json:"role_name"`
	EnabledModules []string  `json:"enabled_modules"`
}

type userSummary struct {
	ID              uuid.UUID `json:"id"`
	Email           string    `json:"email"`
	FullName        string    `json:"full_name"`
	IsPlatformAdmin bool      `json:"is_platform_admin"`
}

type planQuotas struct {
	Plan              string
	MonthlyPriceCents int64
	MaxUsers          int
	MaxBranches       int
	MaxEmployees      int
	MaxProducts       int
}

func resolvePlanQuotas(rawPlan string) planQuotas {
	switch strings.ToLower(strings.TrimSpace(rawPlan)) {
	case "growth":
		return planQuotas{Plan: "growth", MonthlyPriceCents: 4900, MaxUsers: 50, MaxBranches: 10, MaxEmployees: 250, MaxProducts: 5000}
	case "enterprise":
		return planQuotas{Plan: "enterprise", MonthlyPriceCents: 19900, MaxUsers: 500, MaxBranches: 100, MaxEmployees: 5000, MaxProducts: 50000}
	default:
		return planQuotas{Plan: "starter", MonthlyPriceCents: 0, MaxUsers: 10, MaxBranches: 3, MaxEmployees: 50, MaxProducts: 500}
	}
}

func (h *Handler) registerTenant(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if strings.TrimSpace(req.Plan) == "" {
		req.Plan = "growth" // Zero-Touch 14-day Pro/Growth free trial
	}
	h.executeRegistration(c, req, true)
}

func (h *Handler) register(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	h.executeRegistration(c, req, true)
}

func (h *Handler) executeRegistration(c *gin.Context, req registerReq, startTrial bool) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if len(currency) != 3 {
		currency = "USD"
	}
	quotas := resolvePlanQuotas(req.Plan)
	tenantStatus := "active"
	subStatus := "active"
	if startTrial {
		tenantStatus = "trial"
		subStatus = "trialing"
	}

	passHash, err := auth.HashPassword(req.Password)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "hash_error", "failed to hash password")
		return
	}

	slug := makeSlug(req.CompanyName)
	subdomain := sanitizeSubdomain(req.Subdomain)
	if subdomain == "" {
		subdomain = slug
	}

	var user userSummary
	var tenant tenantSummary

	err = db.WithTx(c.Request.Context(), h.pool, func(tx pgx.Tx) error {
		var existingUsers int
		if err := tx.QueryRow(c.Request.Context(), `SELECT COUNT(*) FROM users`).Scan(&existingUsers); err != nil {
			return err
		}
		isFirstAdmin := existingUsers == 0

		if err := tx.QueryRow(c.Request.Context(), `
			INSERT INTO users (email, password_hash, full_name, is_platform_admin)
			VALUES ($1, $2, $3, $4)
			RETURNING id, email, full_name, is_platform_admin
		`, email, passHash, strings.TrimSpace(req.FullName), isFirstAdmin).Scan(
			&user.ID, &user.Email, &user.FullName, &user.IsPlatformAdmin,
		); err != nil {
			return err
		}

		var modulesRaw []byte
		if err := tx.QueryRow(c.Request.Context(), `
			INSERT INTO tenants (
				name, slug, subdomain, plan, status, currency, mrr_cents,
				contact_email, contact_phone, max_users, max_branches, max_employees, max_products,
				current_period_end
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NOW() + INTERVAL '14 days')
			RETURNING id, name, slug, COALESCE(subdomain, ''), COALESCE(custom_domain, ''),
			          logo_url, brand_color, plan, status, currency, enabled_modules
		`, strings.TrimSpace(req.CompanyName), slug, subdomain, quotas.Plan, tenantStatus, currency, quotas.MonthlyPriceCents,
			email, strings.TrimSpace(req.ContactPhone), quotas.MaxUsers, quotas.MaxBranches,
			quotas.MaxEmployees, quotas.MaxProducts,
		).Scan(
			&tenant.ID, &tenant.Name, &tenant.Slug, &tenant.Subdomain, &tenant.CustomDomain,
			&tenant.LogoURL, &tenant.BrandColor, &tenant.Plan, &tenant.Status, &tenant.Currency, &modulesRaw,
		); err != nil {
			return err
		}
		_ = json.Unmarshal(modulesRaw, &tenant.EnabledModules)

		if _, err := tx.Exec(c.Request.Context(), "SELECT set_config('app.current_tenant_id', $1, true)", tenant.ID.String()); err != nil {
			return err
		}

		var planID uuid.UUID
		if err := tx.QueryRow(c.Request.Context(), `SELECT id FROM plans WHERE code = $1 LIMIT 1`, quotas.Plan).Scan(&planID); err == nil {
			if _, err := tx.Exec(c.Request.Context(), `
				INSERT INTO tenant_subscriptions (tenant_id, plan_id, status, current_period_end, grace_period_days)
				VALUES ($1, $2, $3, NOW() + INTERVAL '14 days', 3)
			`, tenant.ID, planID, subStatus); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(c.Request.Context(), `
			INSERT INTO billing_events (tenant_id, event_type, amount_cents, currency, description)
			VALUES ($1, 'subscription_started', $2, $3, $4)
		`, tenant.ID, quotas.MonthlyPriceCents, currency, "14-day free trial started on "+quotas.Plan+" plan"); err != nil {
			return err
		}

		if err := bootstrapTenantTx(c.Request.Context(), tx, tenant.ID, user.ID); err != nil {
			return err
		}
		tenant.RoleName = "Owner"
		return nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			httpx.Error(c, http.StatusConflict, "already_exists", "email, company, or subdomain already registered")
			return
		}
		httpx.Error(c, http.StatusInternalServerError, "register_failed", "could not complete registration")
		return
	}

	accessToken, expiresAt, refreshRaw, err := h.issueTokens(c.Request.Context(), user.ID, user.Email)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "token_error", "failed to issue tokens")
		return
	}

	httpx.Created(c, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshRaw,
		"expires_at":    expiresAt,
		"user":          user,
		"tenants":       []tenantSummary{tenant},
	})
}

func (h *Handler) me(c *gin.Context) {
	userID, _ := auth.UserIDFromContext(c)
	var user userSummary
	if err := h.pool.QueryRow(c.Request.Context(), `
		SELECT id, email, full_name, is_platform_admin FROM users WHERE id = $1
	`, userID).Scan(&user.ID, &user.Email, &user.FullName, &user.IsPlatformAdmin); err != nil {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized", "user not found")
		return
	}
	tenants, _ := h.fetchUserTenants(c.Request.Context(), userID)
	httpx.OK(c, gin.H{
		"user":    user,
		"tenants": tenants,
	})
}

type loginReq struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))

	var user userSummary
	var passHash string
	var active bool
	err := h.pool.QueryRow(c.Request.Context(), `
		SELECT id, email, full_name, is_platform_admin, password_hash, is_active
		FROM users
		WHERE email = $1
	`, email).Scan(&user.ID, &user.Email, &user.FullName, &user.IsPlatformAdmin, &passHash, &active)
	if err != nil || !active || !auth.VerifyPassword(passHash, req.Password) {
		httpx.Error(c, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}

	tenants, err := h.fetchUserTenants(c.Request.Context(), user.ID)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "tenants_lookup_failed", "failed to load workspaces")
		return
	}

	accessToken, expiresAt, refreshRaw, err := h.issueTokens(c.Request.Context(), user.ID, user.Email)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "token_error", "failed to issue tokens")
		return
	}

	httpx.OK(c, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshRaw,
		"expires_at":    expiresAt,
		"user":          user,
		"tenants":       tenants,
	})
}

type refreshReq struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

func (h *Handler) refresh(c *gin.Context) {
	var req refreshReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	tokenHash := auth.HashToken(req.RefreshToken)

	var userID uuid.UUID
	var email string
	var expiresAt time.Time
	var revokedAt *time.Time
	err := h.pool.QueryRow(c.Request.Context(), `
		SELECT rt.user_id, u.email, rt.expires_at, rt.revoked_at
		FROM refresh_tokens rt
		JOIN users u ON u.id = rt.user_id
		WHERE rt.token_hash = $1 AND u.is_active = TRUE
	`, tokenHash).Scan(&userID, &email, &expiresAt, &revokedAt)
	if err != nil || revokedAt != nil || time.Now().UTC().After(expiresAt) {
		httpx.Error(c, http.StatusUnauthorized, "invalid_refresh_token", "refresh token is invalid or expired")
		return
	}

	accessToken, accessExp, err := h.jwtSvc.GenerateAccessToken(userID, email)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "token_error", "failed to issue access token")
		return
	}

	httpx.OK(c, gin.H{
		"access_token": accessToken,
		"expires_at":   accessExp,
	})
}

func (h *Handler) listTenants(c *gin.Context) {
	userID, ok := auth.UserIDFromContext(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized", "user missing")
		return
	}
	tenants, err := h.fetchUserTenants(c.Request.Context(), userID)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to list workspaces")
		return
	}
	httpx.OK(c, tenants)
}

type createTenantReq struct {
	Name      string `json:"name" binding:"required,min=2"`
	Currency  string `json:"currency"`
	Plan      string `json:"plan"`
	Subdomain string `json:"subdomain"`
}

func (h *Handler) createTenant(c *gin.Context) {
	userID, ok := auth.UserIDFromContext(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized", "user missing")
		return
	}
	var req createTenantReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if len(currency) != 3 {
		currency = "USD"
	}
	quotas := resolvePlanQuotas(req.Plan)
	slug := makeSlug(req.Name)
	subdomain := sanitizeSubdomain(req.Subdomain)
	if subdomain == "" {
		subdomain = slug
	}

	var tenant tenantSummary
	err := db.WithTx(c.Request.Context(), h.pool, func(tx pgx.Tx) error {
		var modulesRaw []byte
		if err := tx.QueryRow(c.Request.Context(), `
			INSERT INTO tenants (name, slug, subdomain, plan, status, currency, max_users, max_branches, max_employees, max_products)
			VALUES ($1, $2, $3, $4, 'active', $5, $6, $7, $8, $9)
			RETURNING id, name, slug, COALESCE(subdomain, ''), COALESCE(custom_domain, ''),
			          logo_url, brand_color, plan, status, currency, enabled_modules
		`, strings.TrimSpace(req.Name), slug, subdomain, quotas.Plan, currency,
			quotas.MaxUsers, quotas.MaxBranches, quotas.MaxEmployees, quotas.MaxProducts,
		).Scan(
			&tenant.ID, &tenant.Name, &tenant.Slug, &tenant.Subdomain, &tenant.CustomDomain,
			&tenant.LogoURL, &tenant.BrandColor, &tenant.Plan, &tenant.Status, &tenant.Currency, &modulesRaw,
		); err != nil {
			return err
		}
		_ = json.Unmarshal(modulesRaw, &tenant.EnabledModules)
		if err := bootstrapTenantTx(c.Request.Context(), tx, tenant.ID, userID); err != nil {
			return err
		}
		tenant.RoleName = "Owner"
		return nil
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "create_tenant_failed", "could not create workspace")
		return
	}
	httpx.Created(c, tenant)
}

type tenantUsageDTO struct {
	UsersCount     int `json:"users_count"`
	BranchesCount  int `json:"branches_count"`
	EmployeesCount int `json:"employees_count"`
	ProductsCount  int `json:"products_count"`
	VouchersCount  int `json:"vouchers_count"`
}

type tenantProfileDTO struct {
	ID             uuid.UUID      `json:"id"`
	Name           string         `json:"name"`
	Slug           string         `json:"slug"`
	Subdomain      string         `json:"subdomain"`
	CustomDomain   string         `json:"custom_domain"`
	LogoURL        string         `json:"logo_url"`
	BrandColor     string         `json:"brand_color"`
	ContactEmail   string         `json:"contact_email"`
	ContactPhone   string         `json:"contact_phone"`
	Address        string         `json:"address"`
	TaxID          string         `json:"tax_id"`
	Plan           string         `json:"plan"`
	Status         string         `json:"status"`
	Currency       string         `json:"currency"`
	Timezone       string         `json:"timezone"`
	EnabledModules []string       `json:"enabled_modules"`
	MaxUsers       int            `json:"max_users"`
	MaxBranches    int            `json:"max_branches"`
	MaxEmployees   int            `json:"max_employees"`
	MaxProducts    int            `json:"max_products"`
	Usage          tenantUsageDTO `json:"usage"`
	CreatedAt      time.Time      `json:"created_at"`
}

func (h *Handler) getTenantProfile(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var out tenantProfileDTO
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		var modulesRaw []byte
		if err := tx.QueryRow(c.Request.Context(), `
			SELECT id, name, slug, COALESCE(subdomain, ''), COALESCE(custom_domain, ''),
			       logo_url, brand_color, contact_email, contact_phone, address, tax_id,
			       plan, status, currency, timezone, enabled_modules,
			       max_users, max_branches, max_employees, max_products, created_at
			FROM tenants
			WHERE id = $1
		`, tenantID).Scan(
			&out.ID, &out.Name, &out.Slug, &out.Subdomain, &out.CustomDomain,
			&out.LogoURL, &out.BrandColor, &out.ContactEmail, &out.ContactPhone, &out.Address, &out.TaxID,
			&out.Plan, &out.Status, &out.Currency, &out.Timezone, &modulesRaw,
			&out.MaxUsers, &out.MaxBranches, &out.MaxEmployees, &out.MaxProducts, &out.CreatedAt,
		); err != nil {
			return err
		}
		_ = json.Unmarshal(modulesRaw, &out.EnabledModules)

		return tx.QueryRow(c.Request.Context(), `
			SELECT
				(SELECT COUNT(*) FROM tenant_memberships WHERE tenant_id = $1 AND status = 'active')::int,
				(SELECT COUNT(*) FROM branches WHERE tenant_id = $1)::int,
				(SELECT COUNT(*) FROM employees WHERE tenant_id = $1)::int,
				(SELECT COUNT(*) FROM products WHERE tenant_id = $1)::int,
				(SELECT COUNT(*) FROM journal_entries WHERE tenant_id = $1)::int
		`, tenantID).Scan(
			&out.Usage.UsersCount, &out.Usage.BranchesCount, &out.Usage.EmployeesCount,
			&out.Usage.ProductsCount, &out.Usage.VouchersCount,
		)
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to load tenant profile")
		return
	}
	httpx.OK(c, out)
}

type updateTenantProfileReq struct {
	Name         string `json:"name" binding:"required,min=2"`
	Subdomain    string `json:"subdomain"`
	CustomDomain string `json:"custom_domain"`
	LogoURL      string `json:"logo_url"`
	BrandColor   string `json:"brand_color"`
	ContactEmail string `json:"contact_email"`
	ContactPhone string `json:"contact_phone"`
	Address      string `json:"address"`
	TaxID        string `json:"tax_id"`
	Currency     string `json:"currency"`
	Timezone     string `json:"timezone"`
}

func (h *Handler) updateTenantProfile(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	userID, _ := auth.UserIDFromContext(c)
	var req updateTenantProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	subdomain := sanitizeSubdomain(req.Subdomain)
	var subdomainArg *string
	if subdomain != "" {
		subdomainArg = &subdomain
	}
	customDomain := strings.ToLower(strings.TrimSpace(req.CustomDomain))
	var customDomainArg *string
	if customDomain != "" {
		customDomainArg = &customDomain
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if len(currency) != 3 {
		currency = "USD"
	}
	timezone := strings.TrimSpace(req.Timezone)
	if timezone == "" {
		timezone = "UTC"
	}
	brandColor := strings.TrimSpace(req.BrandColor)
	if brandColor == "" {
		brandColor = "#0f172a"
	}

	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(c.Request.Context(), `
			UPDATE tenants
			SET name = $2,
			    subdomain = COALESCE($3, subdomain),
			    custom_domain = $4,
			    logo_url = $5,
			    brand_color = $6,
			    contact_email = $7,
			    contact_phone = $8,
			    address = $9,
			    tax_id = $10,
			    currency = $11,
			    timezone = $12,
			    updated_at = NOW()
			WHERE id = $1
		`, tenantID, strings.TrimSpace(req.Name), subdomainArg, customDomainArg,
			strings.TrimSpace(req.LogoURL), brandColor, strings.TrimSpace(req.ContactEmail),
			strings.TrimSpace(req.ContactPhone), strings.TrimSpace(req.Address),
			strings.TrimSpace(req.TaxID), currency, timezone,
		); err != nil {
			return err
		}
		_, err := tx.Exec(c.Request.Context(), `
			INSERT INTO audit_logs (tenant_id, actor_id, module, action, entity_type, entity_id)
			VALUES ($1, $2, 'identity', 'tenant.profile_updated', 'tenant', $3)
		`, tenantID, userID, tenantID.String())
		return err
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			httpx.Error(c, http.StatusConflict, "domain_taken", "subdomain or custom domain is already in use")
			return
		}
		httpx.Error(c, http.StatusInternalServerError, "update_failed", "failed to save tenant profile")
		return
	}
	httpx.OK(c, gin.H{"updated": true})
}

type offboardReq struct {
	Reason string `json:"reason" binding:"required,min=3"`
}

func (h *Handler) offboardTenant(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	userID, _ := auth.UserIDFromContext(c)
	var req offboardReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(c.Request.Context(), `
			UPDATE tenants
			SET status = 'archived',
			    archived_at = NOW(),
			    offboarding_reason = $2,
			    updated_at = NOW()
			WHERE id = $1
		`, tenantID, strings.TrimSpace(req.Reason)); err != nil {
			return err
		}
		_, err := tx.Exec(c.Request.Context(), `
			INSERT INTO audit_logs (tenant_id, actor_id, module, action, entity_type, entity_id, metadata)
			VALUES ($1, $2, 'identity', 'tenant.offboarded', 'tenant', $3, jsonb_build_object('reason', $4::text))
		`, tenantID, userID, tenantID.String(), strings.TrimSpace(req.Reason))
		return err
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "offboard_failed", "failed to archive workspace")
		return
	}
	rbac.InvalidateTenantCache(c, h.pool, h.rdb, tenantID)
	httpx.OK(c, gin.H{"status": "archived"})
}

type branchDTO struct {
	ID             uuid.UUID `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Address        string    `json:"address"`
	Phone          string    `json:"phone"`
	Email          string    `json:"email"`
	IsHeadquarters bool      `json:"is_headquarters"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
}

func (h *Handler) listBranches(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	items := make([]branchDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT id, code, name, address, phone, email, is_headquarters, is_active, created_at
			FROM branches
			WHERE tenant_id = $1
			ORDER BY is_headquarters DESC, code ASC
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b branchDTO
			if err := rows.Scan(&b.ID, &b.Code, &b.Name, &b.Address, &b.Phone, &b.Email, &b.IsHeadquarters, &b.IsActive, &b.CreatedAt); err != nil {
				return err
			}
			items = append(items, b)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to load branches")
		return
	}
	httpx.OK(c, items)
}

type createBranchReq struct {
	Code           string `json:"code" binding:"required"`
	Name           string `json:"name" binding:"required,min=2"`
	Address        string `json:"address"`
	Phone          string `json:"phone"`
	Email          string `json:"email"`
	IsHeadquarters bool   `json:"is_headquarters"`
}

var errBranchQuota = errors.New("branch quota reached")

func (h *Handler) createBranch(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var req createBranchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	var out branchDTO
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		var currentCount, maxAllowed int
		if err := tx.QueryRow(c.Request.Context(), `
			SELECT (SELECT COUNT(*) FROM branches WHERE tenant_id = $1)::int,
			       (SELECT max_branches FROM tenants WHERE id = $1)
		`, tenantID).Scan(&currentCount, &maxAllowed); err != nil {
			return err
		}
		if currentCount >= maxAllowed {
			return errBranchQuota
		}

		return tx.QueryRow(c.Request.Context(), `
			INSERT INTO branches (tenant_id, code, name, address, phone, email, is_headquarters)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, code, name, address, phone, email, is_headquarters, is_active, created_at
		`, tenantID, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name),
			strings.TrimSpace(req.Address), strings.TrimSpace(req.Phone), strings.TrimSpace(req.Email), req.IsHeadquarters,
		).Scan(&out.ID, &out.Code, &out.Name, &out.Address, &out.Phone, &out.Email, &out.IsHeadquarters, &out.IsActive, &out.CreatedAt)
	})
	if err != nil {
		if errors.Is(err, errBranchQuota) {
			httpx.Error(c, http.StatusForbidden, "quota_exceeded", "branch limit reached for your current plan")
			return
		}
		if strings.Contains(err.Error(), "duplicate key") {
			httpx.Error(c, http.StatusConflict, "duplicate_branch", "branch code already exists")
			return
		}
		httpx.Error(c, http.StatusBadRequest, "create_failed", "could not create branch")
		return
	}
	httpx.Created(c, out)
}

type updateBranchReq struct {
	IsActive bool `json:"is_active"`
}

func (h *Handler) updateBranch(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	branchID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid_branch_id", "invalid branch uuid")
		return
	}
	var req updateBranchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	err = db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(c.Request.Context(), `
			UPDATE branches SET is_active = $3 WHERE tenant_id = $1 AND id = $2
		`, tenantID, branchID, req.IsActive)
		return err
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "update_failed", "failed to update branch")
		return
	}
	httpx.OK(c, gin.H{"updated": true})
}

func (h *Handler) listMembers(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	type memberRow struct {
		ID       uuid.UUID `json:"id"`
		UserID   uuid.UUID `json:"user_id"`
		Email    string    `json:"email"`
		FullName string    `json:"full_name"`
		RoleID   uuid.UUID `json:"role_id"`
		RoleName string    `json:"role_name"`
		Status   string    `json:"status"`
		JoinedAt time.Time `json:"joined_at"`
	}
	members := make([]memberRow, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT tm.id, u.id, u.email, u.full_name, r.id, r.name, tm.status, tm.joined_at
			FROM tenant_memberships tm
			JOIN users u ON u.id = tm.user_id
			JOIN roles r ON r.id = tm.role_id
			WHERE tm.tenant_id = $1
			ORDER BY tm.joined_at DESC
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m memberRow
			if err := rows.Scan(&m.ID, &m.UserID, &m.Email, &m.FullName, &m.RoleID, &m.RoleName, &m.Status, &m.JoinedAt); err != nil {
				return err
			}
			members = append(members, m)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch members")
		return
	}
	httpx.OK(c, members)
}

type inviteMemberReq struct {
	Email    string `json:"email" binding:"required,email"`
	FullName string `json:"full_name"`
	RoleID   string `json:"role_id" binding:"required,uuid"`
}

var errUserQuota = errors.New("user quota reached")

func (h *Handler) inviteMember(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var req inviteMemberReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	roleID, _ := uuid.Parse(req.RoleID)
	email := strings.ToLower(strings.TrimSpace(req.Email))

	var membershipID uuid.UUID
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		var currentCount, maxAllowed int
		if err := tx.QueryRow(c.Request.Context(), `
			SELECT (SELECT COUNT(*) FROM tenant_memberships WHERE tenant_id = $1 AND status = 'active')::int,
			       (SELECT max_users FROM tenants WHERE id = $1)
		`, tenantID).Scan(&currentCount, &maxAllowed); err != nil {
			return err
		}
		if currentCount >= maxAllowed {
			return errUserQuota
		}

		var userID uuid.UUID
		err := tx.QueryRow(c.Request.Context(), `SELECT id FROM users WHERE email = $1`, email).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			name := strings.TrimSpace(req.FullName)
			if name == "" {
				name = strings.Split(email, "@")[0]
			}
			tmpHash, hashErr := auth.HashPassword(uuid.NewString())
			if hashErr != nil {
				return hashErr
			}
			if err := tx.QueryRow(c.Request.Context(), `
				INSERT INTO users (email, password_hash, full_name)
				VALUES ($1, $2, $3)
				RETURNING id
			`, email, tmpHash, name).Scan(&userID); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}

		return tx.QueryRow(c.Request.Context(), `
			INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status)
			VALUES ($1, $2, $3, 'active')
			RETURNING id
		`, tenantID, userID, roleID).Scan(&membershipID)
	})
	if err != nil {
		if errors.Is(err, errUserQuota) {
			httpx.Error(c, http.StatusForbidden, "quota_exceeded", "user seat limit reached for your current plan")
			return
		}
		if strings.Contains(err.Error(), "duplicate key") {
			httpx.Error(c, http.StatusConflict, "member_exists", "user is already a member of this workspace")
			return
		}
		httpx.Error(c, http.StatusBadRequest, "invite_failed", "could not add member to workspace")
		return
	}
	httpx.Created(c, gin.H{"id": membershipID, "email": email})
}

func (h *Handler) listRoles(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	type roleRow struct {
		ID          uuid.UUID `json:"id"`
		Name        string    `json:"name"`
		Description string    `json:"description"`
		IsSystem    bool      `json:"is_system"`
	}
	roles := make([]roleRow, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT id, name, description, is_system
			FROM roles
			WHERE tenant_id = $1
			ORDER BY is_system DESC, name ASC
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r roleRow
			if err := rows.Scan(&r.ID, &r.Name, &r.Description, &r.IsSystem); err != nil {
				return err
			}
			roles = append(roles, r)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch roles")
		return
	}
	httpx.OK(c, roles)
}

func (h *Handler) fetchUserTenants(ctx context.Context, userID uuid.UUID) ([]tenantSummary, error) {
	tenants := make([]tenantSummary, 0)
	err := db.WithUserTx(ctx, h.pool, userID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT t.id, t.name, t.slug, COALESCE(t.subdomain, ''), COALESCE(t.custom_domain, ''),
			       t.logo_url, t.brand_color, t.plan, t.status, t.currency, r.name, t.enabled_modules
			FROM tenant_memberships tm
			JOIN tenants t ON t.id = tm.tenant_id
			JOIN roles r ON r.id = tm.role_id
			WHERE tm.user_id = $1 AND tm.status = 'active'
			ORDER BY t.created_at ASC
		`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item tenantSummary
			var modulesRaw []byte
			if err := rows.Scan(
				&item.ID, &item.Name, &item.Slug, &item.Subdomain, &item.CustomDomain,
				&item.LogoURL, &item.BrandColor, &item.Plan, &item.Status, &item.Currency,
				&item.RoleName, &modulesRaw,
			); err != nil {
				return err
			}
			_ = json.Unmarshal(modulesRaw, &item.EnabledModules)
			tenants = append(tenants, item)
		}
		return rows.Err()
	})
	return tenants, err
}

func (h *Handler) issueTokens(ctx context.Context, userID uuid.UUID, email string) (string, time.Time, string, error) {
	accessToken, expiresAt, err := h.jwtSvc.GenerateAccessToken(userID, email)
	if err != nil {
		return "", time.Time{}, "", err
	}
	rawRefresh, hashRefresh, refreshExp, err := h.jwtSvc.GenerateRefreshToken()
	if err != nil {
		return "", time.Time{}, "", err
	}
	if _, err := h.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, userID, hashRefresh, refreshExp); err != nil {
		return "", time.Time{}, "", err
	}
	return accessToken, expiresAt, rawRefresh, nil
}

// bootstrapTenantTx sets RLS context for a newly created tenant and seeds default RBAC roles,
// Headquarters branch, Chart of Accounts, and a primary warehouse so the workspace is immediately usable.
func bootstrapTenantTx(ctx context.Context, tx pgx.Tx, tenantID, ownerUserID uuid.UUID) error {
	if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant_id', $1, true)", tenantID.String()); err != nil {
		return err
	}

	var ownerRoleID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO roles (tenant_id, name, description, is_system)
		VALUES ($1, 'Owner', 'Full access to all ERP modules and tenant settings', TRUE)
		RETURNING id
	`, tenantID).Scan(&ownerRoleID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO role_permissions (role_id, permission_id)
		SELECT $1, id FROM permissions
	`, ownerRoleID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO roles (tenant_id, name, description, is_system)
		VALUES
			($1, 'Accountant', 'Manage chart of accounts and journal vouchers', TRUE),
			($1, 'HR Manager', 'Manage employees, attendance, and payroll', TRUE),
			($1, 'Warehouse Manager', 'Manage products, warehouses, and stock movements', TRUE)
	`, tenantID); err != nil {
		return err
	}

	// Grant default module permissions to each built-in system role.
	if _, err := tx.Exec(ctx, `
		INSERT INTO role_permissions (role_id, permission_id)
		SELECT r.id, p.id
		FROM roles r
		JOIN permissions p ON (
			(r.name = 'Accountant' AND (p.module = 'accounting' OR p.code = 'identity.users.read'))
			OR (r.name = 'HR Manager' AND (p.module = 'hrm' OR p.code = 'identity.users.read'))
			OR (r.name = 'Warehouse Manager' AND (p.module = 'inventory' OR p.code = 'identity.users.read'))
		)
		WHERE r.tenant_id = $1
		ON CONFLICT DO NOTHING
	`, tenantID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status)
		VALUES ($1, $2, $3, 'active')
	`, tenantID, ownerUserID, ownerRoleID); err != nil {
		return err
	}

	var hqBranchID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO branches (tenant_id, code, name, is_headquarters)
		VALUES ($1, 'HQ', 'Headquarters', TRUE)
		RETURNING id
	`, tenantID).Scan(&hqBranchID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO accounts (tenant_id, code, name, type)
		VALUES
			($1, '1000', 'Cash & Bank', 'asset'),
			($1, '1200', 'Accounts Receivable', 'asset'),
			($1, '1400', 'Inventory Asset', 'asset'),
			($1, '2000', 'Accounts Payable', 'liability'),
			($1, '3000', 'Owner Equity', 'equity'),
			($1, '4000', 'Sales Revenue', 'revenue'),
			($1, '5000', 'Operating Expenses', 'expense')
	`, tenantID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO warehouses (tenant_id, branch_id, code, name, location)
		VALUES ($1, $2, 'WH-MAIN', 'Main Warehouse', 'Headquarters')
	`, tenantID, hqBranchID); err != nil {
		return err
	}

	return nil
}

func makeSlug(name string) string {
	base := sanitizeSubdomain(name)
	if base == "" {
		base = "company"
	}
	return base + "-" + uuid.NewString()[:6]
}

func sanitizeSubdomain(raw string) string {
	base := strings.ToLower(strings.TrimSpace(raw))
	base = slugSanitizer.ReplaceAllString(base, "-")
	return strings.Trim(base, "-")
}
