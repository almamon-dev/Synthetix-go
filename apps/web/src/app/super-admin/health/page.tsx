"use client";

import { Badge } from "@erp/ui";
import { useAdminHealth } from "@/modules/superadmin/hooks";

export default function SuperAdminHealthPage() {
  const { data: health, isLoading } = useAdminHealth();

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-lg font-semibold tracking-tight text-neutral-900">System Health</h1>
        <p className="text-xs text-neutral-500">
          PostgreSQL RLS pool, Redis module cache, and Go API runtime telemetry.
        </p>
      </div>

      {isLoading || !health ? (
        <p className="text-xs text-neutral-500">Collecting runtime telemetry...</p>
      ) : (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div className="rounded-lg border border-neutral-200 bg-white p-4">
            <div className="flex items-center justify-between text-xs">
              <span className="font-medium text-neutral-500">PostgreSQL 16</span>
              <Badge variant={health.postgres_ok ? "success" : "danger"}>
                {health.postgres_ok ? "Healthy" : "Down"}
              </Badge>
            </div>
            <p className="mt-2 text-2xl font-semibold tabular-nums text-neutral-900">
              {health.postgres_latency_ms} ms
            </p>
          </div>

          <div className="rounded-lg border border-neutral-200 bg-white p-4">
            <div className="flex items-center justify-between text-xs">
              <span className="font-medium text-neutral-500">Redis 7 Cache</span>
              <Badge variant={health.redis_ok ? "success" : "danger"}>
                {health.redis_ok ? "Healthy" : "Down"}
              </Badge>
            </div>
            <p className="mt-2 text-2xl font-semibold tabular-nums text-neutral-900">
              {health.redis_latency_ms} ms
            </p>
          </div>

          <div className="rounded-lg border border-neutral-200 bg-white p-4">
            <span className="text-xs font-medium text-neutral-500">Go Runtime Memory</span>
            <p className="mt-2 text-2xl font-semibold tabular-nums text-neutral-900">
              {health.memory_alloc_mb.toFixed(1)} MB
            </p>
            <p className="mt-1 text-[11px] text-neutral-400">
              {health.goroutines} goroutines • {health.cpu_cores} vCPU
            </p>
          </div>

          <div className="rounded-lg border border-neutral-200 bg-white p-4">
            <span className="text-xs font-medium text-neutral-500">Audit Events</span>
            <p className="mt-2 text-2xl font-semibold tabular-nums text-neutral-900">
              {health.audit_logs_count}
            </p>
            <p className="mt-1 text-[11px] text-neutral-400">
              Synced {new Date(health.server_time).toLocaleTimeString()}
            </p>
          </div>
        </div>
      )}
    </div>
  );
}

