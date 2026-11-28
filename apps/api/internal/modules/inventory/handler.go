package inventory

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

var errInsufficientStock = errors.New("insufficient stock in warehouse")
var errProductQuota = errors.New("product quota reached")

// Handler exposes HTTP endpoints for warehouses, products, and stock movements.
type Handler struct {
	pool *pgxpool.Pool
}

// NewHandler creates an inventory module HTTP handler.
func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

// RegisterRoutes mounts tenant-scoped inventory routes.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup, authMW, tenantMW, subMW gin.HandlerFunc) {
	group := v1.Group("/inventory", authMW, tenantMW, subMW, rbac.RequireModule("inventory"))
	{
		group.GET("/warehouses", rbac.RequirePermission("inventory.products.read"), h.listWarehouses)
		group.POST("/warehouses", rbac.RequirePermission("inventory.products.write"), h.createWarehouse)
		group.GET("/products", rbac.RequirePermission("inventory.products.read"), h.listProducts)
		group.POST("/products", rbac.RequirePermission("inventory.products.write"), h.createProduct)
		group.GET("/movements", rbac.RequirePermission("inventory.products.read"), h.listMovements)
		group.POST("/movements", rbac.RequirePermission("inventory.stock.write"), h.recordMovement)
	}
}

type warehouseDTO struct {
	ID       uuid.UUID `json:"id"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Location string    `json:"location"`
	IsActive bool      `json:"is_active"`
}

func (h *Handler) listWarehouses(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	items := make([]warehouseDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT id, code, name, location, is_active
			FROM warehouses
			WHERE tenant_id = $1
			ORDER BY code ASC
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var w warehouseDTO
			if err := rows.Scan(&w.ID, &w.Code, &w.Name, &w.Location, &w.IsActive); err != nil {
				return err
			}
			items = append(items, w)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch warehouses")
		return
	}
	httpx.OK(c, items)
}

type createWarehouseReq struct {
	Code     string `json:"code" binding:"required"`
	Name     string `json:"name" binding:"required"`
	Location string `json:"location"`
}

func (h *Handler) createWarehouse(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var req createWarehouseReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	var w warehouseDTO
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(c.Request.Context(), `
			INSERT INTO warehouses (tenant_id, code, name, location)
			VALUES ($1, $2, $3, $4)
			RETURNING id, code, name, location, is_active
		`, tenantID, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), strings.TrimSpace(req.Location)).Scan(
			&w.ID, &w.Code, &w.Name, &w.Location, &w.IsActive,
		)
	})
	if err != nil {
		httpx.Error(c, http.StatusConflict, "create_failed", "warehouse code already exists")
		return
	}
	httpx.Created(c, w)
}

type productDTO struct {
	ID             uuid.UUID `json:"id"`
	SKU            string    `json:"sku"`
	Name           string    `json:"name"`
	Unit           string    `json:"unit"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	CostPriceCents int64     `json:"cost_price_cents"`
	ReorderLevel   int       `json:"reorder_level"`
	IsActive       bool      `json:"is_active"`
	TotalQuantity  int       `json:"total_quantity"`
}

func (h *Handler) listProducts(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	items := make([]productDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT
				p.id, p.sku, p.name, p.unit, p.unit_price_cents, p.cost_price_cents,
				p.reorder_level, p.is_active, COALESCE(SUM(sl.quantity), 0)::integer
			FROM products p
			LEFT JOIN stock_levels sl ON sl.product_id = p.id AND sl.tenant_id = p.tenant_id
			WHERE p.tenant_id = $1
			GROUP BY p.id
			ORDER BY p.name ASC
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p productDTO
			if err := rows.Scan(
				&p.ID, &p.SKU, &p.Name, &p.Unit, &p.UnitPriceCents, &p.CostPriceCents,
				&p.ReorderLevel, &p.IsActive, &p.TotalQuantity,
			); err != nil {
				return err
			}
			items = append(items, p)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch products")
		return
	}
	httpx.OK(c, items)
}

type createProductReq struct {
	SKU            string `json:"sku" binding:"required"`
	Name           string `json:"name" binding:"required"`
	Unit           string `json:"unit"`
	UnitPriceCents int64  `json:"unit_price_cents" binding:"min=0"`
	CostPriceCents int64  `json:"cost_price_cents" binding:"min=0"`
	ReorderLevel   int    `json:"reorder_level" binding:"min=0"`
}

func (h *Handler) createProduct(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var req createProductReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	unit := strings.TrimSpace(req.Unit)
	if unit == "" {
		unit = "pcs"
	}

	var out productDTO
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		var currentCount, maxAllowed int
		if err := tx.QueryRow(c.Request.Context(), `
			SELECT (SELECT COUNT(*) FROM products WHERE tenant_id = $1)::int,
			       (SELECT max_products FROM tenants WHERE id = $1)
		`, tenantID).Scan(&currentCount, &maxAllowed); err != nil {
			return err
		}
		if currentCount >= maxAllowed {
			return errProductQuota
		}

		return tx.QueryRow(c.Request.Context(), `
			INSERT INTO products (tenant_id, sku, name, unit, unit_price_cents, cost_price_cents, reorder_level)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, sku, name, unit, unit_price_cents, cost_price_cents, reorder_level, is_active
		`, tenantID, strings.ToUpper(strings.TrimSpace(req.SKU)), strings.TrimSpace(req.Name),
			unit, req.UnitPriceCents, req.CostPriceCents, req.ReorderLevel).Scan(
			&out.ID, &out.SKU, &out.Name, &out.Unit, &out.UnitPriceCents,
			&out.CostPriceCents, &out.ReorderLevel, &out.IsActive,
		)
	})
	if err != nil {
		if errors.Is(err, errProductQuota) {
			httpx.Error(c, http.StatusForbidden, "quota_exceeded", "product SKU limit reached for your current plan")
			return
		}
		httpx.Error(c, http.StatusConflict, "create_failed", "SKU already exists")
		return
	}
	httpx.Created(c, out)
}

type movementDTO struct {
	ID            uuid.UUID `json:"id"`
	WarehouseID   uuid.UUID `json:"warehouse_id"`
	WarehouseName string    `json:"warehouse_name"`
	ProductID     uuid.UUID `json:"product_id"`
	SKU           string    `json:"sku"`
	ProductName   string    `json:"product_name"`
	Type          string    `json:"type"`
	Quantity      int       `json:"quantity"`
	Reference     string    `json:"reference"`
	CreatedAt     time.Time `json:"created_at"`
}

func (h *Handler) listMovements(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	items := make([]movementDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT sm.id, sm.warehouse_id, w.name, sm.product_id, p.sku, p.name,
			       sm.type, sm.quantity, sm.reference, sm.created_at
			FROM stock_movements sm
			JOIN warehouses w ON w.id = sm.warehouse_id
			JOIN products p ON p.id = sm.product_id
			WHERE sm.tenant_id = $1
			ORDER BY sm.created_at DESC
			LIMIT 100
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m movementDTO
			if err := rows.Scan(
				&m.ID, &m.WarehouseID, &m.WarehouseName, &m.ProductID, &m.SKU, &m.ProductName,
				&m.Type, &m.Quantity, &m.Reference, &m.CreatedAt,
			); err != nil {
				return err
			}
			items = append(items, m)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch stock movements")
		return
	}
	httpx.OK(c, items)
}

type recordMovementReq struct {
	WarehouseID string `json:"warehouse_id" binding:"required,uuid"`
	ProductID   string `json:"product_id" binding:"required,uuid"`
	Type        string `json:"type" binding:"required,oneof=in out adjustment"`
	Quantity    int    `json:"quantity" binding:"required,ne=0"`
	Reference   string `json:"reference"`
	Notes       string `json:"notes"`
}

func (h *Handler) recordMovement(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	userID, _ := auth.UserIDFromContext(c)
	var req recordMovementReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	whID, _ := uuid.Parse(req.WarehouseID)
	prodID, _ := uuid.Parse(req.ProductID)

	delta := req.Quantity
	if req.Type == "out" {
		if req.Quantity < 0 {
			httpx.Error(c, http.StatusBadRequest, "invalid_quantity", "quantity must be positive for outbound movement")
			return
		}
		delta = -req.Quantity
	} else if req.Type == "in" && req.Quantity < 0 {
		httpx.Error(c, http.StatusBadRequest, "invalid_quantity", "quantity must be positive for inbound movement")
		return
	}

	var movementID uuid.UUID
	var newQty int
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		var currentQty int
		err := tx.QueryRow(c.Request.Context(), `
			SELECT quantity FROM stock_levels
			WHERE tenant_id = $1 AND warehouse_id = $2 AND product_id = $3
			FOR UPDATE
		`, tenantID, whID, prodID).Scan(&currentQty)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		newQty = currentQty + delta
		if newQty < 0 {
			return errInsufficientStock
		}

		if _, err := tx.Exec(c.Request.Context(), `
			INSERT INTO stock_levels (tenant_id, warehouse_id, product_id, quantity)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant_id, warehouse_id, product_id)
			DO UPDATE SET quantity = EXCLUDED.quantity, updated_at = NOW()
		`, tenantID, whID, prodID, newQty); err != nil {
			return err
		}

		return tx.QueryRow(c.Request.Context(), `
			INSERT INTO stock_movements (tenant_id, warehouse_id, product_id, type, quantity, reference, notes, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id
		`, tenantID, whID, prodID, req.Type, delta, strings.TrimSpace(req.Reference), strings.TrimSpace(req.Notes), userID).Scan(&movementID)
	})
	if err != nil {
		if errors.Is(err, errInsufficientStock) {
			httpx.Error(c, http.StatusConflict, "insufficient_stock", "warehouse does not have enough stock for outbound movement")
			return
		}
		httpx.Error(c, http.StatusBadRequest, "movement_failed", "could not record stock movement")
		return
	}
	httpx.Created(c, gin.H{"id": movementID, "new_quantity": newQty})
}

