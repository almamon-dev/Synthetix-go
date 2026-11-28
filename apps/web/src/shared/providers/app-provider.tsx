"use client";

import * as React from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { Schemas } from "@erp/api-contract";
import {
  clearSession,
  loadSession,
  saveSession,
  setActiveTenantStorage,
  type StoredSession,
} from "@/shared/api/client";

interface TenantContextValue {
  session: StoredSession | null;
  activeTenant: Schemas["TenantSummary"] | null;
  ready: boolean;
  setAuth: (auth: Schemas["AuthResponse"]) => void;
  switchTenant: (tenantId: string) => void;
  logout: () => void;
}

const TenantContext = React.createContext<TenantContextValue | undefined>(undefined);

export function AppProvider({ children }: { children: React.ReactNode }) {
  const [queryClient] = React.useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 30_000,
            retry: 1,
          },
        },
      })
  );

  const [session, setSession] = React.useState<StoredSession | null>(null);
  const [ready, setReady] = React.useState(false);

  React.useEffect(() => {
    setSession(loadSession());
    setReady(true);
  }, []);

  const setAuth = React.useCallback((auth: Schemas["AuthResponse"]) => {
    saveSession(auth);
    setSession(loadSession());
  }, []);

  const switchTenant = React.useCallback(
    (tenantId: string) => {
      setActiveTenantStorage(tenantId);
      setSession((prev) => (prev ? { ...prev, activeTenantId: tenantId } : null));
      queryClient.invalidateQueries();
    },
    [queryClient]
  );

  const logout = React.useCallback(() => {
    clearSession();
    setSession(null);
    queryClient.clear();
  }, [queryClient]);

  const activeTenant = React.useMemo(() => {
    if (!session) return null;
    return session.tenants.find((t) => t.id === session.activeTenantId) ?? session.tenants[0] ?? null;
  }, [session]);

  return (
    <QueryClientProvider client={queryClient}>
      <TenantContext.Provider value={{ session, activeTenant, ready, setAuth, switchTenant, logout }}>
        {children}
      </TenantContext.Provider>
    </QueryClientProvider>
  );
}

export function useTenantSession() {
  const ctx = React.useContext(TenantContext);
  if (!ctx) {
    throw new Error("useTenantSession must be used inside AppProvider");
  }
  return ctx;
}

