package accounting

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/synthetix/erp-api/internal/platform/auth"
	"github.com/synthetix/erp-api/internal/platform/db"
	"github.com/synthetix/erp-api/internal/platform/httpx"
	"github.com/synthetix/erp-api/internal/platform/rbac"
)

// Handler exposes HTTP endpoints for Chart of Accounts and Double-Entry Vouchers.
type Handler struct {
	pool *pgxpool.Pool
}

// NewHandler creates an accounting module HTTP handler.
func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

// RegisterRoutes mounts tenant-scoped accounting routes.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup, authMW, tenantMW, subMW gin.HandlerFunc) {
	group := v1.Group("/accounting", authMW, tenantMW, subMW, rbac.RequireModule("accounting"))
	{
		group.GET("/accounts", rbac.RequirePermission("accounting.accounts.read"), h.listAccounts)
		group.POST("/accounts", rbac.RequirePermission("accounting.accounts.write"), h.createAccount)
		group.GET("/vouchers", rbac.RequirePermission("accounting.vouchers.read"), h.listVouchers)
		group.POST("/vouchers", rbac.RequirePermission("accounting.vouchers.write"), h.createVoucher)
	}
}

type accountDTO struct {
	ID               uuid.UUID `json:"id"`
	Code             string    `json:"code"`
	Name             string    `json:"name"`
	Type             string    `json:"type"`
	IsActive         bool      `json:"is_active"`
	TotalDebitCents  int64     `json:"total_debit_cents"`
	TotalCreditCents int64     `json:"total_credit_cents"`
}

func (h *Handler) listAccounts(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	items := make([]accountDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT
				a.id, a.code, a.name, a.type, a.is_active,
				COALESCE(SUM(jl.debit_cents), 0)::bigint,
				COALESCE(SUM(jl.credit_cents), 0)::bigint
			FROM accounts a
			LEFT JOIN journal_lines jl ON jl.account_id = a.id AND jl.tenant_id = a.tenant_id
			WHERE a.tenant_id = $1
			GROUP BY a.id
			ORDER BY a.code ASC
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item accountDTO
			if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Type, &item.IsActive, &item.TotalDebitCents, &item.TotalCreditCents); err != nil {
				return err
			}
			items = append(items, item)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to load chart of accounts")
		return
	}
	httpx.OK(c, items)
}

type createAccountReq struct {
	Code string `json:"code" binding:"required,min=2"`
	Name string `json:"name" binding:"required,min=2"`
	Type string `json:"type" binding:"required,oneof=asset liability equity revenue expense"`
}

func (h *Handler) createAccount(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var req createAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	var created accountDTO
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(c.Request.Context(), `
			INSERT INTO accounts (tenant_id, code, name, type)
			VALUES ($1, $2, $3, $4)
			RETURNING id, code, name, type, is_active
		`, tenantID, strings.TrimSpace(req.Code), strings.TrimSpace(req.Name), req.Type).Scan(
			&created.ID, &created.Code, &created.Name, &created.Type, &created.IsActive,
		)
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			httpx.Error(c, http.StatusConflict, "duplicate_account_code", "account code already exists")
			return
		}
		httpx.Error(c, http.StatusInternalServerError, "create_failed", "could not create account")
		return
	}
	httpx.Created(c, created)
}

// VoucherLineInput represents one debit or credit line of a double-entry voucher.
type VoucherLineInput struct {
	AccountID   string `json:"account_id" binding:"required,uuid"`
	DebitCents  int64  `json:"debit_cents" binding:"min=0"`
	CreditCents int64  `json:"credit_cents" binding:"min=0"`
	Memo        string `json:"memo"`
}

// ValidateVoucherLines ensures standard double-entry accounting invariants hold.
func ValidateVoucherLines(lines []VoucherLineInput) (int64, error) {
	if len(lines) < 2 {
		return 0, errors.New("a journal voucher requires at least two lines")
	}
	var totalDebit, totalCredit int64
	for _, l := range lines {
		if (l.DebitCents > 0 && l.CreditCents > 0) || (l.DebitCents == 0 && l.CreditCents == 0) {
			return 0, errors.New("each line must have either debit_cents > 0 or credit_cents > 0, not both")
		}
		totalDebit += l.DebitCents
		totalCredit += l.CreditCents
	}
	if totalDebit <= 0 || totalDebit != totalCredit {
		return 0, errors.New("total debits must equal total credits and be greater than zero")
	}
	return totalDebit, nil
}

type voucherLineDTO struct {
	ID          uuid.UUID `json:"id"`
	AccountID   uuid.UUID `json:"account_id"`
	AccountCode string    `json:"account_code"`
	AccountName string    `json:"account_name"`
	DebitCents  int64     `json:"debit_cents"`
	CreditCents int64     `json:"credit_cents"`
	Memo        string    `json:"memo"`
}

type voucherDTO struct {
	ID          uuid.UUID        `json:"id"`
	VoucherNo   string           `json:"voucher_no"`
	EntryDate   string           `json:"entry_date"`
	Description string           `json:"description"`
	Status      string           `json:"status"`
	CreatedAt   time.Time        `json:"created_at"`
	Lines       []voucherLineDTO `json:"lines"`
}

func (h *Handler) listVouchers(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	vouchers := make([]voucherDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT id, voucher_no, to_char(entry_date, 'YYYY-MM-DD'), description, status, created_at
			FROM journal_entries
			WHERE tenant_id = $1
			ORDER BY entry_date DESC, created_at DESC
			LIMIT 100
		`, tenantID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var v voucherDTO
			if err := rows.Scan(&v.ID, &v.VoucherNo, &v.EntryDate, &v.Description, &v.Status, &v.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			v.Lines = make([]voucherLineDTO, 0)
			vouchers = append(vouchers, v)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		for i := range vouchers {
			lRows, err := tx.Query(c.Request.Context(), `
				SELECT jl.id, jl.account_id, a.code, a.name, jl.debit_cents, jl.credit_cents, jl.memo
				FROM journal_lines jl
				JOIN accounts a ON a.id = jl.account_id
				WHERE jl.tenant_id = $1 AND jl.journal_entry_id = $2
			`, tenantID, vouchers[i].ID)
			if err != nil {
				return err
			}
			for lRows.Next() {
				var l voucherLineDTO
				if err := lRows.Scan(&l.ID, &l.AccountID, &l.AccountCode, &l.AccountName, &l.DebitCents, &l.CreditCents, &l.Memo); err != nil {
					lRows.Close()
					return err
				}
				vouchers[i].Lines = append(vouchers[i].Lines, l)
			}
			lRows.Close()
		}
		return nil
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch journal vouchers")
		return
	}
	httpx.OK(c, vouchers)
}

type createVoucherReq struct {
	VoucherNo   string             `json:"voucher_no" binding:"required"`
	EntryDate   string             `json:"entry_date" binding:"required"`
	Description string             `json:"description"`
	Lines       []VoucherLineInput `json:"lines" binding:"required"`
}

func (h *Handler) createVoucher(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	userID, _ := auth.UserIDFromContext(c)

	var req createVoucherReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if _, err := ValidateVoucherLines(req.Lines); err != nil {
		httpx.Error(c, http.StatusBadRequest, "unbalanced_voucher", err.Error())
		return
	}
	entryDate, err := time.Parse("2006-01-02", req.EntryDate)
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid_date", "entry_date must use YYYY-MM-DD format")
		return
	}

	var entryID uuid.UUID
	err = db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(c.Request.Context(), `
			INSERT INTO journal_entries (tenant_id, voucher_no, entry_date, description, status, created_by, posted_at)
			VALUES ($1, $2, $3, $4, 'posted', $5, NOW())
			RETURNING id
		`, tenantID, strings.TrimSpace(req.VoucherNo), entryDate, strings.TrimSpace(req.Description), userID).Scan(&entryID); err != nil {
			return err
		}

		for _, line := range req.Lines {
			accID, _ := uuid.Parse(line.AccountID)
			if _, err := tx.Exec(c.Request.Context(), `
				INSERT INTO journal_lines (tenant_id, journal_entry_id, account_id, debit_cents, credit_cents, memo)
				VALUES ($1, $2, $3, $4, $5, $6)
			`, tenantID, entryID, accID, line.DebitCents, line.CreditCents, strings.TrimSpace(line.Memo)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			httpx.Error(c, http.StatusConflict, "duplicate_voucher", "voucher_no already exists")
			return
		}
		httpx.Error(c, http.StatusBadRequest, "voucher_failed", "could not post journal voucher")
		return
	}

	httpx.Created(c, gin.H{"id": entryID, "voucher_no": req.VoucherNo, "status": "posted"})
}

