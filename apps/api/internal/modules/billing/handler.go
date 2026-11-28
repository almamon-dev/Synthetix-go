package billing

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	"github.com/synthetix/erp-api/internal/platform/rbac"
)

var (
	ErrInvoiceNotFound    = errors.New("invoice not found")
	ErrInvoiceAlreadyPaid = errors.New("invoice is not pending")
)

// Handler exposes tenant subscription status, checkout, and payment webhook endpoints.
type Handler struct {
	pool *pgxpool.Pool
	rdb  *cache.Client
}

// NewHandler creates a billing module HTTP handler.
func NewHandler(pool *pgxpool.Pool, rdb *cache.Client) *Handler {
	return &Handler{pool: pool, rdb: rdb}
}

// RegisterRoutes mounts /api/v1/billing/* routes (never blocked by the 402 billing wall).
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup, authMW, tenantMW gin.HandlerFunc) {
	v1.POST("/billing/webhook", h.handleWebhook)

	group := v1.Group("/billing", authMW, tenantMW)
	{
		group.GET("/status", h.getBillingStatus)
		group.POST("/checkout", h.checkout)
	}
}

type planOptionDTO struct {
	ID                uuid.UUID `json:"id"`
	Code              string    `json:"code"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	MonthlyPriceCents int64     `json:"monthly_price_cents"`
	AnnualPriceCents  int64     `json:"annual_price_cents"`
	MaxUsers          int       `json:"max_users"`
	MaxBranches       int       `json:"max_branches"`
	IncludedModules   []string  `json:"included_modules"`
}

type invoiceDTO struct {
	ID            uuid.UUID  `json:"id"`
	TenantID      uuid.UUID  `json:"tenant_id"`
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

func (h *Handler) getBillingStatus(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)

	var subID, planID uuid.UUID
	var planCode, planName, status string
	var periodEnd time.Time
	var graceDays int
	plans := make([]planOptionDTO, 0)
	invoices := make([]invoiceDTO, 0)

	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(c.Request.Context(), `
			SELECT ts.id, ts.plan_id, p.code, p.name, ts.status, ts.current_period_end, ts.grace_period_days
			FROM tenant_subscriptions ts
			JOIN plans p ON p.id = ts.plan_id
			WHERE ts.tenant_id = $1
		`, tenantID).Scan(&subID, &planID, &planCode, &planName, &status, &periodEnd, &graceDays); err != nil {
			return err
		}

		pRows, err := tx.Query(c.Request.Context(), `
			SELECT id, code, name, description, monthly_price_cents, annual_price_cents, max_users, max_branches, included_modules
			FROM plans
			WHERE is_active = TRUE
			ORDER BY monthly_price_cents ASC
		`)
		if err != nil {
			return err
		}
		for pRows.Next() {
			var p planOptionDTO
			if err := pRows.Scan(&p.ID, &p.Code, &p.Name, &p.Description, &p.MonthlyPriceCents, &p.AnnualPriceCents, &p.MaxUsers, &p.MaxBranches, &p.IncludedModules); err != nil {
				pRows.Close()
				return err
			}
			plans = append(plans, p)
		}
		pRows.Close()

		iRows, err := tx.Query(c.Request.Context(), `
			SELECT si.id, si.tenant_id, si.plan_id, p.name, si.amount, si.payment_method, si.receipt_url, si.status, si.billing_cycle, si.created_at, si.paid_at
			FROM subscription_invoices si
			JOIN plans p ON p.id = si.plan_id
			WHERE si.tenant_id = $1
			ORDER BY si.created_at DESC
			LIMIT 50
		`, tenantID)
		if err != nil {
			return err
		}
		for iRows.Next() {
			var inv invoiceDTO
			if err := iRows.Scan(&inv.ID, &inv.TenantID, &inv.PlanID, &inv.PlanName, &inv.Amount, &inv.PaymentMethod, &inv.ReceiptURL, &inv.Status, &inv.BillingCycle, &inv.CreatedAt, &inv.PaidAt); err != nil {
				iRows.Close()
				return err
			}
			invoices = append(invoices, inv)
		}
		iRows.Close()
		return nil
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "billing_lookup_failed", "failed to load subscription billing status")
		return
	}

	now := time.Now().UTC()
	daysRemaining := int(math.Ceil(periodEnd.Sub(now).Hours() / 24.0))
	graceEnd := periodEnd.Add(time.Duration(graceDays) * 24 * time.Hour)
	inGrace := now.After(periodEnd) && !now.After(graceEnd) && status != "expired"
	isExpired := status == "expired" || now.After(graceEnd)

	httpx.OK(c, gin.H{
		"subscription": gin.H{
			"id":                 subID,
			"plan_id":            planID,
			"plan_code":          planCode,
			"plan_name":          planName,
			"status":             status,
			"current_period_end": periodEnd,
			"grace_period_days":  graceDays,
			"days_remaining":     daysRemaining,
			"in_grace_period":    inGrace,
			"is_expired":         isExpired,
		},
		"plans":    plans,
		"invoices": invoices,
	})
}

type checkoutReq struct {
	PlanID        string `json:"plan_id" binding:"required,uuid"`
	BillingCycle  string `json:"billing_cycle" binding:"required,oneof=monthly yearly"`
	PaymentMethod string `json:"payment_method" binding:"required,oneof=gateway bank_transfer"`
	ReceiptURL    string `json:"receipt_url"`
}

func (h *Handler) checkout(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var req checkoutReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	planID, _ := uuid.Parse(req.PlanID)

	if req.PaymentMethod == "bank_transfer" && strings.TrimSpace(req.ReceiptURL) == "" {
		httpx.Error(c, http.StatusBadRequest, "receipt_required", "bank transfer requires a receipt slip URL or reference")
		return
	}

	var inv invoiceDTO
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		var monthly, yearly int64
		var planName string
		if err := tx.QueryRow(c.Request.Context(), `
			SELECT name, monthly_price_cents, annual_price_cents FROM plans WHERE id = $1 AND is_active = TRUE
		`, planID).Scan(&planName, &monthly, &yearly); err != nil {
			return err
		}

		amount := monthly
		if req.BillingCycle == "yearly" {
			amount = yearly
		}

		err := tx.QueryRow(c.Request.Context(), `
			INSERT INTO subscription_invoices (tenant_id, plan_id, amount, payment_method, receipt_url, status, billing_cycle)
			VALUES ($1, $2, $3, $4, $5, 'pending', $6)
			RETURNING id, tenant_id, plan_id, amount, payment_method, receipt_url, status, billing_cycle, created_at
		`, tenantID, planID, amount, req.PaymentMethod, strings.TrimSpace(req.ReceiptURL), req.BillingCycle).Scan(
			&inv.ID, &inv.TenantID, &inv.PlanID, &inv.Amount, &inv.PaymentMethod, &inv.ReceiptURL, &inv.Status, &inv.BillingCycle, &inv.CreatedAt,
		)
		inv.PlanName = planName
		return err
	})
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "checkout_failed", "could not create subscription invoice")
		return
	}

	var checkoutURL string
	if req.PaymentMethod == "gateway" {
		checkoutURL = fmt.Sprintf("/dashboard/billing?gateway_session=%s", inv.ID.String())
	}

	httpx.Created(c, gin.H{
		"invoice":      inv,
		"checkout_url": checkoutURL,
	})
}

type webhookReq struct {
	InvoiceID string `json:"invoice_id" binding:"required,uuid"`
	Event     string `json:"event" binding:"required"`
}

func (h *Handler) handleWebhook(c *gin.Context) {
	var req webhookReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if req.Event != "payment.succeeded" {
		httpx.OK(c, gin.H{"ignored": true})
		return
	}

	invoiceID, _ := uuid.Parse(req.InvoiceID)
	var tenantID uuid.UUID
	var periodEnd time.Time
	err := db.WithPlatformTx(c.Request.Context(), h.pool, func(tx pgx.Tx) error {
		var err error
		tenantID, periodEnd, err = ActivateInvoiceTx(c.Request.Context(), tx, invoiceID, nil)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrInvoiceNotFound) {
			httpx.Error(c, http.StatusNotFound, "invoice_not_found", "invoice not found")
			return
		}
		if errors.Is(err, ErrInvoiceAlreadyPaid) {
			httpx.Error(c, http.StatusConflict, "invoice_not_pending", "invoice is already processed")
			return
		}
		httpx.Error(c, http.StatusInternalServerError, "webhook_failed", "failed to activate subscription")
		return
	}

	if h.rdb != nil {
		_ = h.rdb.Delete(c.Request.Context(), rbac.TenantModulesCacheKey(tenantID))
	}
	rbac.InvalidateTenantCache(c, h.pool, h.rdb, tenantID)

	httpx.OK(c, gin.H{
		"activated":          true,
		"tenant_id":          tenantID,
		"current_period_end": periodEnd,
	})
}

// ActivateInvoiceTx atomically marks a pending invoice as paid, extends tenant_subscriptions
// by 30 or 365 days, syncs tenants plan/quotas/MRR, and records billing + audit logs.
func ActivateInvoiceTx(ctx context.Context, tx pgx.Tx, invoiceID uuid.UUID, actorID *uuid.UUID) (uuid.UUID, time.Time, error) {
	var tenantID, planID uuid.UUID
	var amount int64
	var status, cycle, paymentMethod string
	err := tx.QueryRow(ctx, `
		SELECT tenant_id, plan_id, amount, status, billing_cycle, payment_method
		FROM subscription_invoices
		WHERE id = $1
		FOR UPDATE
	`, invoiceID).Scan(&tenantID, &planID, &amount, &status, &cycle, &paymentMethod)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, time.Time{}, ErrInvoiceNotFound
	}
	if err != nil {
		return uuid.Nil, time.Time{}, err
	}
	if status != "pending" {
		return uuid.Nil, time.Time{}, ErrInvoiceAlreadyPaid
	}

	var planCode string
	var monthlyCents int64
	var maxUsers, maxBranches, maxEmployees, maxProducts int
	var includedModules []byte
	if err := tx.QueryRow(ctx, `
		SELECT code, monthly_price_cents, max_users, max_branches, max_employees, max_products, included_modules
		FROM plans
		WHERE id = $1
	`, planID).Scan(&planCode, &monthlyCents, &maxUsers, &maxBranches, &maxEmployees, &maxProducts, &includedModules); err != nil {
		return uuid.Nil, time.Time{}, err
	}

	days := 30
	if cycle == "yearly" {
		days = 365
	}

	if _, err := tx.Exec(ctx, `
		UPDATE subscription_invoices
		SET status = 'paid', paid_at = NOW()
		WHERE id = $1
	`, invoiceID); err != nil {
		return uuid.Nil, time.Time{}, err
	}

	var newPeriodEnd time.Time
	if err := tx.QueryRow(ctx, `
		INSERT INTO tenant_subscriptions (tenant_id, plan_id, status, current_period_end, grace_period_days)
		VALUES ($1, $2, 'active', NOW() + ($3 * INTERVAL '1 day'), 3)
		ON CONFLICT (tenant_id) DO UPDATE SET
			plan_id = EXCLUDED.plan_id,
			status = 'active',
			current_period_end = GREATEST(tenant_subscriptions.current_period_end, NOW()) + ($3 * INTERVAL '1 day'),
			updated_at = NOW()
		RETURNING current_period_end
	`, tenantID, planID, days).Scan(&newPeriodEnd); err != nil {
		return uuid.Nil, time.Time{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE tenants
		SET status = 'active',
		    plan = $2,
		    mrr_cents = $3,
		    current_period_end = $4,
		    max_users = $5,
		    max_branches = $6,
		    max_employees = $7,
		    max_products = $8,
		    enabled_modules = $9::jsonb,
		    activated_at = COALESCE(activated_at, NOW()),
		    suspended_at = NULL,
		    suspension_reason = '',
		    updated_at = NOW()
		WHERE id = $1
	`, tenantID, planCode, monthlyCents, newPeriodEnd, maxUsers, maxBranches, maxEmployees, maxProducts, string(includedModules)); err != nil {
		return uuid.Nil, time.Time{}, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO billing_events (tenant_id, event_type, amount_cents, currency, description)
		VALUES ($1, 'invoice_paid', $2, 'USD', $3)
	`, tenantID, amount, fmt.Sprintf("%s renewal (%s via %s)", planCode, cycle, paymentMethod)); err != nil {
		return uuid.Nil, time.Time{}, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (tenant_id, actor_id, module, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'billing', 'subscription.invoice_paid', 'subscription_invoice', $3, jsonb_build_object('plan', $4::text, 'cycle', $5::text))
	`, tenantID, actorID, invoiceID.String(), planCode, cycle); err != nil {
		return uuid.Nil, time.Time{}, err
	}

	return tenantID, newPeriodEnd, nil
}

