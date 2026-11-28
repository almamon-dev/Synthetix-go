"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Button, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { apiClient } from "@/shared/api/client";
import { FormField, Input } from "@/shared/components/form-inputs";
import { useTenantSession } from "@/shared/providers/app-provider";

export default function LoginPage() {
  const router = useRouter();
  const { setAuth } = useTenantSession();
  const [email, setEmail] = React.useState("");
  const [password, setPassword] = React.useState("");
  const [error, setError] = React.useState("");
  const [loading, setLoading] = React.useState(false);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      const { data, error: apiErr } = await apiClient.POST("/auth/login", {
        body: { email, password },
      });
      if (apiErr || !data) {
        setError("Invalid email or password.");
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
    <div className="flex min-h-screen items-center justify-center p-4">
      <Card className="w-full max-w-md">
        <CardHeader>
          <CardTitle className="text-xl">Sign in to Synthetix ERP</CardTitle>
          <p className="text-sm text-slate-500">Access your multi-tenant company workspaces.</p>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit} className="space-y-4">
            {error && (
              <div className="rounded-md bg-rose-50 px-3 py-2 text-sm text-rose-700">{error}</div>
            )}
            <FormField label="Work Email">
              <Input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="owner@acme.com"
                required
              />
            </FormField>
            <FormField label="Password">
              <Input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
            </FormField>
            <Button type="submit" className="w-full" disabled={loading}>
              {loading ? "Signing in..." : "Sign in"}
            </Button>
          </form>
          <p className="mt-4 text-center text-sm text-slate-500">
            New organization?{" "}
            <Link href="/register" className="font-medium text-slate-900 underline">
              Create workspace
            </Link>
          </p>
        </CardContent>
      </Card>
    </div>
  );
}

