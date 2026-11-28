"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";

export function useEmployees() {
  const { activeTenant } = useTenantSession();
  return useQuery({
    queryKey: ["hrm", "employees", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/hrm/employees");
      if (error || !data) throw new Error("Failed to load employees");
      return data.data;
    },
  });
}

export function usePayrollRuns() {
  const { activeTenant } = useTenantSession();
  return useQuery({
    queryKey: ["hrm", "payroll", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/hrm/payroll");
      if (error || !data) throw new Error("Failed to load payroll runs");
      return data.data;
    },
  });
}

export function useCreateEmployee() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: {
      employee_code: string;
      full_name: string;
      email: string;
      designation?: string;
      base_salary_cents: number;
    }) => {
      const { error } = await apiClient.POST("/hrm/employees", { body });
      if (error) throw new Error("Could not create employee");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["hrm"] }),
  });
}

export function useRunPayroll() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { period_start: string; period_end: string }) => {
      const { error } = await apiClient.POST("/hrm/payroll", { body });
      if (error) throw new Error("Could not run payroll");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["hrm"] }),
  });
}

