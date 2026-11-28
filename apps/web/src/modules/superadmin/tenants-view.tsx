"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { LogIn, Search, X } from "lucide-react";
import type { Schemas } from "@erp/api-contract";
import { Badge, Button, Input } from "@erp/ui";
import { formatCents } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";
import {
  useAdminTenants,
  useImpersonateTenant,
  useUpdateTenantModules,
  useUpdateTenantStatus,
} from "./hooks";

const ALL_MODULES = ["accounting", "hrm", "inventory"] as const;

export function TenantsView() {
  const router = useRouter();
  const { setAuth } = useTenantSession();
  const [page, setPage] = React.useState(1);
  const [search, setSearch] = React.useState("");
  const [statusFilter, setStatusFilter] = React.useState("all");
  const [selected, setSelected] = React.useState<Schemas["SuperAdminTenant"] | null>(null);
  const [extendDays, setExtendDays] = React.useState("14");
  const [statusReason, setStatusReason] = React.useState("");

  const { data, isLoading } = useAdminTenants({
    page,
    pageSize: 15,
    q: search,
    status: statusFilter,
  });

  const updateModules = useUpdateTenantModules();
  const updateStatus = useUpdateTenantStatus();
  const impersonate = useImpersonateTenant();

  const items = data?.items ?? [];
  const total = data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / 15));

  // Keep drawer synced with refreshed query data
  React.useEffect(() => {
    if (!selected) return;
    const updated = items.find((t) => t.id === selected.id);
    if (updated) setSelected(updated);
  }, [items, selected]);

  async function handleToggleModule(tenant: Schemas["SuperAdminTenant"], mod: string) {
    const currentlyEnabled = tenant.enabled_modules.includes(mod);
    const nextOverrides: Record<string, boolean> = {
      ...(tenant.tenant_module_overrides ?? {}),
      [mod]: !currentlyEnabled,
    };
    await updateModules.mutateAsync({ id: tenant.id, overrides: nextOverrides });
  }

  async function handleImpersonate(tenantId: string) {
    const auth = await impersonate.mutateAsync(tenantId);
    setAuth(auth);
    router.push("/");
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-neutral-900">Tenants</h1>
          <p className="text-xs text-neutral-500">
            Manage workspace subscriptions, manual module overrides, trial extensions, and support impersonation.
          </p>
        </div>
        <span className="text-xs text-neutral-500 tabular-nums">{total} total workspaces</span>
      </div>

      {/* Filters */}
      <div className="flex flex-wrap items-center gap-2">
        <div className="relative w-full max-w-xs">
          <Search className="pointer-events-none absolute left-2.5 top-2.5 h-3.5 w-3.5 text-neutral-400" />
          <Input
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
            placeholder="Search company, domain, or email..."
            className="h-8 pl-8 text-xs"
          />
        </div>
        <select
          value={statusFilter}
          onChange={(e) => {
            setStatusFilter(e.target.value);
            setPage(1);
          }}
          className="h-8 rounded-md border border-neutral-200 bg-white px-2.5 text-xs text-neutral-700"
        >
          <option value="all">All statuses</option>
          <option value="active">Active</option>
          <option value="trial">Trial</option>
          <option value="suspended">Suspended</option>
          <option value="archived">Archived</option>
        </select>
      </div>

      {/* Compact Data Table */}
      <div className="overflow-x-auto rounded-lg border border-neutral-200 bg-white">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-neutral-200 bg-neutral-50 text-[11px] font-medium uppercase tracking-wider text-neutral-500">
            <tr>
              <th className="px-4 py-2.5">Tenant</th>
              <th className="px-4 py-2.5">Plan</th>
              <th className="px-4 py-2.5">Status</th>
              <th className="px-4 py-2.5">Users</th>
              <th className="px-4 py-2.5">MRR</th>
              <th className="px-4 py-2.5">Period End</th>
              <th className="px-4 py-2.5 text-right">Action</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-neutral-100">
            {isLoading ? (
              <tr>
                <td colSpan={7} className="px-4 py-8 text-center text-neutral-500">
                  Loading tenants...
                </td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td colSpan={7} className="px-4 py-8 text-center text-neutral-500">
                  No tenants match the current filter.
                </td>
              </tr>
            ) : (
              items.map((t) => (
                <tr
                  key={t.id}
                  onClick={() => setSelected(t)}
                  className="cursor-pointer transition-colors hover:bg-neutral-50"
                >
                  <td className="px-4 py-2.5">
                    <p className="font-medium text-neutral-900">{t.name}</p>
                    <p className="font-mono text-[11px] text-neutral-400">
                      {t.custom_domain || `${t.subdomain}.erp.saas`}
                    </p>
                  </td>
                  <td className="px-4 py-2.5 capitalize text-neutral-700">{t.plan}</td>
                  <td className="px-4 py-2.5">
                    <Badge variant={t.status === "active" || t.status === "trial" ? "success" : "danger"}>
                      {t.status}
                    </Badge>
                  </td>
                  <td className="px-4 py-2.5 tabular-nums text-neutral-700">
                    {t.user_count} / {t.max_users}
                  </td>
                  <td className="px-4 py-2.5 tabular-nums text-neutral-700">
                    {formatCents(t.mrr_cents)}
                  </td>
                  <td className="px-4 py-2.5 tabular-nums text-neutral-500">
                    {new Date(t.current_period_end).toLocaleDateString()}
                  </td>
                  <td className="px-4 py-2.5 text-right">
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={(e) => {
                        e.stopPropagation();
                        setSelected(t);
                      }}
                    >
                      Inspect
                    </Button>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {/* Pagination */}
      <div className="flex items-center justify-end gap-2 text-xs">
        <Button size="sm" variant="outline" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
          Previous
        </Button>
        <span className="text-neutral-500 tabular-nums">
          Page {page} of {totalPages}
        </span>
        <Button size="sm" variant="outline" disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)}>
          Next
        </Button>
      </div>

      {/* Slide-Over Drawer */}
      {selected && (
        <div className="fixed inset-0 z-50 flex justify-end bg-neutral-950/25">
          <div className="flex h-full w-full max-w-md flex-col border-l border-neutral-200 bg-white shadow-xl">
            <div className="flex items-center justify-between border-b border-neutral-200 px-5 py-3.5">
              <div>
                <h2 className="text-sm font-semibold text-neutral-900">{selected.name}</h2>
                <p className="font-mono text-[11px] text-neutral-500">{selected.id}</p>
              </div>
              <button
                type="button"
                onClick={() => setSelected(null)}
                className="rounded p-1 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-700"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="flex-1 space-y-5 overflow-y-auto p-5 text-xs">
              {/* Summary strip */}
              <div className="grid grid-cols-3 gap-2 rounded-md border border-neutral-200 bg-neutral-50 p-3">
                <div>
                  <p className="text-neutral-500">Status</p>
                  <p className="mt-0.5 font-semibold capitalize text-neutral-900">{selected.status}</p>
                </div>
                <div>
                  <p className="text-neutral-500">Plan</p>
                  <p className="mt-0.5 font-semibold capitalize text-neutral-900">{selected.plan}</p>
                </div>
                <div>
                  <p className="text-neutral-500">Expires</p>
                  <p className="mt-0.5 font-semibold tabular-nums text-neutral-900">
                    {new Date(selected.current_period_end).toLocaleDateString()}
                  </p>
                </div>
              </div>

              {/* (a) Module Override Toggle Switches */}
              <div className="space-y-2.5">
                <div>
                  <h3 className="font-semibold text-neutral-900">Module Overrides</h3>
                  <p className="text-[11px] text-neutral-500">
                    Toggling invalidates <code className="font-mono">tenant:{selected.id}:modules</code> in Redis immediately.
                  </p>
                </div>
                <div className="divide-y divide-neutral-100 rounded-md border border-neutral-200">
                  {ALL_MODULES.map((mod) => {
                    const enabled = selected.enabled_modules.includes(mod);
                    return (
                      <div key={mod} className="flex items-center justify-between px-3 py-2.5">
                        <span className="font-medium capitalize text-neutral-800">{mod}</span>
                        <button
                          type="button"
                          disabled={updateModules.isPending}
                          onClick={() => handleToggleModule(selected, mod)}
                          className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors ${
                            enabled ? "bg-neutral-900" : "bg-neutral-200"
                          }`}
                        >
                          <span
                            className={`inline-block h-4 w-4 transform rounded-full bg-white shadow transition ${
                              enabled ? "translate-x-4" : "translate-x-0"
                            }`}
                          />
                        </button>
                      </div>
                    );
                  })}
                </div>
              </div>

              {/* (b) Extend Trial Input */}
              <div className="space-y-2">
                <h3 className="font-semibold text-neutral-900">Extend Subscription / Trial</h3>
                <div className="flex gap-2">
                  <Input
                    type="number"
                    min="1"
                    value={extendDays}
                    onChange={(e) => setExtendDays(e.target.value)}
                    className="h-8 text-xs"
                  />
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={updateStatus.isPending}
                    onClick={() =>
                      updateStatus.mutate({
                        id: selected.id,
                        extend_trial_days: parseInt(extendDays || "14", 10),
                      })
                    }
                  >
                    Extend +{extendDays}d
                  </Button>
                </div>
              </div>

              {/* (c) Suspend / Activate Button */}
              <div className="space-y-2 border-t border-neutral-100 pt-4">
                <h3 className="font-semibold text-neutral-900">Lifecycle Controls</h3>
                <Input
                  value={statusReason}
                  onChange={(e) => setStatusReason(e.target.value)}
                  placeholder="Optional reason for audit log..."
                  className="h-8 text-xs"
                />
                <div className="flex gap-2">
                  {selected.status === "active" || selected.status === "trial" ? (
                    <Button
                      size="sm"
                      variant="destructive"
                      className="flex-1"
                      disabled={updateStatus.isPending}
                      onClick={() =>
                        updateStatus.mutate({ id: selected.id, status: "suspended", reason: statusReason })
                      }
                    >
                      Suspend Tenant
                    </Button>
                  ) : (
                    <Button
                      size="sm"
                      className="flex-1"
                      disabled={updateStatus.isPending}
                      onClick={() =>
                        updateStatus.mutate({ id: selected.id, status: "active", reason: statusReason })
                      }
                    >
                      Activate Tenant
                    </Button>
                  )}
                  {selected.status !== "archived" && (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={updateStatus.isPending}
                      onClick={() =>
                        updateStatus.mutate({ id: selected.id, status: "archived", reason: statusReason })
                      }
                    >
                      Archive
                    </Button>
                  )}
                </div>
              </div>

              {/* (d) Login as Tenant (15m Impersonation) */}
              <div className="space-y-2 border-t border-neutral-100 pt-4">
                <h3 className="font-semibold text-neutral-900">Support Impersonation</h3>
                <p className="text-[11px] text-neutral-500">
                  Issues a short-lived (15m) audit-logged JWT for this tenant&apos;s Owner account.
                </p>
                <Button
                  size="sm"
                  variant="outline"
                  className="w-full"
                  disabled={impersonate.isPending}
                  onClick={() => handleImpersonate(selected.id)}
                >
                  <LogIn className="h-3.5 w-3.5" />
                  {impersonate.isPending ? "Generating 15m session..." : "Login as Tenant"}
                </Button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

