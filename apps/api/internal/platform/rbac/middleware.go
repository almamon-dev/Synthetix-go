package rbac

import (
	"encoding/json"
	"fmt"
	"net/http"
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
)

type cachedMembership struct {
	TenantStatus   string   `json:"tenant_status"`
	RoleName       string   `json:"role_name"`
	Permissions    []string `json:"permissions"`
	EnabledModules []string `json:"enabled_modules"`
}

// AuthMiddleware verifies the Bearer JWT and stores user identity in context.
func AuthMiddleware(jwtSvc *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			httpx.Error(c, http.StatusUnauthorized, "unauthorized", "missing bearer token")
			c.Abort()
			return
		}
		token := strings.TrimPrefix(header, "Bearer ")
		claims, err := jwtSvc.ParseAccessToken(token)
		if err != nil {
			httpx.Error(c, http.StatusUnauthorized, "invalid_token", "access token is invalid or expired")
			c.Abort()
			return
		}
		userID, err := uuid.Parse(claims.UserID)
		if err != nil {
			httpx.Error(c, http.StatusUnauthorized, "invalid_token", "invalid user id in token")
			c.Abort()
			return
		}
		c.Set(auth.CtxUserIDKey, userID)
		c.Set(auth.CtxUserEmailKey, claims.Email)
		c.Next()
	}
}

// RequirePlatformAdmin ensures the authenticated user is a SaaS Platform Super-Admin.
func RequirePlatformAdmin(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := auth.UserIDFromContext(c)
		if !ok {
			httpx.Error(c, http.StatusUnauthorized, "unauthorized", "user context missing")
			c.Abort()
			return
		}
		var isAdmin bool
		err := pool.QueryRow(c.Request.Context(), `
			SELECT is_platform_admin FROM users WHERE id = $1 AND is_active = TRUE
		`, userID).Scan(&isAdmin)
		if err != nil || !isAdmin {
			httpx.Error(c, http.StatusForbidden, "platform_admin_required", "SaaS platform super-admin access required")
			c.Abort()
			return
		}
		c.Next()
	}
}

// PlatformAdminMiddleware is kept as an alias for RequirePlatformAdmin.
func PlatformAdminMiddleware(pool *pgxpool.Pool) gin.HandlerFunc {
	return RequirePlatformAdmin(pool)
}

// TenantMiddleware resolves X-Tenant-ID, verifies active membership & lifecycle status,
// and caches RBAC permissions and enabled ERP modules.
func TenantMiddleware(pool *pgxpool.Pool, rdb *cache.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := auth.UserIDFromContext(c)
		if !ok {
			httpx.Error(c, http.StatusUnauthorized, "unauthorized", "user context missing")
			c.Abort()
			return
		}

		rawTenantID := strings.TrimSpace(c.GetHeader("X-Tenant-ID"))
		if rawTenantID == "" {
			httpx.Error(c, http.StatusBadRequest, "missing_tenant", "X-Tenant-ID header is required")
			c.Abort()
			return
		}
		tenantID, err := uuid.Parse(rawTenantID)
		if err != nil {
			httpx.Error(c, http.StatusBadRequest, "invalid_tenant", "X-Tenant-ID must be a valid UUID")
			c.Abort()
			return
		}

		cacheKey := TenantCacheKey(tenantID, userID)
		modulesCacheKey := TenantModulesCacheKey(tenantID)
		var membership cachedMembership
		if rdb != nil {
			if found, err := rdb.GetJSON(c.Request.Context(), cacheKey, &membership); err == nil && found {
				if !rejectInactiveTenant(c, membership.TenantStatus) {
					return
				}
				var cachedMods []string
				if modFound, err := rdb.GetJSON(c.Request.Context(), modulesCacheKey, &cachedMods); err == nil && modFound {
					membership.EnabledModules = cachedMods
				}
				c.Set(auth.CtxTenantIDKey, tenantID)
				c.Set(auth.CtxPermissionsKey, toSet(membership.Permissions))
				c.Set(auth.CtxEnabledModulesKey, toSet(membership.EnabledModules))
				c.Next()
				return
			}
		}

		var tenantStatus, roleName string
		var perms, modules []string
		err = db.WithTenantTx(c.Request.Context(), pool, tenantID, func(tx pgx.Tx) error {
			var roleID uuid.UUID
			var modulesRaw []byte
			q := `
				SELECT r.id, r.name, t.status, t.enabled_modules
				FROM tenant_memberships tm
				JOIN roles r ON r.id = tm.role_id
				JOIN tenants t ON t.id = tm.tenant_id
				WHERE tm.tenant_id = $1 AND tm.user_id = $2 AND tm.status = 'active'
			`
			if err := tx.QueryRow(c.Request.Context(), q, tenantID, userID).Scan(&roleID, &roleName, &tenantStatus, &modulesRaw); err != nil {
				return err
			}
			_ = json.Unmarshal(modulesRaw, &modules)

			rows, err := tx.Query(c.Request.Context(), `
				SELECT p.code
				FROM role_permissions rp
				JOIN permissions p ON p.id = rp.permission_id
				WHERE rp.role_id = $1
			`, roleID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var code string
				if err := rows.Scan(&code); err != nil {
					return err
				}
				perms = append(perms, code)
			}
			return rows.Err()
		})
		if err != nil {
			httpx.Error(c, http.StatusForbidden, "tenant_access_denied", "active membership not found for tenant")
			c.Abort()
			return
		}

		if rdb != nil {
			_ = rdb.SetJSON(c.Request.Context(), cacheKey, cachedMembership{
				TenantStatus:   tenantStatus,
				RoleName:       roleName,
				Permissions:    perms,
				EnabledModules: modules,
			}, 30*time.Second)
			_ = rdb.SetJSON(c.Request.Context(), modulesCacheKey, modules, 60*time.Second)
		}

		if !rejectInactiveTenant(c, tenantStatus) {
			return
		}

		c.Set(auth.CtxTenantIDKey, tenantID)
		c.Set(auth.CtxPermissionsKey, toSet(perms))
		c.Set(auth.CtxEnabledModulesKey, toSet(modules))
		c.Next()
	}
}

// TenantCacheKey returns the Redis key used to cache tenant membership + lifecycle status.
func TenantCacheKey(tenantID, userID uuid.UUID) string {
	return fmt.Sprintf("rbac:tenant:%s:user:%s", tenantID.String(), userID.String())
}

// TenantModulesCacheKey returns the Redis key used to cache tenant enabled modules.
func TenantModulesCacheKey(tenantID uuid.UUID) string {
	return fmt.Sprintf("tenant:%s:modules", tenantID.String())
}

// InvalidateTenantCache clears cached permissions and module overrides for a tenant.
func InvalidateTenantCache(ctx *gin.Context, pool *pgxpool.Pool, rdb *cache.Client, tenantID uuid.UUID) {
	if rdb == nil {
		return
	}
	keys := []string{TenantModulesCacheKey(tenantID)}
	_ = db.WithTenantTx(ctx.Request.Context(), pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx.Request.Context(), `SELECT user_id FROM tenant_memberships WHERE tenant_id = $1`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var uid uuid.UUID
			if err := rows.Scan(&uid); err == nil {
				keys = append(keys, TenantCacheKey(tenantID, uid))
			}
		}
		return rows.Err()
	})
	if len(keys) > 0 {
		_ = rdb.Delete(ctx.Request.Context(), keys...)
	}
}

func rejectInactiveTenant(c *gin.Context, status string) bool {
	switch status {
	case "active", "trial":
		return true
	case "suspended":
		httpx.Error(c, http.StatusForbidden, "tenant_suspended", "tenant workspace is suspended; contact platform administrator")
	case "archived":
		httpx.Error(c, http.StatusForbidden, "tenant_archived", "tenant workspace is archived and offboarded")
	case "pending_activation":
		httpx.Error(c, http.StatusForbidden, "tenant_pending_activation", "tenant workspace is awaiting account activation")
	default:
		httpx.Error(c, http.StatusForbidden, "tenant_inactive", "tenant workspace is not active")
	}
	c.Abort()
	return false
}

// RequireActiveSubscription enforces the 14-day trial, 3-day grace period, and HTTP 402 Billing Wall.
func RequireActiveSubscription(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, ok := auth.TenantIDFromContext(c)
		if !ok {
			httpx.Error(c, http.StatusBadRequest, "missing_tenant", "tenant context required")
			c.Abort()
			return
		}

		var subStatus string
		var periodEnd time.Time
		var graceDays int
		err := db.WithTenantTx(c.Request.Context(), pool, tenantID, func(tx pgx.Tx) error {
			err := tx.QueryRow(c.Request.Context(), `
				SELECT status, current_period_end, grace_period_days
				FROM tenant_subscriptions
				WHERE tenant_id = $1
			`, tenantID).Scan(&subStatus, &periodEnd, &graceDays)
			if err == pgx.ErrNoRows {
				graceDays = 3
				return tx.QueryRow(c.Request.Context(), `
					SELECT status, current_period_end FROM tenants WHERE id = $1
				`, tenantID).Scan(&subStatus, &periodEnd)
			}
			return err
		})
		if err != nil {
			httpx.Error(c, http.StatusPaymentRequired, "SUBSCRIPTION_EXPIRED", "active subscription not found")
			c.Abort()
			return
		}

		now := time.Now().UTC()
		if subStatus == "expired" {
			httpx.Error(c, http.StatusPaymentRequired, "SUBSCRIPTION_EXPIRED", "your subscription has expired; please renew to restore access")
			c.Abort()
			return
		}

		if !now.After(periodEnd) {
			c.Next()
			return
		}

		graceEnd := periodEnd.Add(time.Duration(graceDays) * 24 * time.Hour)
		if !now.After(graceEnd) {
			c.Header("X-Subscription-Warning", "GRACE_PERIOD")
			c.Next()
			return
		}

		httpx.Error(c, http.StatusPaymentRequired, "SUBSCRIPTION_EXPIRED", "your subscription and grace period have expired; please renew to restore access")
		c.Abort()
	}
}

// RequireModule enforces that the given ERP module is enabled for the current tenant.
func RequireModule(module string) gin.HandlerFunc {
	return func(c *gin.Context) {
		val, ok := c.Get(auth.CtxEnabledModulesKey)
		if !ok {
			c.Next()
			return
		}
		modSet, ok := val.(map[string]struct{})
		if !ok {
			c.Next()
			return
		}
		if _, enabled := modSet[module]; !enabled {
			httpx.Error(c, http.StatusForbidden, "module_disabled", fmt.Sprintf("ERP module '%s' is not enabled on your current plan", module))
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequirePermission enforces a specific RBAC permission code on a route.
func RequirePermission(code string) gin.HandlerFunc {
	return func(c *gin.Context) {
		val, ok := c.Get(auth.CtxPermissionsKey)
		if !ok {
			httpx.Error(c, http.StatusForbidden, "forbidden", "missing permission context")
			c.Abort()
			return
		}
		permSet, ok := val.(map[string]struct{})
		if !ok {
			httpx.Error(c, http.StatusForbidden, "forbidden", "invalid permission context")
			c.Abort()
			return
		}
		if _, hasAll := permSet["*"]; hasAll {
			c.Next()
			return
		}
		if _, hasPerm := permSet[code]; !hasPerm {
			httpx.Error(c, http.StatusForbidden, "insufficient_permissions", fmt.Sprintf("missing permission: %s", code))
			c.Abort()
			return
		}
		c.Next()
	}
}

func toSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, item := range items {
		out[item] = struct{}{}
	}
	return out
}
