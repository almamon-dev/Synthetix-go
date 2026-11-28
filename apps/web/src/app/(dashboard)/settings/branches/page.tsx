"use client";

import * as React from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { apiClient } from "@/shared/api/client";
import { FormField, Input } from "@/shared/components/form-inputs";
import { useTenantSession } from "@/shared/providers/app-provider";

export default function BranchesSettingsPage() {
  const { activeTenant } = useTenantSession();
  const qc = useQueryClient();

  const { data: branches = [], isLoading } = useQuery({
    queryKey: ["identity", "branches", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/identity/branches");
      if (error || !data) throw new Error("Failed to load branches");
      return data.data;
    },
  });

  const [code, setCode] = React.useState("");
  const [name, setName] = React.useState("");
  const [address, setAddress] = React.useState("");
  const [phone, setPhone] = React.useState("");
  const [email, setEmail] = React.useState("");
  const [errMsg, setErrMsg] = React.useState("");

  const createBranch = useMutation({
    mutationFn: async () => {
      const { error } = await apiClient.POST("/identity/branches", {
        body: { code, name, address, phone, email },
      });
      if (error) throw new Error("Branch limit reached or code already exists");
    },
    onSuccess: () => {
      setCode("");
      setName("");
      setAddress("");
      setPhone("");
      setEmail("");
      setErrMsg("");
      qc.invalidateQueries({ queryKey: ["identity"] });
    },
    onError: (err: Error) => setErrMsg(err.message),
  });

  const toggleBranch = useMutation({
    mutationFn: async ({ id, is_active }: { id: string; is_active: boolean }) => {
      const { error } = await apiClient.PATCH("/identity/branches/{id}", {
        params: { path: { id } },
        body: { is_active },
      });
      if (error) throw new Error("Failed to update branch");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["identity", "branches"] }),
  });

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">Multi-Branch ERP Management</h1>
        <p className="text-sm text-slate-500">
          Add and control regional offices, retail outlets, and branch locations for {activeTenant?.name}.
        </p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Add Branch Location</CardTitle>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              createBranch.mutate();
            }}
            className="grid gap-3 sm:grid-cols-3"
          >
            {errMsg && (
              <div className="rounded-md bg-rose-50 px-3 py-2 text-sm text-rose-700 sm:col-span-3">
                {errMsg}
              </div>
            )}
            <FormField label="Branch Code">
              <Input value={code} onChange={(e) => setCode(e.target.value)} placeholder="BR-DHK-02" required />
            </FormField>
            <FormField label="Branch Name">
              <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Banani Flagship Branch" required />
            </FormField>
            <FormField label="Phone">
              <Input value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+880 17..." />
            </FormField>
            <FormField label="Branch Email">
              <Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="banani@acme.com" />
            </FormField>
            <FormField label="Address" className="sm:col-span-2">
              <Input value={address} onChange={(e) => setAddress(e.target.value)} placeholder="Road 11, Banani, Dhaka" />
            </FormField>
            <div className="sm:col-span-3">
              <Button type="submit" disabled={createBranch.isPending}>
                {createBranch.isPending ? "Creating..." : "Create Branch"}
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Active Branches ({branches.length})</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          {isLoading ? (
            <p className="text-sm text-slate-500">Loading branches...</p>
          ) : (
            branches.map((b) => (
              <div key={b.id} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-200 p-4 text-sm">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-semibold text-slate-900">
                      {b.code} — {b.name}
                    </span>
                    {b.is_headquarters && <Badge variant="info">Headquarters</Badge>}
                    <Badge variant={b.is_active ? "success" : "warning"}>
                      {b.is_active ? "Active" : "Disabled"}
                    </Badge>
                  </div>
                  <p className="mt-1 text-xs text-slate-500">
                    {b.address || "No address"} {b.phone ? `• ${b.phone}` : ""} {b.email ? `• ${b.email}` : ""}
                  </p>
                </div>
                {!b.is_headquarters && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => toggleBranch.mutate({ id: b.id, is_active: !b.is_active })}
                  >
                    {b.is_active ? "Disable" : "Activate"}
                  </Button>
                )}
              </div>
            ))
          )}
        </CardContent>
      </Card>
    </div>
  );
}

