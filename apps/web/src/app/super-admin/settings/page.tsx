"use client";

import { useTenantSession } from "@/shared/providers/app-provider";

export default function SuperAdminSettingsPage() {
  const { session } = useTenantSession();

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-lg font-semibold tracking-tight text-neutral-900">Platform Settings</h1>
        <p className="text-xs text-neutral-500">
          Security posture, RLS enforcement, and super-admin operator details.
        </p>
      </div>

      <div className="max-w-xl divide-y divide-neutral-100 rounded-lg border border-neutral-200 bg-white text-xs">
        <div className="flex items-center justify-between px-4 py-3">
          <span className="font-medium text-neutral-700">Operator Email</span>
          <span className="font-mono text-neutral-900">{session?.user.email}</span>
        </div>
        <div className="flex items-center justify-between px-4 py-3">
          <span className="font-medium text-neutral-700">Database Isolation</span>
          <span className="text-neutral-600">PostgreSQL Row-Level Security (`FORCE ROW LEVEL SECURITY`)</span>
        </div>
        <div className="flex items-center justify-between px-4 py-3">
          <span className="font-medium text-neutral-700">Module Cache Key Pattern</span>
          <span className="font-mono text-neutral-600">tenant:{"{id}"}:modules</span>
        </div>
        <div className="flex items-center justify-between px-4 py-3">
          <span className="font-medium text-neutral-700">Impersonation Token TTL</span>
          <span className="text-neutral-600">15 minutes (audit-logged)</span>
        </div>
      </div>
    </div>
  );
}

