"use client";

import * as React from "react";
import type { ColumnDef } from "@tanstack/react-table";
import type { Schemas } from "@erp/api-contract";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { DataTable } from "@/shared/components/data-table";
import { FormField, Input, SelectInput } from "@/shared/components/form-inputs";
import { formatCents } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";
import {
  useCreateProduct,
  useProducts,
  useRecordMovement,
  useStockMovements,
  useWarehouses,
} from "./hooks";

export function InventoryView() {
  const { activeTenant } = useTenantSession();
  const currency = activeTenant?.currency ?? "USD";
  const { data: warehouses = [] } = useWarehouses();
  const { data: products = [], isLoading } = useProducts();
  const { data: movements = [] } = useStockMovements();
  const createProduct = useCreateProduct();
  const recordMovement = useRecordMovement();

  const [sku, setSku] = React.useState("");
  const [name, setName] = React.useState("");
  const [unit, setUnit] = React.useState("pcs");
  const [price, setPrice] = React.useState("25.00");

  const [warehouseId, setWarehouseId] = React.useState("");
  const [productId, setProductId] = React.useState("");
  const [moveType, setMoveType] = React.useState<"in" | "out" | "adjustment">("in");
  const [qty, setQty] = React.useState("10");
  const [reference, setReference] = React.useState("");

  React.useEffect(() => {
    if (warehouses[0] && !warehouseId) setWarehouseId(warehouses[0].id);
    if (products[0] && !productId) setProductId(products[0].id);
  }, [warehouses, products, warehouseId, productId]);

  const columns: ColumnDef<Schemas["Product"]>[] = [
    { accessorKey: "sku", header: "SKU" },
    { accessorKey: "name", header: "Product" },
    { accessorKey: "unit", header: "Unit" },
    {
      accessorKey: "unit_price_cents",
      header: "Price",
      cell: ({ row }) => formatCents(row.original.unit_price_cents, currency),
    },
    {
      accessorKey: "total_quantity",
      header: "On Hand",
      cell: ({ row }) => {
        const low = row.original.total_quantity <= row.original.reorder_level;
        return (
          <Badge variant={low ? "warning" : "success"}>
            {row.original.total_quantity} {row.original.unit}
          </Badge>
        );
      },
    },
  ];

  async function handleCreateProduct(e: React.FormEvent) {
    e.preventDefault();
    const cents = Math.round(parseFloat(price || "0") * 100);
    await createProduct.mutateAsync({
      sku,
      name,
      unit,
      unit_price_cents: cents,
      cost_price_cents: Math.round(cents * 0.7),
      reorder_level: 5,
    });
    setSku("");
    setName("");
  }

  async function handleMovement(e: React.FormEvent) {
    e.preventDefault();
    if (!warehouseId || !productId) return;
    await recordMovement.mutateAsync({
      warehouse_id: warehouseId,
      product_id: productId,
      type: moveType,
      quantity: parseInt(qty || "0", 10),
      reference,
    });
    setReference("");
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">Inventory & Warehousing</h1>
        <p className="text-sm text-slate-500">
          Track multi-warehouse stock levels and immutable inventory ledger movements.
        </p>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Create Product</CardTitle>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleCreateProduct} className="grid gap-3 sm:grid-cols-2">
              <FormField label="SKU">
                <Input value={sku} onChange={(e) => setSku(e.target.value)} placeholder="SKU-101" required />
              </FormField>
              <FormField label="Product Name">
                <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Industrial Barcode Scanner" required />
              </FormField>
              <FormField label="Unit">
                <Input value={unit} onChange={(e) => setUnit(e.target.value)} required />
              </FormField>
              <FormField label={`Unit Price (${currency})`}>
                <Input type="number" step="0.01" value={price} onChange={(e) => setPrice(e.target.value)} required />
              </FormField>
              <div className="sm:col-span-2">
                <Button type="submit" disabled={createProduct.isPending}>
                  {createProduct.isPending ? "Saving..." : "Add Product"}
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Record Stock Movement</CardTitle>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleMovement} className="grid gap-3 sm:grid-cols-2">
              <FormField label="Warehouse">
                <SelectInput value={warehouseId} onChange={(e) => setWarehouseId(e.target.value)}>
                  {warehouses.map((w) => (
                    <option key={w.id} value={w.id}>
                      {w.code} - {w.name}
                    </option>
                  ))}
                </SelectInput>
              </FormField>
              <FormField label="Product">
                <SelectInput value={productId} onChange={(e) => setProductId(e.target.value)}>
                  {products.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.sku} - {p.name}
                    </option>
                  ))}
                </SelectInput>
              </FormField>
              <FormField label="Movement Type">
                <SelectInput value={moveType} onChange={(e) => setMoveType(e.target.value as typeof moveType)}>
                  <option value="in">Stock In (Receive)</option>
                  <option value="out">Stock Out (Dispatch)</option>
                  <option value="adjustment">Adjustment</option>
                </SelectInput>
              </FormField>
              <FormField label="Quantity">
                <Input type="number" value={qty} onChange={(e) => setQty(e.target.value)} required />
              </FormField>
              <FormField label="Reference" className="sm:col-span-2">
                <Input value={reference} onChange={(e) => setReference(e.target.value)} placeholder="PO-2026-014" />
              </FormField>
              <div className="sm:col-span-2">
                <Button type="submit" disabled={recordMovement.isPending || products.length === 0}>
                  {recordMovement.isPending ? "Recording..." : "Post Stock Movement"}
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Product Catalog & Stock</CardTitle>
        </CardHeader>
        <CardContent>
          {isLoading ? (
            <p className="text-sm text-slate-500">Loading products...</p>
          ) : (
            <DataTable columns={columns} data={products} searchPlaceholder="Search SKU or product..." />
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Recent Stock Movements ({movements.length})</CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          {movements.length === 0 ? (
            <p className="text-sm text-slate-500">No stock movements recorded yet.</p>
          ) : (
            movements.map((m) => (
              <div key={m.id} className="flex items-center justify-between rounded-lg border border-slate-200 p-3 text-sm">
                <div>
                  <p className="font-medium text-slate-900">
                    {m.sku} — {m.product_name}
                  </p>
                  <p className="text-xs text-slate-500">
                    {m.warehouse_name} {m.reference ? `• Ref: ${m.reference}` : ""}
                  </p>
                </div>
                <Badge variant={m.quantity > 0 ? "success" : "danger"}>
                  {m.quantity > 0 ? `+${m.quantity}` : m.quantity} ({m.type})
                </Badge>
              </div>
            ))
          )}
        </CardContent>
      </Card>
    </div>
  );
}

