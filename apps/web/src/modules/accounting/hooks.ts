"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";

export function useAccounts() {
  const { activeTenant } = useTenantSession();
  return useQuery({
    queryKey: ["accounting", "accounts", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/accounting/accounts");
      if (error || !data) throw new Error("Failed to load accounts");
      return data.data;
    },
  });
}

export function useVouchers() {
  const { activeTenant } = useTenantSession();
  return useQuery({
    queryKey: ["accounting", "vouchers", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/accounting/vouchers");
      if (error || !data) throw new Error("Failed to load vouchers");
      return data.data;
    },
  });
}

export function useCreateAccount() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { code: string; name: string; type: "asset" | "liability" | "equity" | "revenue" | "expense" }) => {
      const { error } = await apiClient.POST("/accounting/accounts", { body });
      if (error) throw new Error("Could not create account");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["accounting"] }),
  });
}

export function useCreateVoucher() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: {
      voucher_no: string;
      entry_date: string;
      description?: string;
      lines: { account_id: string; debit_cents: number; credit_cents: number; memo?: string }[];
    }) => {
      const { error } = await apiClient.POST("/accounting/vouchers", { body });
      if (error) throw new Error("Could not post journal voucher");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["accounting"] }),
  });
}

