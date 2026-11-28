"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, Clock } from "lucide-react";
import { Button } from "@erp/ui";
import { apiClient } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";

export function useBillingStatus() {
  const { activeTenant } = useTenantSession();
  return useQuery({
    queryKey: ["billing", "status", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    refetchInterval: 60_000,
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/billing/status");
      if (error || !data) throw new Error("Failed to load billing status");
      return data.data;
    },
  });
}

export function SubscriptionBanner({
  onExpiredChange,
}: {
  onExpiredChange?: (expired: boolean) => void;
}) {
  const pathname = usePathname();
  const router = useRouter();
  const { data } = useBillingStatus();
  const [graceTriggered, setGraceTriggered] = React.useState(false);
  const [wallTriggered, setWallTriggered] = React.useState(false);

  React.useEffect(() => {
    const onGrace = () => setGraceTriggered(true);
    const onExpired = () => {
      setWallTriggered(true);
      onExpiredChange?.(true);
      if (pathname !== "/dashboard/billing") {
        router.replace("/dashboard/billing");
      }
    };
    window.addEventListener("erp:grace-period", onGrace);
    window.addEventListener("erp:subscription-expired", onExpired);
    return () => {
      window.removeEventListener("erp:grace-period", onGrace);
      window.removeEventListener("erp:subscription-expired", onExpired);
    };
  }, [pathname, router, onExpiredChange]);

  const sub = data?.subscription;
  const isExpired = wallTriggered || Boolean(sub?.is_expired);

  React.useEffect(() => {
    onExpiredChange?.(isExpired);
    if (isExpired && pathname !== "/dashboard/billing") {
      router.replace("/dashboard/billing");
    }
  }, [isExpired, pathname, router, onExpiredChange]);

  if (!sub && !graceTriggered && !wallTriggered) return null;

  if (isExpired) {
    return (
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-rose-300 bg-rose-50 px-4 py-3 text-xs text-rose-900">
        <div className="flex items-center gap-2.5">
          <AlertTriangle className="h-4 w-4 shrink-0 text-rose-600" />
          <span>
            <strong>Subscription expired:</strong> ERP modules are locked until your plan is renewed.
          </span>
        </div>
        {pathname !== "/dashboard/billing" && (
          <Link href="/dashboard/billing">
            <Button size="sm" variant="destructive">Renew Now</Button>
          </Link>
        )}
      </div>
    );
  }

  if (graceTriggered || sub?.in_grace_period || sub?.status === "past_due") {
    return (
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-rose-300 bg-rose-50 px-4 py-3 text-xs text-rose-900">
        <div className="flex items-center gap-2.5">
          <AlertTriangle className="h-4 w-4 shrink-0 text-rose-600" />
          <span>
            <strong>Grace Period Active:</strong> Your billing period ended. Renew within{" "}
            {sub?.grace_period_days ?? 3} days to avoid workspace suspension.
          </span>
        </div>
        <Link href="/dashboard/billing">
          <Button size="sm" variant="destructive">Renew Now</Button>
        </Link>
      </div>
    );
  }

  if (sub?.status === "trialing" && sub.days_remaining <= 4) {
    return (
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-amber-200 bg-amber-50 px-4 py-2.5 text-xs text-amber-900">
        <div className="flex items-center gap-2">
          <Clock className="h-4 w-4 shrink-0 text-amber-600" />
          <span>
            Your 14-day free trial ends in{" "}
            <strong>{Math.max(0, sub.days_remaining)} day(s)</strong> ({sub.plan_name} plan).
          </span>
        </div>
        <Link href="/dashboard/billing">
          <Button size="sm" variant="outline">Upgrade / Renew</Button>
        </Link>
      </div>
    );
  }

  return null;
}

