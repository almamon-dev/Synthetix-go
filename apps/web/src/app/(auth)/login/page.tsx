"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  Activity,
  ArrowLeft,
  ArrowRight,
  Building2,
  Eye,
  EyeOff,
  Lock,
  Mail,
  Shield,
  ShieldCheck,
} from "lucide-react";
import { apiClient } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";

interface QuickDemoRole {
  id: string;
  label: string;
  subtitle: string;
  email: string;
  password: string;
  redirectTo: string;
  bgClass: string;
}

const ADMIN_HOST_DEMO_ROLE: QuickDemoRole = {
  id: "superadmin",
  label: "Super Admin",
  subtitle: "Platform Control Plane (admin.localhost)",
  email: "superadmin@synthetix.local",
  password: "Password123!",
  redirectTo: "/super-admin/dashboard",
  bgClass: "bg-[#0277a8] hover:bg-[#01648e]",
};

const TENANT_DEMO_ROLE: QuickDemoRole = {
  id: "tenant-owner",
  label: "Apex Horizon Ltd (Owner)",
  subtitle: "Apex Horizon Ltd • Enterprise Plan",
  email: "owner@apexhorizon.com",
  password: "Password123!",
  redirectTo: "/dashboard",
  bgClass: "bg-[#006a4e] hover:bg-[#00553e]",
};

export default function LoginPage() {
  const router = useRouter();
  const { setAuth } = useTenantSession();
  const [isAdminHost, setIsAdminHost] = React.useState(false);
  const [email, setEmail] = React.useState("");
  const [password, setPassword] = React.useState("");
  const [showPassword, setShowPassword] = React.useState(false);
  const [rememberMe, setRememberMe] = React.useState(true);
  const [showResetHelp, setShowResetHelp] = React.useState(false);
  const [filledDemo, setFilledDemo] = React.useState(false);
  const [error, setError] = React.useState("");
  const [loading, setLoading] = React.useState(false);

  React.useEffect(() => {
    const hostname = window.location.hostname.toLowerCase();
    setIsAdminHost(hostname.startsWith("admin."));
  }, []);

  const demoRole = isAdminHost ? ADMIN_HOST_DEMO_ROLE : TENANT_DEMO_ROLE;

  function handlePrefillDemo() {
    setEmail(demoRole.email);
    setPassword(demoRole.password);
    setFilledDemo(true);
    setError("");
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const normalizedEmail = email.trim().toLowerCase();
    if (!normalizedEmail) {
      setError("Please enter your workspace email address.");
      return;
    }
    if (password.trim().length < 4) {
      setError("Please enter a password (at least 4 characters).");
      return;
    }

    setError("");
    setLoading(true);
    try {
      const { data, error: apiErr } = await apiClient.POST("/auth/login", {
        body: { email: normalizedEmail, password: password.trim() },
      });
      if (apiErr || !data) {
        setError("Invalid email or password.");
        return;
      }

      if (isAdminHost && !data.data.user.is_platform_admin) {
        setError("This domain (admin.localhost) is restricted to Platform Super Admin accounts.");
        return;
      }

      setAuth(data.data);

      if (isAdminHost || (data.data.user.is_platform_admin && data.data.tenants.length === 0)) {
        router.push("/super-admin/dashboard");
      } else {
        router.push("/dashboard");
      }
    } catch {
      setError("Could not connect to API server.");
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="min-h-screen bg-[#f8faf9] grid grid-cols-1 lg:grid-cols-12">
      {/* Left Column: Synthetix ERP Brand Showcase */}
      <aside className="hidden lg:flex lg:col-span-5 bg-gradient-to-br from-[#003b2a] via-[#006a4e] to-[#008ba8] text-white p-10 xl:p-12 flex-col justify-between relative overflow-hidden">
        <div
          aria-hidden="true"
          className="absolute -right-24 -bottom-24 w-80 h-80 rounded-full bg-white/5 pointer-events-none"
        />

        {/* Top Navigation + Brand Logo */}
        <div className="space-y-10 relative z-10">
          {isAdminHost ? (
            <a
              href="http://localhost:3000/login"
              className="inline-flex items-center gap-1.5 text-xs font-semibold text-emerald-100 hover:text-white transition-colors"
            >
              <ArrowLeft className="w-3.5 h-3.5" />
              <span>Go to Tenant Company Portal</span>
            </a>
          ) : (
            <Link
              href="/register"
              className="inline-flex items-center gap-1.5 text-xs font-semibold text-emerald-100 hover:text-white transition-colors"
            >
              <ArrowLeft className="w-3.5 h-3.5" />
              <span>Create Free Workspace</span>
            </Link>
          )}

          <div className="flex items-center gap-3.5">
            <div className="w-11 h-11 rounded-[4px] bg-white/15 border border-white/25 flex items-center justify-center shrink-0">
              {isAdminHost ? (
                <Shield className="w-6 h-6 text-white" />
              ) : (
                <Building2 className="w-6 h-6 text-white" />
              )}
            </div>
            <div className="leading-tight">
              <div className="font-extrabold text-2xl tracking-tight text-white leading-none">
                SYNTHETIX
              </div>
              <div className="font-bold text-base tracking-tight text-emerald-100 leading-tight">
                {isAdminHost ? "CONTROL PLANE" : "ERP SUITE"}
              </div>
              <div className="text-[10px] font-semibold text-cyan-200 tracking-wide leading-none mt-0.5">
                {isAdminHost ? "admin.localhost • Platform Admin" : "Multi-Tenant Cloud SaaS"}
              </div>
            </div>
          </div>

          <div className="space-y-4 max-w-md pt-2">
            <div className="inline-flex items-center gap-1.5 px-3 py-1 rounded-[3px] bg-white/15 text-emerald-100 text-[11px] font-semibold">
              <ShieldCheck className="w-3.5 h-3.5 text-cyan-200" />
              <span>{isAdminHost ? "Platform Super Admin Host" : "Unified ERP Portal Suite"}</span>
            </div>

            <h1 className="text-3xl font-extrabold tracking-tight leading-snug">
              {isAdminHost
                ? "SaaS Platform Administration & Tenant Governance"
                : "Role-Based Enterprise & Cloud ERP Workspace"}
            </h1>

            <p className="text-sm text-emerald-50/85 leading-relaxed">
              {isAdminHost
                ? "Dedicated admin.localhost portal to manage tenant organizations, subscription plans, module flags, bank transfer approvals, and system health."
                : "Sign in to your purchased company ERP workspace with General Ledger Accounting, HRM & Payroll, Warehouse Inventory, Multi-Branch, and Team RBAC."}
            </p>
          </div>
        </div>

        {/* Bottom Highlights */}
        <div className="space-y-4 relative z-10 pt-8 border-t border-white/15">
          <div className="grid grid-cols-2 gap-4 text-xs">
            <div className="bg-white/10 rounded-[3px] p-3.5 space-y-1">
              <div className="flex items-center gap-1.5 font-bold text-cyan-200">
                <Activity className="w-3.5 h-3.5" />
                <span>Real-Time ERP</span>
              </div>
              <p className="text-[11px] text-emerald-100/85">
                Accounting, HRM &amp; Inventory synchronized
              </p>
            </div>

            <div className="bg-white/10 rounded-[3px] p-3.5 space-y-1">
              <div className="flex items-center gap-1.5 font-bold text-cyan-200">
                <ShieldCheck className="w-3.5 h-3.5" />
                <span>PostgreSQL RLS</span>
              </div>
              <p className="text-[11px] text-emerald-100/85">
                Strict tenant isolation &amp; RBAC roles
              </p>
            </div>
          </div>

          <p className="text-[11px] text-emerald-100/70">
            &copy; {new Date().getFullYear()} Synthetix ERP. All rights reserved.
          </p>
        </div>
      </aside>

      {/* Right Column: Clean Login Form + Single Host-Specific Quick Demo Login */}
      <main className="lg:col-span-7 flex flex-col justify-center px-6 py-8 sm:px-12 bg-white lg:bg-[#f8faf9]">
        <div className="w-full max-w-[540px] mx-auto bg-white lg:rounded-[3px] lg:border lg:border-slate-200/90 lg:shadow-sm p-4 sm:p-8 lg:p-9 space-y-6">
          {/* Mobile Header */}
          <div className="flex items-center justify-between lg:hidden pb-2 border-b border-slate-100">
            <Link
              href="/register"
              className="inline-flex items-center gap-1.5 text-xs font-semibold text-[#006a4e]"
            >
              <ArrowLeft className="w-3.5 h-3.5" />
              <span>Create Workspace</span>
            </Link>
            <span className="text-xs font-extrabold text-[#006a4e]">
              {isAdminHost ? "ADMIN.LOCALHOST" : "SYNTHETIX ERP"}
            </span>
          </div>

          {/* Login Heading */}
          <div>
            <div className="flex items-center justify-between gap-2">
              <h2 className="text-2xl font-extrabold text-slate-900 tracking-tight">
                {isAdminHost ? "Platform Admin Sign In" : "Portal Sign In"}
              </h2>
              <span className="inline-flex items-center rounded-[3px] bg-emerald-50 border border-emerald-200 px-2.5 py-0.5 text-[11px] font-semibold text-[#006a4e]">
                {isAdminHost ? "admin.localhost" : "Company Portal"}
              </span>
            </div>
            <p className="text-xs sm:text-sm text-slate-500 mt-1">
              {isAdminHost
                ? "Sign in with your SaaS Platform Super Admin account."
                : "Sign in to your organization workspace or use the tenant account below."}
            </p>
          </div>

          {/* Standard Sign-In Form */}
          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label
                htmlFor="login-email"
                className="block text-xs font-semibold text-slate-700 mb-1.5"
              >
                Work Email *
              </label>
              <div className="relative">
                <Mail className="w-4 h-4 text-slate-400 absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" />
                <input
                  id="login-email"
                  type="email"
                  required
                  placeholder={demoRole.email}
                  value={email}
                  onChange={(e) => {
                    setEmail(e.target.value);
                    setFilledDemo(false);
                    setError("");
                  }}
                  className="w-full h-11 bg-white border border-slate-200 rounded-[3px] pl-10 pr-3.5 text-sm text-slate-800 placeholder:text-slate-400 focus:outline-none focus:border-[#0094b6]"
                />
              </div>
            </div>

            <div>
              <label
                htmlFor="login-password"
                className="block text-xs font-semibold text-slate-700 mb-1.5"
              >
                Password *
              </label>
              <div className="relative">
                <Lock className="w-4 h-4 text-slate-400 absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" />
                <input
                  id="login-password"
                  type={showPassword ? "text" : "password"}
                  required
                  placeholder="Enter password"
                  value={password}
                  onChange={(e) => {
                    setPassword(e.target.value);
                    setError("");
                  }}
                  className="w-full h-11 bg-white border border-slate-200 rounded-[3px] pl-10 pr-10 text-sm text-slate-800 placeholder:text-slate-400 focus:outline-none focus:border-[#0094b6]"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((prev) => !prev)}
                  aria-label={showPassword ? "Hide password" : "Show password"}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1.5 text-slate-400 hover:text-slate-700 cursor-pointer"
                >
                  {showPassword ? (
                    <EyeOff className="w-4 h-4" />
                  ) : (
                    <Eye className="w-4 h-4" />
                  )}
                </button>
              </div>
            </div>

            <div className="flex items-center justify-between text-xs">
              <label className="inline-flex items-center gap-2 text-slate-600 cursor-pointer select-none">
                <input
                  type="checkbox"
                  checked={rememberMe}
                  onChange={(e) => setRememberMe(e.target.checked)}
                  className="w-3.5 h-3.5 rounded-sm border-slate-300 text-[#006a4e] focus:ring-[#0094b6]"
                />
                <span>Remember me</span>
              </label>

              <button
                type="button"
                onClick={() => setShowResetHelp((prev) => !prev)}
                className="font-semibold text-[#0094b6] hover:underline cursor-pointer"
              >
                Forgot password?
              </button>
            </div>

            {showResetHelp && (
              <p className="text-[11px] text-slate-600 bg-slate-50 border border-slate-200 rounded-[3px] px-3 py-2">
                Demo credential:{" "}
                <span className="font-mono font-semibold text-slate-800">
                  {demoRole.email}
                </span>{" "}
                /{" "}
                <span className="font-mono font-semibold text-slate-800">
                  {demoRole.password}
                </span>
              </p>
            )}

            {error && (
              <p className="text-xs font-semibold text-red-600 bg-red-50 border border-red-200 rounded-[3px] px-3 py-2">
                {error}
              </p>
            )}

            <button
              type="submit"
              disabled={loading}
              className="w-full h-11 px-5 rounded-[3px] bg-[#006a4e] hover:bg-[#00553e] disabled:opacity-70 text-white text-sm font-bold transition-colors flex items-center justify-center gap-2 cursor-pointer"
            >
              <span>{loading ? "Signing in..." : "Sign In"}</span>
              <ArrowRight className="w-4 h-4" />
            </button>
          </form>

          {/* Single Quick Demo Login for current host */}
          <div className="pt-5 border-t border-slate-200 space-y-3">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold text-slate-600">
                Quick Demo Login
              </span>
              <span className="text-xs font-medium text-[#006a4e]">
                {filledDemo ? `Filled: ${demoRole.label}` : demoRole.subtitle}
              </span>
            </div>

            <button
              type="button"
              onClick={handlePrefillDemo}
              className={`w-full h-10 px-4 rounded-[3px] text-white text-xs sm:text-[13px] font-bold transition-all flex items-center justify-center cursor-pointer ${
                demoRole.bgClass
              } ${filledDemo ? "ring-2 ring-offset-1 ring-slate-900/40" : ""}`}
            >
              {demoRole.label}
            </button>

            <div className="pt-2 flex items-center justify-between text-xs text-slate-500">
              <Link
                href="/register"
                className="font-semibold text-[#006a4e] hover:underline"
              >
                Create Free Workspace &rarr;
              </Link>
              {isAdminHost ? (
                <a
                  href="http://localhost:3000/login"
                  className="font-medium text-slate-500 hover:text-slate-800"
                >
                  Company Login (localhost) &rarr;
                </a>
              ) : (
                <a
                  href="http://admin.localhost:3000/login"
                  className="font-medium text-slate-500 hover:text-slate-800"
                >
                  Super Admin (admin.localhost) &rarr;
                </a>
              )}
            </div>
          </div>
        </div>
      </main>
    </div>
  );
}
