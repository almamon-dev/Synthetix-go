"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Button, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { apiClient } from "@/shared/api/client";
import { FormField, Input } from "@/shared/components/form-inputs";
import { useTenantSession } from "@/shared/providers/app-provider";

export default function RegisterPage() {
  const router = useRouter();
  const { setAuth } = useTenantSession();
  const [fullName, setFullName] = React.useState("");
  const [companyName, setCompanyName] = React.useState("");
  const [email, setEmail] = React.useState("");
  const [password, setPassword] = React.useState("");
  const [error, setError] = React.useState("");
  const [loading, setLoading] = React.useState(false);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      const { data, error: apiErr } = await apiClient.POST("/auth/register-tenant", {
        body: {
          full_name: fullName,
          company_name: companyName,
          email,
          password,
        },
      });
      if (apiErr || !data) {
        setError("Registration failed. Email or company may already be registered.");
        return;
      }
      setAuth(data.data);
      router.push("/dashboard");
    } catch {
      setError("Could not connect to API server.");
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-50 p-4">
      <Card className="w-full max-w-md border-slate-200">
        <CardHeader>
          <CardTitle className="text-xl">Start your 14-day free trial</CardTitle>
          <p className="text-sm text-slate-500">
            Zero-touch setup: instant tenant workspace, Pro ERP modules, and default Chart of Accounts.
          </p>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit} className="space-y-4">
            {error && (
              <div className="rounded-md bg-rose-50 px-3 py-2 text-sm text-rose-700">{error}</div>
            )}
            <FormField label="Full Name">
              <Input
                value={fullName}
                onChange={(e) => setFullName(e.target.value)}
                placeholder="Al Mamon"
                required
              />
            </FormField>
            <FormField label="Company Name">
              <Input
                value={companyName}
                onChange={(e) => setCompanyName(e.target.value)}
                placeholder="Acme Holdings Ltd"
                required
              />
            </FormField>
            <FormField label="Work Email">
              <Input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="owner@acme.com"
                required
              />
            </FormField>
            <FormField label="Password (min 8 chars)">
              <Input
                type="password"
                minLength={8}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
            </FormField>
            <Button type="submit" className="w-full" disabled={loading}>
              {loading ? "Creating workspace..." : "Create Free Workspace"}
            </Button>
          </form>
          <p className="mt-4 text-center text-sm text-slate-500">
            Already have an account?{" "}
            <Link href="/login" className="font-medium text-slate-900 underline">
              Sign in
            </Link>
          </p>
        </CardContent>
      </Card>
    </div>
  );
}
