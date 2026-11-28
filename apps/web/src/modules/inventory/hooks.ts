"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";

export function useWarehouses() {
  const { activeTenant } = useTenantSession();
  return useQuery({
    queryKey: ["inventory", "warehouses", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/inventory/warehouses");
      if (error || !data) throw new Error("Failed to load warehouses");
      return data.data;
    },
  });
}

export function useProducts() {
  const { activeTenant } = useTenantSession();
  return useQuery({
    queryKey: ["inventory", "products", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/inventory/products");
      if (error || !data) throw new Error("Failed to load products");
      return data.data;
    },
  });
}

export function useStockMovements() {
  const { activeTenant } = useTenantSession();
  return useQuery({
    queryKey: ["inventory", "movements", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/inventory/movements");
      if (error || !data) throw new Error("Failed to load stock movements");
      return data.data;
    },
  });
}

export function useCreateProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: {
      sku: string;
      name: string;
      unit: string;
      unit_price_cents: number;
      cost_price_cents: number;
      reorder_level: number;
    }) => {
      const { error } = await apiClient.POST("/inventory/products", { body });
      if (error) throw new Error("Could not create product");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["inventory"] }),
  });
}

export function useRecordMovement() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: {
      warehouse_id: string;
      product_id: string;
      type: "in" | "out" | "adjustment";
      quantity: number;
      reference?: string;
    }) => {
      const { error } = await apiClient.POST("/inventory/movements", { body });
      if (error) throw new Error("Could not record stock movement");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["inventory"] }),
  });
}

