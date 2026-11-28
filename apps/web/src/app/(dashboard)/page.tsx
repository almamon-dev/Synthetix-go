"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Badge, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { apiClient } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";

export default function OverviewPage() {
  const { activeTenant } = useTenantSession();
  const { data: profile } = useQuery({
    queryKey: ["identity", "tenant", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/identity/tenant");
      if (error || !data) throw new Error("Failed to load tenant profile");
      return data.data;
    },
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">
            {activeTenant?.name ?? "ERP"} — Business Owner Dashboard
          </h1>
          <p className="text-sm text-slate-500">
            Domain:{" "}
            <span className="font-mono text-xs">
              {profile?.custom_domain || `${profile?.subdomain || activeTenant?.slug}.erp.saas`}
            </span>{" "}
            • Tenant ID: <span className="font-mono text-xs">{activeTenant?.id}</span>
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Badge variant="info">Plan: {activeTenant?.plan ?? "starter"}</Badge>
          <Badge variant="success">Role: {activeTenant?.role_name ?? "Owner"}</Badge>
        </div>
      </div>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Link href="/accounting">
          <Card className="transition-shadow hover:shadow-md">
            <CardHeader>
              <CardTitle className="text-sm text-slate-500">Journal Vouchers</CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-3xl font-bold text-slate-900">{profile?.usage.vouchers_count ?? 0}</p>
              <p className="mt-1 text-xs text-slate-500">Accounting & General Ledger</p>
            </CardContent>
          </Card>
        </Link>

        <Link href="/hrm">
          <Card className="transition-shadow hover:shadow-md">
            <CardHeader>
              <CardTitle className="text-sm text-slate-500">Employees</CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-3xl font-bold text-slate-900">
                {profile?.usage.employees_count ?? 0}
                <span className="text-sm font-normal text-slate-400"> / {profile?.max_employees ?? 50}</span>
              </p>
              <p className="mt-1 text-xs text-slate-500">Workforce & Payroll quota</p>
            </CardContent>
          </Card>
        </Link>

        <Link href="/inventory">
          <Card className="transition-shadow hover:shadow-md">
            <CardHeader>
              <CardTitle className="text-sm text-slate-500">Inventory SKUs</CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-3xl font-bold text-slate-900">
                {profile?.usage.products_count ?? 0}
                <span className="text-sm font-normal text-slate-400"> / {profile?.max_products ?? 500}</span>
              </p>
              <p className="mt-1 text-xs text-slate-500">Products & stock quota</p>
            </CardContent>
          </Card>
        </Link>

        <Link href="/settings/branches">
          <Card className="transition-shadow hover:shadow-md">
            <CardHeader>
              <CardTitle className="text-sm text-slate-500">Company Branches</CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-3xl font-bold text-slate-900">
                {profile?.usage.branches_count ?? 1}
                <span className="text-sm font-normal text-slate-400"> / {profile?.max_branches ?? 3}</span>
              </p>
              <p className="mt-1 text-xs text-slate-500">Multi-branch locations</p>
            </CardContent>
          </Card>
        </Link>
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <Link href="/settings/company">
          <Card className="transition-shadow hover:shadow-md">
            <CardHeader>
              <CardTitle className="text-base">Company Profile, Custom Domain & Brand Logo</CardTitle>
            </CardHeader>
            <CardContent className="text-sm text-slate-600">
              Update domain name, brand logo, contact details, resource usage monitoring, and tenant offboarding.
            </CardContent>
          </Card>
        </Link>

        <Link href="/settings/team">
          <Card className="transition-shadow hover:shadow-md">
            <CardHeader>
              <CardTitle className="text-base">Team Members & RBAC Roles</CardTitle>
            </CardHeader>
            <CardContent className="text-sm text-slate-600">
              Active seats: {profile?.usage.users_count ?? 1} / {profile?.max_users ?? 10}. Invite staff and assign roles.
            </CardContent>
          </Card>
        </Link>
      </div>
    </div>
  );
}
