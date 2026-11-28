import { createErpApiClient, type Schemas } from "@erp/api-contract";

const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1";

const ACCESS_TOKEN_KEY = "erp_access_token";
const REFRESH_TOKEN_KEY = "erp_refresh_token";
const ACTIVE_TENANT_KEY = "erp_active_tenant_id";
const USER_KEY = "erp_user";
const TENANTS_KEY = "erp_tenants";

export interface StoredSession {
  accessToken: string;
  refreshToken: string;
  activeTenantId: string;
  user: Schemas["UserSummary"];
  tenants: Schemas["TenantSummary"][];
}

export function loadSession(): StoredSession | null {
  if (typeof window === "undefined") return null;
  const accessToken = localStorage.getItem(ACCESS_TOKEN_KEY);
  const userRaw = localStorage.getItem(USER_KEY);
  const tenantsRaw = localStorage.getItem(TENANTS_KEY);
  if (!accessToken || !userRaw) return null;

  try {
    const user = JSON.parse(userRaw) as Schemas["UserSummary"];
    const tenants = tenantsRaw ? (JSON.parse(tenantsRaw) as Schemas["TenantSummary"][]) : [];
    const activeTenantId = localStorage.getItem(ACTIVE_TENANT_KEY) ?? tenants[0]?.id ?? "";
    return {
      accessToken,
      refreshToken: localStorage.getItem(REFRESH_TOKEN_KEY) ?? "",
      activeTenantId,
      user,
      tenants,
    };
  } catch {
    return null;
  }
}

export function saveSession(auth: Schemas["AuthResponse"]) {
  if (typeof window === "undefined") return;
  localStorage.setItem(ACCESS_TOKEN_KEY, auth.access_token);
  localStorage.setItem(REFRESH_TOKEN_KEY, auth.refresh_token);
  localStorage.setItem(USER_KEY, JSON.stringify(auth.user));
  localStorage.setItem(TENANTS_KEY, JSON.stringify(auth.tenants));
  if (auth.tenants[0]?.id) {
    localStorage.setItem(ACTIVE_TENANT_KEY, auth.tenants[0].id);
  }
}

export function setActiveTenantStorage(tenantId: string) {
  if (typeof window === "undefined") return;
  localStorage.setItem(ACTIVE_TENANT_KEY, tenantId);
}

export function clearSession() {
  if (typeof window === "undefined") return;
  localStorage.removeItem(ACCESS_TOKEN_KEY);
  localStorage.removeItem(REFRESH_TOKEN_KEY);
  localStorage.removeItem(ACTIVE_TENANT_KEY);
  localStorage.removeItem(USER_KEY);
  localStorage.removeItem(TENANTS_KEY);
}

export const apiClient = createErpApiClient(
  API_BASE_URL,
  () => {
    if (typeof window === "undefined") return {};
    const token = localStorage.getItem(ACCESS_TOKEN_KEY);
    const tenantId = localStorage.getItem(ACTIVE_TENANT_KEY);
    return {
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(tenantId ? { "X-Tenant-ID": tenantId } : {}),
    };
  },
  (response) => {
    if (typeof window === "undefined") return;
    if (response.headers.get("X-Subscription-Warning") === "GRACE_PERIOD") {
      window.dispatchEvent(new CustomEvent("erp:grace-period"));
    }
    if (response.status === 402) {
      window.dispatchEvent(new CustomEvent("erp:subscription-expired"));
    }
  }
);

export function formatCents(cents: number, currency = "USD"): string {
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency,
  }).format((cents ?? 0) / 100);
}

