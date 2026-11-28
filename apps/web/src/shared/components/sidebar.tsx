"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  BookOpen,
  Building2,
  CreditCard,
  GitBranch,
  LayoutDashboard,
  Lock,
  LogOut,
  Package,
  Settings,
  ShieldCheck,
  Users,
} from "lucide-react";
import { Badge, Button, cn } from "@erp/ui";
import { useTenantSession } from "@/shared/providers/app-provider";

const ERP_NAV_ITEMS = [
  { href: "/dashboard", label: "Overview", icon: LayoutDashboard, module: null },
  { href: "/accounting", label: "Accounting", icon: BookOpen, module: "accounting" },
  { href: "/hrm", label: "HRM & Payroll", icon: Users, module: "hrm" },
  { href: "/inventory", label: "Inventory", icon: Package, module: "inventory" },
];

const SETTINGS_NAV_ITEMS = [
  { href: "/dashboard/billing", label: "Billing & Plan", icon: CreditCard, alwaysUnlocked: true },
  { href: "/settings/company", label: "Company & Domain", icon: Settings, alwaysUnlocked: false },
  { href: "/settings/branches", label: "Multi-Branch", icon: GitBranch, alwaysUnlocked: false },
  { href: "/settings/team", label: "Team & RBAC", icon: ShieldCheck, alwaysUnlocked: false },
];

export function Sidebar({ locked = false }: { locked?: boolean }) {
  const pathname = usePathname();
  const router = useRouter();
  const { session, activeTenant, switchTenant, logout } = useTenantSession();
  const enabledModules = activeTenant?.enabled_modules ?? ["accounting", "hrm", "inventory"];

  return (
    <aside className="flex w-64 shrink-0 flex-col border-r border-slate-200 bg-white">
      <div className="border-b border-slate-200 p-4">
        <div className="flex items-center gap-2.5 font-semibold text-slate-900">
          {activeTenant?.logo_url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={activeTenant.logo_url}
              alt={activeTenant.name}
              className="h-8 w-8 rounded-lg border border-slate-200 object-cover"
            />
          ) : (
            <div
              className="flex h-8 w-8 items-center justify-center rounded-lg text-xs font-bold text-white"
              style={{ backgroundColor: activeTenant?.brand_color || "#0f172a" }}
            >
              {(activeTenant?.name ?? "SX").slice(0, 2).toUpperCase()}
            </div>
          )}
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm leading-none">{activeTenant?.name ?? "Synthetix ERP"}</p>
            <p className="mt-1 truncate text-[11px] font-normal text-slate-500">
              {activeTenant?.custom_domain || `${activeTenant?.subdomain || "tenant"}.erp.saas`}
            </p>
          </div>
        </div>

        {activeTenant && (
          <div className="mt-2.5 flex items-center gap-1.5">
            <Badge variant={locked ? "danger" : activeTenant.status === "active" || activeTenant.status === "trial" ? "success" : "danger"}>
              {locked ? "expired" : activeTenant.status}
            </Badge>
            <Badge variant="info">{activeTenant.plan}</Badge>
          </div>
        )}

        {session && session.tenants.length > 0 && (
          <div className="mt-3">
            <label className="mb-1 flex items-center gap-1 text-[11px] font-medium uppercase tracking-wider text-slate-500">
              <Building2 className="h-3 w-3" /> Active Company
            </label>
            <select
              value={activeTenant?.id ?? ""}
              onChange={(e) => switchTenant(e.target.value)}
              className="h-9 w-full rounded-md border border-slate-200 bg-slate-50 px-2.5 text-sm font-medium text-slate-900 focus:outline-none focus:ring-2 focus:ring-slate-900"
            >
              {session.tenants.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name} ({t.currency})
                </option>
              ))}
            </select>
          </div>
        )}
      </div>

      <nav className="flex-1 space-y-5 overflow-y-auto p-3">
        <div className="space-y-1">
          <p className="px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
            ERP Modules
          </p>
          {ERP_NAV_ITEMS.filter((item) => !item.module || enabledModules.includes(item.module)).map((item) => {
            const Icon = item.icon;
            const active =
              item.href === "/dashboard"
                ? pathname === "/" || pathname === "/dashboard"
                : pathname.startsWith(item.href);

            if (locked) {
              return (
                <div
                  key={item.href}
                  className="flex cursor-not-allowed items-center justify-between rounded-lg px-3 py-2 text-sm font-medium text-slate-400"
                >
                  <span className="flex items-center gap-2.5">
                    <Icon className="h-4 w-4" />
                    {item.label}
                  </span>
                  <Lock className="h-3.5 w-3.5" />
                </div>
              );
            }

            return (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
                  active
                    ? "bg-slate-900 text-white"
                    : "text-slate-600 hover:bg-slate-100 hover:text-slate-900"
                )}
              >
                <Icon className="h-4 w-4" />
                {item.label}
              </Link>
            );
          })}
        </div>

        <div className="space-y-1">
          <p className="px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
            Tenant Settings
          </p>
          {SETTINGS_NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const active = pathname.startsWith(item.href);

            if (locked && !item.alwaysUnlocked) {
              return (
                <div
                  key={item.href}
                  className="flex cursor-not-allowed items-center justify-between rounded-lg px-3 py-2 text-sm font-medium text-slate-400"
                >
                  <span className="flex items-center gap-2.5">
                    <Icon className="h-4 w-4" />
                    {item.label}
                  </span>
                  <Lock className="h-3.5 w-3.5" />
                </div>
              );
            }

            return (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
                  active
                    ? "bg-slate-900 text-white"
                    : "text-slate-600 hover:bg-slate-100 hover:text-slate-900"
                )}
              >
                <Icon className="h-4 w-4" />
                {item.label}
              </Link>
            );
          })}
        </div>
      </nav>

      <div className="border-t border-slate-200 p-4">
        <div className="mb-3 truncate">
          <p className="truncate text-sm font-medium text-slate-900">{session?.user.full_name}</p>
          <p className="truncate text-xs text-slate-500">{session?.user.email}</p>
        </div>
        <Button
          variant="outline"
          size="sm"
          className="w-full justify-start"
          onClick={() => {
            logout();
            router.push("/login");
          }}
        >
          <LogOut className="h-4 w-4" />
          Sign out
        </Button>
      </div>
    </aside>
  );
}
