"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { Schemas } from "@erp/api-contract";
import { apiClient } from "@/shared/api/client";

export function useAdminOverview() {
  return useQuery({
    queryKey: ["superadmin", "overview"],
    retry: false,
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/admin/overview");
      if (error || !data) throw new Error("Platform Super-Admin access required");
      return data.data;
    },
  });
}

export function useAdminTenants(params: {
  page: number;
  pageSize: number;
  q: string;
  status: string;
}) {
  return useQuery({
    queryKey: ["superadmin", "tenants", params],
    retry: false,
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/admin/tenants", {
        params: {
          query: {
            page: params.page,
            page_size: params.pageSize,
            q: params.q || undefined,
            status: params.status === "all" ? undefined : params.status,
          },
        },
      });
      if (error || !data) throw new Error("Failed to load tenants");
      return data.data;
    },
  });
}

export function useUpdateTenantModules() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, overrides }: { id: string; overrides: Record<string, boolean> }) => {
      const { error } = await apiClient.PATCH("/admin/tenants/{id}/modules", {
        params: { path: { id } },
        body: { overrides },
      });
      if (error) throw new Error("Failed to update module overrides");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["superadmin"] }),
  });
}

export function useUpdateTenantStatus() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      status,
      extend_trial_days,
      reason,
    }: {
      id: string;
      status?: "active" | "trial" | "suspended" | "archived";
      extend_trial_days?: number;
      reason?: string;
    }) => {
      const { error } = await apiClient.PATCH("/admin/tenants/{id}/status", {
        params: { path: { id } },
        body: { status, extend_trial_days, reason },
      });
      if (error) throw new Error("Failed to update tenant status");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["superadmin"] }),
  });
}

export function useImpersonateTenant() {
  return useMutation({
    mutationFn: async (id: string): Promise<Schemas["AuthResponse"]> => {
      const { data, error } = await apiClient.POST("/admin/tenants/{id}/impersonate", {
        params: { path: { id } },
      });
      if (error || !data) throw new Error("Failed to impersonate tenant owner");
      return data.data;
    },
  });
}

export function useAdminPlans() {
  return useQuery({
    queryKey: ["superadmin", "plans"],
    retry: false,
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/admin/plans");
      if (error || !data) throw new Error("Failed to load plans");
      return data.data;
    },
  });
}

export function useSavePlan() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      id?: string;
      code: string;
      name: string;
      description: string;
      monthly_price_cents: number;
      annual_price_cents: number;
      max_users: number;
      max_branches: number;
      max_employees: number;
      max_products: number;
      included_modules: string[];
      is_active: boolean;
    }) => {
      const { id, ...body } = input;
      if (id) {
        const { error } = await apiClient.PATCH("/admin/plans/{id}", {
          params: { path: { id } },
          body,
        });
        if (error) throw new Error("Failed to update plan");
        return;
      }
      const { error } = await apiClient.POST("/admin/plans", { body });
      if (error) throw new Error("Failed to create plan");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["superadmin", "plans"] }),
  });
}

export function useAdminBilling() {
  return useQuery({
    queryKey: ["superadmin", "billing"],
    retry: false,
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/admin/billing");
      if (error || !data) throw new Error("Failed to load billing events");
      return data.data;
    },
  });
}

export function useAdminInvoices() {
  return useQuery({
    queryKey: ["superadmin", "invoices"],
    retry: false,
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/admin/invoices");
      if (error || !data) throw new Error("Failed to load subscription invoices");
      return data.data;
    },
  });
}

export function useApproveInvoice() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const { error } = await apiClient.POST("/admin/invoices/{id}/approve", {
        params: { path: { id } },
      });
      if (error) throw new Error("Failed to approve invoice");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["superadmin"] }),
  });
}

export function useRejectInvoice() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const { error } = await apiClient.POST("/admin/invoices/{id}/reject", {
        params: { path: { id } },
      });
      if (error) throw new Error("Failed to reject invoice");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["superadmin", "invoices"] }),
  });
}

export function useAdminHealth() {
  return useQuery({
    queryKey: ["superadmin", "health"],
    retry: false,
    refetchInterval: 15_000,
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/admin/health");
      if (error || !data) throw new Error("Failed to load system health");
      return data.data;
    },
  });
}

export function useBootstrapPlatformAdmin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { error } = await apiClient.POST("/admin/bootstrap");
      if (error) throw new Error("A platform administrator already exists.");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["superadmin"] }),
  });
}

