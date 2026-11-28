"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Sidebar } from "@/shared/components/sidebar";
import { SubscriptionBanner } from "@/shared/components/SubscriptionBanner";
import { useTenantSession } from "@/shared/providers/app-provider";

export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const { session, ready } = useTenantSession();
  const [subscriptionLocked, setSubscriptionLocked] = React.useState(false);

  React.useEffect(() => {
    if (ready && !session) {
      router.replace("/login");
    }
  }, [ready, session, router]);

  if (!ready || !session) {
    return (
      <div className="flex min-h-screen items-center justify-center text-sm text-slate-500">
        Loading workspace...
      </div>
    );
  }

  return (
    <div className="flex min-h-screen">
      <Sidebar locked={subscriptionLocked} />
      <main className="flex-1 overflow-y-auto p-6 lg:p-8">
        <SubscriptionBanner onExpiredChange={setSubscriptionLocked} />
        {children}
      </main>
    </div>
  );
}
