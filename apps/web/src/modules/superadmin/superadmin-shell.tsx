"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Activity,
  ArrowUpRight,
  Building2,
  CreditCard,
  Layers,
  LayoutGrid,
  LogOut,
  Settings,
  Shield,
} from "lucide-react";
import { Button, cn } from "@erp/ui";
import { useTenantSession } from "@/shared/providers/app-provider";
import { useAdminOverview, useBootstrapPlatformAdmin } from "./hooks";

const NAV_ITEMS = [
  { href: "/super-admin/dashboard", label: "Overview", icon: LayoutGrid },
  { href: "/super-admin/tenants", label: "Tenants", icon: Building2 },
  { href: "/super-admin/plans", label: "Plans & Modules", icon: Layers },
  { href: "/super-admin/billing", label: "Billing & Payments", icon: CreditCard },
  { href: "/super-admin/health", label: "System Health", icon: Activity },
  { href: "/super-admin/settings", label: "Settings", icon: Settings },
];

export function SuperAdminShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { session, ready, logout } = useTenantSession();
  const { isError: accessDenied, isLoading: checkingAccess } = useAdminOverview();
  const bootstrap = useBootstrapPlatformAdmin();

  React.useEffect(() => {
    if (ready && !session) {
      router.replace("/login");
    }
  }, [ready, session, router]);

  if (!ready || !session) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[#fafafa] text-xs text-neutral-500">
        Loading strata-erp control plane...
      </div>
    );
  }

  return (
    <div className="flex min-h-screen bg-[#fafafa] text-neutral-900">
      <aside className="flex w-56 shrink-0 flex-col border-r border-neutral-200 bg-white">
        <div className="flex h-12 items-center gap-2 border-b border-neutral-200 px-4">
          <div className="flex h-6 w-6 items-center justify-center rounded bg-neutral-900 text-white">
            <Shield className="h-3.5 w-3.5" />
          </div>
          <div className="min-w-0">
            <p className="truncate text-xs font-semibold tracking-tight text-neutral-900">strata-erp</p>
            <p className="text-[10px] text-neutral-500">System Owner</p>
          </div>
        </div>

        <nav className="flex-1 space-y-0.5 p-2.5">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const active = pathname === item.href || pathname.startsWith(item.href + "/");
            return (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex items-center gap-2 rounded-md px-2.5 py-1.5 text-[13px] font-medium transition-colors",
                  active
                    ? "bg-neutral-100 text-neutral-950"
                    : "text-neutral-600 hover:bg-neutral-50 hover:text-neutral-900"
                )}
              >
                <Icon className="h-3.5 w-3.5 text-neutral-500" />
                {item.label}
              </Link>
            );
          })}
        </nav>

        <div className="space-y-2 border-t border-neutral-200 p-3">
          <Link
            href="/"
            className="flex items-center justify-between rounded-md border border-neutral-200 px-2.5 py-1.5 text-xs font-medium text-neutral-700 hover:bg-neutral-50"
          >
            <span>Tenant Workspace</span>
            <ArrowUpRight className="h-3.5 w-3.5 text-neutral-400" />
          </Link>
          <div className="flex items-center justify-between pt-1">
            <span className="truncate text-[11px] text-neutral-500">{session.user.email}</span>
            <button
              type="button"
              onClick={() => {
                logout();
                router.push("/login");
              }}
              className="rounded p-1 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-700"
              title="Sign out"
            >
              <LogOut className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      </aside>

      <div className="flex flex-1 flex-col">
        <header className="flex h-12 items-center justify-between border-b border-neutral-200 bg-white px-6">
          <div className="text-xs font-medium text-neutral-500">
            Platform Control Plane
          </div>
          <div className="flex items-center gap-2 text-[11px] text-neutral-500">
            <span className="inline-block h-1.5 w-1.5 rounded-full bg-emerald-500" />
            All control routes guarded by RequirePlatformAdmin
          </div>
        </header>

        <main className="flex-1 p-6">
          {checkingAccess ? (
            <p className="text-xs text-neutral-500">Verifying platform super-admin privileges...</p>
          ) : accessDenied ? (
            <div className="max-w-md rounded-lg border border-neutral-200 bg-white p-5 shadow-sm">
              <h2 className="text-sm font-semibold text-neutral-900">Platform Super-Admin Access Required</h2>
              <p className="mt-1.5 text-xs leading-relaxed text-neutral-600">
                Your current user ({session.user.email}) is not marked as a platform super-admin. If no platform admin exists yet, you can claim initial super-admin access below.
              </p>
              {bootstrap.error && (
                <p className="mt-2 rounded bg-rose-50 px-2.5 py-1.5 text-xs text-rose-700">
                  {(bootstrap.error as Error).message}
                </p>
              )}
              <div className="mt-4 flex gap-2">
                <Button size="sm" onClick={() => bootstrap.mutate()} disabled={bootstrap.isPending}>
                  {bootstrap.isPending ? "Claiming..." : "Claim Platform Super-Admin"}
                </Button>
                <Link href="/">
                  <Button size="sm" variant="outline">Back to ERP</Button>
                </Link>
              </div>
            </div>
          ) : (
            children
          )}
        </main>
      </div>
    </div>
  );
}

