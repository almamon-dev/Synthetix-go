-- name: ListWarehouses :many
SELECT id, code, name, location, is_active, created_at
FROM warehouses
WHERE tenant_id = $1
ORDER BY code ASC;

-- name: ListProductsWithStock :many
SELECT
    p.id,
    p.sku,
    p.name,
    p.unit,
    p.unit_price_cents,
    p.cost_price_cents,
    p.reorder_level,
    p.is_active,
    COALESCE(SUM(sl.quantity), 0)::integer AS total_quantity
FROM products p
LEFT JOIN stock_levels sl ON sl.product_id = p.id AND sl.tenant_id = p.tenant_id
WHERE p.tenant_id = $1
GROUP BY p.id
ORDER BY p.name ASC;

-- name: ListStockMovements :many
SELECT
    sm.id,
    sm.warehouse_id,
    w.name AS warehouse_name,
    sm.product_id,
    p.sku,
    p.name AS product_name,
    sm.type,
    sm.quantity,
    sm.reference,
    sm.created_at
FROM stock_movements sm
JOIN warehouses w ON w.id = sm.warehouse_id
JOIN products p ON p.id = sm.product_id
WHERE sm.tenant_id = $1
ORDER BY sm.created_at DESC
LIMIT $2;

