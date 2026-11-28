"use client";

import { Badge } from "@erp/ui";
import { formatCents } from "@/shared/api/client";
import { useAdminOverview } from "./hooks";

function KpiCard({
  label,
  value,
  trend,
  positive = true,
}: {
  label: string;
  value: string | number;
  trend: string;
  positive?: boolean;
}) {
  return (
    <div className="rounded-lg border border-neutral-200 bg-white p-4">
      <div className="flex items-center justify-between">
        <span className="text-xs font-medium text-neutral-500">{label}</span>
        <span
          className={`rounded px-1.5 py-0.5 text-[11px] font-medium tabular-nums ${
            positive ? "bg-emerald-50 text-emerald-700" : "bg-amber-50 text-amber-700"
          }`}
        >
          {trend}
        </span>
      </div>
      <p className="mt-2 text-2xl font-semibold tracking-tight text-neutral-900 tabular-nums">{value}</p>
    </div>
  );
}

export function OverviewView() {
  const { data: overview, isLoading } = useAdminOverview();

  if (isLoading || !overview) {
    return <p className="text-xs text-neutral-500">Loading platform metrics...</p>;
  }

  const maxRev = Math.max(...overview.monthly_revenue.map((m) => m.revenue_cents), 100);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-lg font-semibold tracking-tight text-neutral-900">Platform Overview</h1>
        <p className="text-xs text-neutral-500">
          Real-time SaaS recurring revenue, tenant lifecycle distribution, and module adoption.
        </p>
      </div>

      {/* 5 compact KPI cards */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <KpiCard
          label="MRR"
          value={formatCents(overview.mrr_cents)}
          trend={`+${overview.mrr_trend_pct.toFixed(1)}%`}
        />
        <KpiCard
          label="ARR"
          value={formatCents(overview.arr_cents)}
          trend="+12.4%"
        />
        <KpiCard
          label="Active Tenants"
          value={overview.active_tenants}
          trend={`${overview.total_tenants} total`}
        />
        <KpiCard
          label="Trial / Suspended"
          value={`${overview.trial_tenants} / ${overview.suspended_tenants}`}
          trend={`${overview.archived_tenants} archived`}
          positive={overview.suspended_tenants === 0}
        />
        <KpiCard
          label="Churn Rate"
          value={`${overview.churn_rate_pct.toFixed(1)}%`}
          trend={overview.churn_rate_pct <= 5 ? "Healthy" : "Elevated"}
          positive={overview.churn_rate_pct <= 5}
        />
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        {/* Revenue Growth Chart */}
        <div className="rounded-lg border border-neutral-200 bg-white p-4 lg:col-span-2">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h2 className="text-sm font-semibold text-neutral-900">Revenue Growth (6 Months)</h2>
              <p className="text-xs text-neutral-500">Monthly subscription collections and new tenant signups</p>
            </div>
            <span className="text-xs font-medium text-neutral-500 tabular-nums">
              Current MRR {formatCents(overview.mrr_cents)}
            </span>
          </div>
          <div className="flex h-44 items-end gap-3 border-b border-neutral-100 pb-2">
            {overview.monthly_revenue.map((pt) => {
              const heightPct = Math.max(8, Math.round((pt.revenue_cents / maxRev) * 100));
              return (
                <div key={pt.month} className="flex flex-1 flex-col items-center gap-1.5">
                  <span className="text-[10px] font-medium text-neutral-500 tabular-nums">
                    {formatCents(pt.revenue_cents)}
                  </span>
                  <div className="flex h-28 w-full items-end rounded bg-neutral-50 px-1.5">
                    <div
                      className="w-full rounded-t bg-neutral-900 transition-all"
                      style={{ height: `${heightPct}%` }}
                    />
                  </div>
                  <div className="text-center">
                    <p className="text-[11px] font-medium text-neutral-700">{pt.month}</p>
                    <p className="text-[10px] text-neutral-400">+{pt.signups} orgs</p>
                  </div>
                </div>
              );
            })}
          </div>
        </div>

        {/* Module Popularity Breakdown */}
        <div className="rounded-lg border border-neutral-200 bg-white p-4">
          <h2 className="text-sm font-semibold text-neutral-900">Module Popularity</h2>
          <p className="mb-4 text-xs text-neutral-500">Adoption across active & trial workspaces</p>
          <div className="space-y-4">
            {overview.module_adoption.map((mod) => (
              <div key={mod.module} className="space-y-1.5">
                <div className="flex items-center justify-between text-xs">
                  <span className="font-medium capitalize text-neutral-800">{mod.module}</span>
                  <span className="text-neutral-500 tabular-nums">
                    {mod.count} orgs ({mod.pct.toFixed(0)}%)
                  </span>
                </div>
                <div className="h-1.5 w-full overflow-hidden rounded-full bg-neutral-100">
                  <div
                    className="h-full rounded-full bg-neutral-900"
                    style={{ width: `${Math.min(100, Math.round(mod.pct))}%` }}
                  />
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* Recent Signups / Failed Payments Feed */}
      <div className="rounded-lg border border-neutral-200 bg-white">
        <div className="border-b border-neutral-200 px-4 py-3">
          <h2 className="text-sm font-semibold text-neutral-900">Recent Signups & Billing Activity</h2>
        </div>
        <div className="divide-y divide-neutral-100">
          {overview.recent_events.length === 0 ? (
            <p className="px-4 py-6 text-xs text-neutral-500">No recent signup or payment events yet.</p>
          ) : (
            overview.recent_events.map((ev) => (
              <div key={ev.id} className="flex items-center justify-between px-4 py-2.5 text-xs">
                <div className="flex items-center gap-3">
                  <Badge
                    variant={
                      ev.kind === "payment_failed"
                        ? "danger"
                        : ev.kind === "tenant_signup"
                          ? "info"
                          : "success"
                    }
                  >
                    {ev.kind.replace("_", " ")}
                  </Badge>
                  <div>
                    <span className="font-medium text-neutral-900">{ev.tenant_name}</span>
                    <span className="ml-2 text-neutral-500">{ev.description}</span>
                  </div>
                </div>
                <div className="flex items-center gap-4 tabular-nums">
                  <span className="font-medium text-neutral-800">{formatCents(ev.amount_cents)}</span>
                  <span className="text-neutral-400">
                    {new Date(ev.occurred_at).toLocaleDateString()}
                  </span>
                </div>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}

