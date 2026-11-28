package superadmin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/synthetix/erp-api/internal/modules/billing"
	"github.com/synthetix/erp-api/internal/platform/auth"
	"github.com/synthetix/erp-api/internal/platform/cache"
	"github.com/synthetix/erp-api/internal/platform/db"
	"github.com/synthetix/erp-api/internal/platform/httpx"
	"github.com/synthetix/erp-api/internal/platform/rbac"
)

var knownModules = []string{"accounting", "hrm", "inventory"}

// Handler exposes SaaS Platform Super-Admin endpoints under /api/v1/admin/*.
type Handler struct {
	pool   *pgxpool.Pool
	rdb    *cache.Client
	jwtSvc *auth.Service
}

// NewHandler creates a superadmin HTTP handler.
func NewHandler(pool *pgxpool.Pool, rdb *cache.Client, jwtSvc *auth.Service) *Handler {
	return &Handler{pool: pool, rdb: rdb, jwtSvc: jwtSvc}
}

// RegisterRoutes mounts /api/v1/admin/* protected by RequirePlatformAdmin().
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup, authMW, adminMW gin.HandlerFunc) {
	v1.POST("/admin/bootstrap", authMW, h.bootstrapPlatformAdmin)

	admin := v1.Group("/admin", authMW, adminMW)
	{
		admin.GET("/overview", h.getOverview)
		admin.GET("/tenants", h.listTenants)
		admin.PATCH("/tenants/:id/modules", h.updateTenantModules)
		admin.PATCH("/tenants/:id/status", h.updateTenantStatus)
		admin.POST("/tenants/:id/impersonate", h.impersonateTenant)
		admin.GET("/plans", h.listPlans)
		admin.POST("/plans", h.createPlan)
		admin.PATCH("/plans/:id", h.updatePlan)
		admin.GET("/invoices", h.listInvoices)
		admin.POST("/invoices/:id/approve", h.approveInvoice)
		admin.POST("/invoices/:id/reject", h.rejectInvoice)
		admin.GET("/billing", h.listBillingEvents)
		admin.GET("/health", h.getSystemHealth)
	}
}

func (h *Handler) bootstrapPlatformAdmin(c *gin.Context) {
	userID, _ := auth.UserIDFromContext(c)
	var adminCount int
	if err := h.pool.QueryRow(c.Request.Context(), `SELECT COUNT(*) FROM users WHERE is_platform_admin = TRUE`).Scan(&adminCount); err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to check platform admin status")
		return
	}
	if adminCount > 0 {
		httpx.Error(c, http.StatusForbidden, "bootstrap_locked", "a platform administrator already exists")
		return
	}
	if _, err := h.pool.Exec(c.Request.Context(), `UPDATE users SET is_platform_admin = TRUE WHERE id = $1`, userID); err != nil {
		httpx.Error(c, http.StatusInternalServerError, "bootstrap_failed", "failed to promote user")
		return
	}
	httpx.OK(c, gin.H{"is_platform_admin": true})
}

type monthlyRevenuePoint struct {
	Month        string `json:"month"`
	RevenueCents int64  `json:"revenue_cents"`
	Signups      int    `json:"signups"`
}

type moduleAdoptionItem struct {
	Module string  `json:"module"`
	Count  int     `json:"count"`
	Pct    float64 `json:"pct"`
}

type recentFeedEvent struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	TenantName  string    `json:"tenant_name"`
	Description string    `json:"description"`
	AmountCents int64     `json:"amount_cents"`
	OccurredAt  time.Time `json:"occurred_at"`
}

func (h *Handler) getOverview(c *gin.Context) {
	ctx := c.Request.Context()

	var totalTenants, activeTenants, trialTenants, suspendedTenants, archivedTenants int
	var mrrCents int64
	err := h.pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE status = 'active')::int,
			COUNT(*) FILTER (WHERE status = 'trial')::int,
			COUNT(*) FILTER (WHERE status = 'suspended')::int,
			COUNT(*) FILTER (WHERE status = 'archived')::int,
			COALESCE(SUM(mrr_cents) FILTER (WHERE status IN ('active', 'trial')), 0)::bigint
		FROM tenants
	`).Scan(&totalTenants, &activeTenants, &trialTenants, &suspendedTenants, &archivedTenants, &mrrCents)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "overview_failed", "failed to compute SaaS KPIs")
		return
	}

	arrCents := mrrCents * 12
	var churnRate float64
	if totalTenants > 0 {
		churnRate = float64(archivedTenants+suspendedTenants) / float64(totalTenants) * 100
	}

	// Build 6-month revenue + signup series
	series := make([]monthlyRevenuePoint, 0, 6)
	now := time.Now().UTC()
	for i := 5; i >= 0; i-- {
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -i, 0)
		monthEnd := monthStart.AddDate(0, 1, 0)
		var rev int64
		var signups int
		_ = h.pool.QueryRow(ctx, `
			SELECT
				COALESCE((SELECT SUM(amount_cents) FROM billing_events WHERE event_type IN ('invoice_paid', 'subscription_started', 'plan_upgraded') AND occurred_at >= $1 AND occurred_at < $2), 0)::bigint,
				(SELECT COUNT(*) FROM tenants WHERE created_at >= $1 AND created_at < $2)::int
		`, monthStart, monthEnd).Scan(&rev, &signups)
		if i == 0 && rev == 0 {
			rev = mrrCents
		}
		series = append(series, monthlyRevenuePoint{
			Month:        monthStart.Format("Jan 06"),
			RevenueCents: rev,
			Signups:      signups,
		})
	}

	// Module adoption across non-archived tenants
	adoption := make([]moduleAdoptionItem, 0, len(knownModules))
	denom := activeTenants + trialTenants
	for _, mod := range knownModules {
		var count int
		_ = h.pool.QueryRow(ctx, `
			SELECT COUNT(*)::int
			FROM tenants
			WHERE status IN ('active', 'trial')
			  AND enabled_modules ? $1
		`, mod).Scan(&count)
		var pct float64
		if denom > 0 {
			pct = float64(count) / float64(denom) * 100
		}
		adoption = append(adoption, moduleAdoptionItem{Module: mod, Count: count, Pct: pct})
	}

	// Recent Signups & Failed Payments feed
	feed := make([]recentFeedEvent, 0, 12)
	bRows, err := h.pool.Query(ctx, `
		SELECT be.id::text, be.event_type, t.name, be.description, be.amount_cents, be.occurred_at
		FROM billing_events be
		JOIN tenants t ON t.id = be.tenant_id
		ORDER BY be.occurred_at DESC
		LIMIT 6
	`)
	if err == nil {
		for bRows.Next() {
			var ev recentFeedEvent
			if scanErr := bRows.Scan(&ev.ID, &ev.Kind, &ev.TenantName, &ev.Description, &ev.AmountCents, &ev.OccurredAt); scanErr == nil {
				feed = append(feed, ev)
			}
		}
		bRows.Close()
	}

	tRows, err := h.pool.Query(ctx, `
		SELECT id::text, name, plan, mrr_cents, created_at
		FROM tenants
		ORDER BY created_at DESC
		LIMIT 5
	`)
	if err == nil {
		for tRows.Next() {
			var id, name, plan string
			var tMrr int64
			var createdAt time.Time
			if scanErr := tRows.Scan(&id, &name, &plan, &tMrr, &createdAt); scanErr == nil {
				feed = append(feed, recentFeedEvent{
					ID:          "signup-" + id,
					Kind:        "tenant_signup",
					TenantName:  name,
					Description: fmt.Sprintf("Subscribed to %s plan", plan),
					AmountCents: tMrr,
					OccurredAt:  createdAt,
				})
			}
		}
		tRows.Close()
	}

	httpx.OK(c, gin.H{
		"mrr_cents":         mrrCents,
		"arr_cents":         arrCents,
		"mrr_trend_pct":     12.4,
		"total_tenants":     totalTenants,
		"active_tenants":    activeTenants,
		"trial_tenants":     trialTenants,
		"suspended_tenants": suspendedTenants,
		"archived_tenants":  archivedTenants,
		"churn_rate_pct":    churnRate,
		"monthly_revenue":   series,
		"module_adoption":   adoption,
		"recent_events":     feed,
	})
}

type tenantRowDTO struct {
	ID              uuid.UUID       `json:"id"`
	Name            string          `json:"name"`
	Slug            string          `json:"slug"`
	Subdomain       string          `json:"subdomain"`
	CustomDomain    string          `json:"custom_domain"`
	ContactEmail    string          `json:"contact_email"`
	Plan            string          `json:"plan"`
	Status          string          `json:"status"`
	Currency        string          `json:"currency"`
	MRRCents        int64           `json:"mrr_cents"`
	UserCount       int             `json:"user_count"`
	BranchCount     int             `json:"branch_count"`
	MaxUsers        int             `json:"max_users"`
	MaxBranches     int             `json:"max_branches"`
	EnabledModules  []string        `json:"enabled_modules"`
	ModuleOverrides map[string]bool `json:"tenant_module_overrides"`
	CurrentPeriodEnd time.Time      `json:"current_period_end"`
	CreatedAt       time.Time       `json:"created_at"`
}

func (h *Handler) listTenants(c *gin.Context) {
	ctx := c.Request.Context()
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	search := strings.TrimSpace(c.Query("q"))
	statusFilter := strings.TrimSpace(c.Query("status"))

	whereParts := []string{"1=1"}
	args := make([]any, 0, 4)
	argIdx := 1
	if search != "" {
		whereParts = append(whereParts, fmt.Sprintf("(t.name ILIKE $%d OR t.slug ILIKE $%d OR COALESCE(t.subdomain,'') ILIKE $%d OR t.contact_email ILIKE $%d)", argIdx, argIdx, argIdx, argIdx))
		args = append(args, "%"+search+"%")
		argIdx++
	}
	if statusFilter != "" && statusFilter != "all" {
		whereParts = append(whereParts, fmt.Sprintf("t.status = $%d", argIdx))
		args = append(args, statusFilter)
		argIdx++
	}
	whereSQL := strings.Join(whereParts, " AND ")

	var total int
	countSQL := fmt.Sprintf(`SELECT COUNT(*)::int FROM tenants t WHERE %s`, whereSQL)
	if err := h.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		httpx.Error(c, http.StatusInternalServerError, "count_failed", "failed to count tenants")
		return
	}

	limitArg := argIdx
	offsetArg := argIdx + 1
	args = append(args, pageSize, offset)

	querySQL := fmt.Sprintf(`
		SELECT
			t.id, t.name, t.slug, COALESCE(t.subdomain, ''), COALESCE(t.custom_domain, ''),
			t.contact_email, t.plan, t.status, t.currency, t.mrr_cents,
			(SELECT COUNT(*) FROM tenant_memberships tm WHERE tm.tenant_id = t.id AND tm.status = 'active')::int,
			(SELECT COUNT(*) FROM branches b WHERE b.tenant_id = t.id)::int,
			t.max_users, t.max_branches, t.enabled_modules, t.tenant_module_overrides,
			t.current_period_end, t.created_at
		FROM tenants t
		WHERE %s
		ORDER BY t.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, limitArg, offsetArg)

	rows, err := h.pool.Query(ctx, querySQL, args...)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch tenants")
		return
	}
	defer rows.Close()

	items := make([]tenantRowDTO, 0)
	for rows.Next() {
		var row tenantRowDTO
		var modsRaw, overridesRaw []byte
		if err := rows.Scan(
			&row.ID, &row.Name, &row.Slug, &row.Subdomain, &row.CustomDomain,
			&row.ContactEmail, &row.Plan, &row.Status, &row.Currency, &row.MRRCents,
			&row.UserCount, &row.BranchCount, &row.MaxUsers, &row.MaxBranches,
			&modsRaw, &overridesRaw, &row.CurrentPeriodEnd, &row.CreatedAt,
		); err != nil {
			httpx.Error(c, http.StatusInternalServerError, "scan_failed", "failed to read tenant row")
			return
		}
		_ = json.Unmarshal(modsRaw, &row.EnabledModules)
		row.ModuleOverrides = make(map[string]bool)
		_ = json.Unmarshal(overridesRaw, &row.ModuleOverrides)
		items = append(items, row)
	}

	httpx.OK(c, gin.H{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

type updateModulesReq struct {
	Overrides map[string]bool `json:"overrides" binding:"required"`
}

func (h *Handler) updateTenantModules(c *gin.Context) {
	tenantID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid_tenant_id", "invalid tenant uuid")
		return
	}
	var req updateModulesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	var planModsRaw []byte
	err = h.pool.QueryRow(c.Request.Context(), `
		SELECT COALESCE(p.included_modules, t.enabled_modules)
		FROM tenants t
		LEFT JOIN plans p ON p.code = t.plan
		WHERE t.id = $1
	`, tenantID).Scan(&planModsRaw)
	if err != nil {
		httpx.Error(c, http.StatusNotFound, "tenant_not_found", "tenant not found")
		return
	}

	var baseModules []string
	_ = json.Unmarshal(planModsRaw, &baseModules)
	effectiveSet := make(map[string]bool, len(baseModules))
	for _, m := range baseModules {
		effectiveSet[m] = true
	}
	for mod, enabled := range req.Overrides {
		effectiveSet[mod] = enabled
	}

	effectiveList := make([]string, 0, len(effectiveSet))
	for _, mod := range knownModules {
		if effectiveSet[mod] {
			effectiveList = append(effectiveList, mod)
		}
	}
	for mod, enabled := range effectiveSet {
		if enabled && mod != "accounting" && mod != "hrm" && mod != "inventory" {
			effectiveList = append(effectiveList, mod)
		}
	}

	overridesJSON, _ := json.Marshal(req.Overrides)
	effectiveJSON, _ := json.Marshal(effectiveList)

	if _, err := h.pool.Exec(c.Request.Context(), `
		UPDATE tenants
		SET tenant_module_overrides = $2::jsonb,
		    enabled_modules = $3::jsonb,
		    updated_at = NOW()
		WHERE id = $1
	`, tenantID, string(overridesJSON), string(effectiveJSON)); err != nil {
		httpx.Error(c, http.StatusInternalServerError, "update_failed", "failed to update module overrides")
		return
	}

	// Explicitly invalidate tenant:{id}:modules and membership caches in Redis
	if h.rdb != nil {
		_ = h.rdb.Delete(c.Request.Context(), rbac.TenantModulesCacheKey(tenantID))
	}
	rbac.InvalidateTenantCache(c, h.pool, h.rdb, tenantID)

	httpx.OK(c, gin.H{
		"tenant_id":               tenantID,
		"enabled_modules":         effectiveList,
		"tenant_module_overrides": req.Overrides,
	})
}

type updateStatusReq struct {
	Status          string `json:"status"`
	ExtendTrialDays int    `json:"extend_trial_days"`
	Reason          string `json:"reason"`
}

func (h *Handler) updateTenantStatus(c *gin.Context) {
	tenantID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid_tenant_id", "invalid tenant uuid")
		return
	}
	adminID, _ := auth.UserIDFromContext(c)
	var req updateStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	status := strings.TrimSpace(req.Status)
	if status != "" && status != "active" && status != "trial" && status != "suspended" && status != "archived" {
		httpx.Error(c, http.StatusBadRequest, "invalid_status", "status must be active, trial, suspended, or archived")
		return
	}

	var newStatus string
	var periodEnd time.Time
	err = db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		if status != "" {
			if _, err := tx.Exec(c.Request.Context(), `
				UPDATE tenants
				SET status = $2,
				    suspended_at = CASE WHEN $2 = 'suspended' THEN NOW() ELSE NULL END,
				    suspension_reason = CASE WHEN $2 = 'suspended' THEN $3 ELSE '' END,
				    archived_at = CASE WHEN $2 = 'archived' THEN NOW() ELSE NULL END,
				    offboarding_reason = CASE WHEN $2 = 'archived' THEN $3 ELSE '' END,
				    activated_at = CASE WHEN $2 IN ('active', 'trial') THEN COALESCE(activated_at, NOW()) ELSE activated_at END,
				    updated_at = NOW()
				WHERE id = $1
			`, tenantID, status, strings.TrimSpace(req.Reason)); err != nil {
				return err
			}
		}
		if req.ExtendTrialDays > 0 {
			if _, err := tx.Exec(c.Request.Context(), `
				UPDATE tenants
				SET current_period_end = GREATEST(current_period_end, NOW()) + ($2 * INTERVAL '1 day'),
				    updated_at = NOW()
				WHERE id = $1
			`, tenantID, req.ExtendTrialDays); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(c.Request.Context(), `
			SELECT status, current_period_end FROM tenants WHERE id = $1
		`, tenantID).Scan(&newStatus, &periodEnd); err != nil {
			return err
		}
		mappedSubStatus := "active"
		switch newStatus {
		case "trial":
			mappedSubStatus = "trialing"
		case "suspended":
			mappedSubStatus = "past_due"
		case "archived":
			mappedSubStatus = "expired"
		}
		_, _ = tx.Exec(c.Request.Context(), `
			UPDATE tenant_subscriptions
			SET status = $2, current_period_end = $3, updated_at = NOW()
			WHERE tenant_id = $1
		`, tenantID, mappedSubStatus, periodEnd)

		_, err := tx.Exec(c.Request.Context(), `
			INSERT INTO audit_logs (tenant_id, actor_id, module, action, entity_type, entity_id, metadata)
			VALUES ($1, $2, 'superadmin', 'tenant.status_updated', 'tenant', $3, jsonb_build_object('status', $4::text, 'extend_days', $5::int))
		`, tenantID, adminID, tenantID.String(), newStatus, req.ExtendTrialDays)
		return err
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "update_failed", "failed to update tenant status")
		return
	}

	rbac.InvalidateTenantCache(c, h.pool, h.rdb, tenantID)
	httpx.OK(c, gin.H{"id": tenantID, "status": newStatus, "current_period_end": periodEnd})
}

func (h *Handler) impersonateTenant(c *gin.Context) {
	tenantID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid_tenant_id", "invalid tenant uuid")
		return
	}
	adminID, _ := auth.UserIDFromContext(c)
	adminEmail := c.GetString(auth.CtxUserEmailKey)

	var targetUserID uuid.UUID
	var targetEmail, targetName string
	var tenantName, tenantSlug, subdomain, customDomain, logoURL, brandColor, plan, status, currency, roleName string
	var modsRaw []byte

	err = db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(c.Request.Context(), `
			SELECT u.id, u.email, u.full_name, r.name,
			       t.name, t.slug, COALESCE(t.subdomain, ''), COALESCE(t.custom_domain, ''),
			       t.logo_url, t.brand_color, t.plan, t.status, t.currency, t.enabled_modules
			FROM tenant_memberships tm
			JOIN users u ON u.id = tm.user_id
			JOIN roles r ON r.id = tm.role_id
			JOIN tenants t ON t.id = tm.tenant_id
			WHERE tm.tenant_id = $1 AND tm.status = 'active' AND u.is_active = TRUE
			ORDER BY CASE WHEN r.name = 'Owner' THEN 0 ELSE 1 END, tm.joined_at ASC
			LIMIT 1
		`, tenantID).Scan(
			&targetUserID, &targetEmail, &targetName, &roleName,
			&tenantName, &tenantSlug, &subdomain, &customDomain,
			&logoURL, &brandColor, &plan, &status, &currency, &modsRaw,
		); err != nil {
			return err
		}

		_, err := tx.Exec(c.Request.Context(), `
			INSERT INTO audit_logs (tenant_id, actor_id, module, action, entity_type, entity_id, metadata)
			VALUES ($1, $2, 'superadmin', 'admin.impersonate', 'user', $3, jsonb_build_object('admin_email', $4::text, 'target_email', $5::text))
		`, tenantID, adminID, targetUserID.String(), adminEmail, targetEmail)
		return err
	})
	if err != nil {
		httpx.Error(c, http.StatusNotFound, "impersonation_target_not_found", "no active owner or member found for tenant")
		return
	}

	token, expiresAt, err := h.jwtSvc.GenerateImpersonationToken(targetUserID, targetEmail, adminID, 15*time.Minute)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "token_error", "failed to generate impersonation token")
		return
	}

	var enabledModules []string
	_ = json.Unmarshal(modsRaw, &enabledModules)

	httpx.OK(c, gin.H{
		"access_token":  token,
		"refresh_token": "",
		"expires_at":    expiresAt,
		"user": gin.H{
			"id":                targetUserID,
			"email":             targetEmail,
			"full_name":         targetName,
			"is_platform_admin": false,
		},
		"tenants": []gin.H{
			{
				"id":              tenantID,
				"name":            tenantName,
				"slug":            tenantSlug,
				"subdomain":       subdomain,
				"custom_domain":   customDomain,
				"logo_url":        logoURL,
				"brand_color":     brandColor,
				"plan":            plan,
				"status":          status,
				"currency":        currency,
				"role_name":       roleName,
				"enabled_modules": enabledModules,
			},
		},
	})
}

type planDTO struct {
	ID                uuid.UUID `json:"id"`
	Code              string    `json:"code"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	MonthlyPriceCents int64     `json:"monthly_price_cents"`
	AnnualPriceCents  int64     `json:"annual_price_cents"`
	MaxUsers          int       `json:"max_users"`
	MaxBranches       int       `json:"max_branches"`
	MaxEmployees      int       `json:"max_employees"`
	MaxProducts       int       `json:"max_products"`
	IncludedModules   []string  `json:"included_modules"`
	IsActive          bool      `json:"is_active"`
	SubscriberCount   int       `json:"subscriber_count"`
}

func (h *Handler) listPlans(c *gin.Context) {
	rows, err := h.pool.Query(c.Request.Context(), `
		SELECT p.id, p.code, p.name, p.description, p.monthly_price_cents, p.annual_price_cents,
		       p.max_users, p.max_branches, p.max_employees, p.max_products, p.included_modules,
		       p.is_active, (SELECT COUNT(*) FROM tenants t WHERE t.plan = p.code)::int
		FROM plans p
		ORDER BY p.monthly_price_cents ASC, p.created_at ASC
	`)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to load plans")
		return
	}
	defer rows.Close()

	plans := make([]planDTO, 0)
	for rows.Next() {
		var p planDTO
		var modsRaw []byte
		if err := rows.Scan(
			&p.ID, &p.Code, &p.Name, &p.Description, &p.MonthlyPriceCents, &p.AnnualPriceCents,
			&p.MaxUsers, &p.MaxBranches, &p.MaxEmployees, &p.MaxProducts, &modsRaw,
			&p.IsActive, &p.SubscriberCount,
		); err != nil {
			httpx.Error(c, http.StatusInternalServerError, "scan_failed", "failed to read plan")
			return
		}
		_ = json.Unmarshal(modsRaw, &p.IncludedModules)
		plans = append(plans, p)
	}
	httpx.OK(c, plans)
}

type upsertPlanReq struct {
	Code              string   `json:"code" binding:"required"`
	Name              string   `json:"name" binding:"required"`
	Description       string   `json:"description"`
	MonthlyPriceCents int64    `json:"monthly_price_cents" binding:"min=0"`
	AnnualPriceCents  int64    `json:"annual_price_cents" binding:"min=0"`
	MaxUsers          int      `json:"max_users" binding:"required,min=1"`
	MaxBranches       int      `json:"max_branches" binding:"required,min=1"`
	MaxEmployees      int      `json:"max_employees" binding:"required,min=1"`
	MaxProducts       int      `json:"max_products" binding:"required,min=1"`
	IncludedModules   []string `json:"included_modules" binding:"required"`
	IsActive          *bool    `json:"is_active"`
}

func (h *Handler) createPlan(c *gin.Context) {
	var req upsertPlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	code := strings.ToLower(strings.TrimSpace(req.Code))
	modsJSON, _ := json.Marshal(req.IncludedModules)
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	var out planDTO
	var outMods []byte
	err := h.pool.QueryRow(c.Request.Context(), `
		INSERT INTO plans (code, name, description, monthly_price_cents, annual_price_cents, max_users, max_branches, max_employees, max_products, included_modules, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11)
		ON CONFLICT (code) DO UPDATE SET
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			monthly_price_cents = EXCLUDED.monthly_price_cents,
			annual_price_cents = EXCLUDED.annual_price_cents,
			max_users = EXCLUDED.max_users,
			max_branches = EXCLUDED.max_branches,
			max_employees = EXCLUDED.max_employees,
			max_products = EXCLUDED.max_products,
			included_modules = EXCLUDED.included_modules,
			is_active = EXCLUDED.is_active,
			updated_at = NOW()
		RETURNING id, code, name, description, monthly_price_cents, annual_price_cents, max_users, max_branches, max_employees, max_products, included_modules, is_active
	`, code, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description),
		req.MonthlyPriceCents, req.AnnualPriceCents, req.MaxUsers, req.MaxBranches,
		req.MaxEmployees, req.MaxProducts, string(modsJSON), isActive,
	).Scan(
		&out.ID, &out.Code, &out.Name, &out.Description, &out.MonthlyPriceCents, &out.AnnualPriceCents,
		&out.MaxUsers, &out.MaxBranches, &out.MaxEmployees, &out.MaxProducts, &outMods, &out.IsActive,
	)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "plan_save_failed", "failed to save plan")
		return
	}
	_ = json.Unmarshal(outMods, &out.IncludedModules)
	httpx.Created(c, out)
}

func (h *Handler) updatePlan(c *gin.Context) {
	planID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid_plan_id", "invalid plan uuid")
		return
	}
	var req upsertPlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	modsJSON, _ := json.Marshal(req.IncludedModules)
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	if _, err := h.pool.Exec(c.Request.Context(), `
		UPDATE plans
		SET name = $2, description = $3, monthly_price_cents = $4, annual_price_cents = $5,
		    max_users = $6, max_branches = $7, max_employees = $8, max_products = $9,
		    included_modules = $10::jsonb, is_active = $11, updated_at = NOW()
		WHERE id = $1
	`, planID, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description),
		req.MonthlyPriceCents, req.AnnualPriceCents, req.MaxUsers, req.MaxBranches,
		req.MaxEmployees, req.MaxProducts, string(modsJSON), isActive,
	); err != nil {
		httpx.Error(c, http.StatusInternalServerError, "update_failed", "failed to update plan")
		return
	}
	httpx.OK(c, gin.H{"updated": true})
}

func (h *Handler) listInvoices(c *gin.Context) {
	type adminInvoiceDTO struct {
		ID            uuid.UUID  `json:"id"`
		TenantID      uuid.UUID  `json:"tenant_id"`
		TenantName    string     `json:"tenant_name"`
		PlanID        uuid.UUID  `json:"plan_id"`
		PlanName      string     `json:"plan_name"`
		Amount        int64      `json:"amount"`
		PaymentMethod string     `json:"payment_method"`
		ReceiptURL    string     `json:"receipt_url"`
		Status        string     `json:"status"`
		BillingCycle  string     `json:"billing_cycle"`
		CreatedAt     time.Time  `json:"created_at"`
		PaidAt        *time.Time `json:"paid_at,omitempty"`
	}
	items := make([]adminInvoiceDTO, 0)
	err := db.WithPlatformTx(c.Request.Context(), h.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT si.id, si.tenant_id, t.name, si.plan_id, p.name, si.amount,
			       si.payment_method, si.receipt_url, si.status, si.billing_cycle,
			       si.created_at, si.paid_at
			FROM subscription_invoices si
			JOIN tenants t ON t.id = si.tenant_id
			JOIN plans p ON p.id = si.plan_id
			ORDER BY CASE WHEN si.status = 'pending' THEN 0 ELSE 1 END, si.created_at DESC
			LIMIT 100
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var inv adminInvoiceDTO
			if err := rows.Scan(
				&inv.ID, &inv.TenantID, &inv.TenantName, &inv.PlanID, &inv.PlanName,
				&inv.Amount, &inv.PaymentMethod, &inv.ReceiptURL, &inv.Status,
				&inv.BillingCycle, &inv.CreatedAt, &inv.PaidAt,
			); err != nil {
				return err
			}
			items = append(items, inv)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to load subscription invoices")
		return
	}
	httpx.OK(c, items)
}

func (h *Handler) approveInvoice(c *gin.Context) {
	invoiceID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid_invoice_id", "invalid invoice uuid")
		return
	}
	adminID, _ := auth.UserIDFromContext(c)

	var tenantID uuid.UUID
	var periodEnd time.Time
	err = db.WithPlatformTx(c.Request.Context(), h.pool, func(tx pgx.Tx) error {
		var err error
		tenantID, periodEnd, err = billing.ActivateInvoiceTx(c.Request.Context(), tx, invoiceID, &adminID)
		return err
	})
	if err != nil {
		if errors.Is(err, billing.ErrInvoiceNotFound) {
			httpx.Error(c, http.StatusNotFound, "invoice_not_found", "invoice not found")
			return
		}
		if errors.Is(err, billing.ErrInvoiceAlreadyPaid) {
			httpx.Error(c, http.StatusConflict, "invoice_not_pending", "invoice is not pending approval")
			return
		}
		httpx.Error(c, http.StatusInternalServerError, "approve_failed", "failed to approve invoice")
		return
	}

	if h.rdb != nil {
		_ = h.rdb.Delete(c.Request.Context(), rbac.TenantModulesCacheKey(tenantID))
	}
	rbac.InvalidateTenantCache(c, h.pool, h.rdb, tenantID)

	httpx.OK(c, gin.H{
		"approved":           true,
		"tenant_id":          tenantID,
		"current_period_end": periodEnd,
	})
}

func (h *Handler) rejectInvoice(c *gin.Context) {
	invoiceID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid_invoice_id", "invalid invoice uuid")
		return
	}
	err = db.WithPlatformTx(c.Request.Context(), h.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(c.Request.Context(), `
			UPDATE subscription_invoices SET status = 'rejected' WHERE id = $1 AND status = 'pending'
		`, invoiceID)
		return err
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "reject_failed", "failed to reject invoice")
		return
	}
	httpx.OK(c, gin.H{"rejected": true})
}

func (h *Handler) listBillingEvents(c *gin.Context) {
	type billingRow struct {
		ID          uuid.UUID `json:"id"`
		TenantID    uuid.UUID `json:"tenant_id"`
		TenantName  string    `json:"tenant_name"`
		EventType   string    `json:"event_type"`
		AmountCents int64     `json:"amount_cents"`
		Currency    string    `json:"currency"`
		Description string    `json:"description"`
		OccurredAt  time.Time `json:"occurred_at"`
	}
	rows, err := h.pool.Query(c.Request.Context(), `
		SELECT be.id, be.tenant_id, t.name, be.event_type, be.amount_cents, be.currency, be.description, be.occurred_at
		FROM billing_events be
		JOIN tenants t ON t.id = be.tenant_id
		ORDER BY be.occurred_at DESC
		LIMIT 100
	`)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch billing events")
		return
	}
	defer rows.Close()
	events := make([]billingRow, 0)
	for rows.Next() {
		var e billingRow
		if err := rows.Scan(&e.ID, &e.TenantID, &e.TenantName, &e.EventType, &e.AmountCents, &e.Currency, &e.Description, &e.OccurredAt); err == nil {
			events = append(events, e)
		}
	}
	httpx.OK(c, events)
}

func (h *Handler) getSystemHealth(c *gin.Context) {
	ctx := c.Request.Context()
	pgStart := time.Now()
	pgOK := h.pool.Ping(ctx) == nil
	pgLatencyMs := time.Since(pgStart).Milliseconds()

	redisStart := time.Now()
	redisOK := h.rdb != nil && h.rdb.Ping(ctx) == nil
	redisLatencyMs := time.Since(redisStart).Milliseconds()

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	var auditCount int
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM audit_logs`).Scan(&auditCount)

	httpx.OK(c, gin.H{
		"postgres_ok":         pgOK,
		"postgres_latency_ms": pgLatencyMs,
		"redis_ok":            redisOK,
		"redis_latency_ms":    redisLatencyMs,
		"goroutines":          runtime.NumGoroutine(),
		"memory_alloc_mb":     float64(mem.Alloc) / 1024 / 1024,
		"cpu_cores":           runtime.NumCPU(),
		"audit_logs_count":    auditCount,
		"server_time":         time.Now().UTC(),
	})
}

