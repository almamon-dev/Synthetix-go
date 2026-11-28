"use client";

import * as React from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { apiClient } from "@/shared/api/client";
import { FormField, Input, SelectInput } from "@/shared/components/form-inputs";
import { useTenantSession } from "@/shared/providers/app-provider";

export default function TeamSettingsPage() {
  const { activeTenant } = useTenantSession();
  const qc = useQueryClient();

  const { data: members = [] } = useQuery({
    queryKey: ["identity", "members", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/identity/members");
      if (error || !data) throw new Error("Failed to load members");
      return data.data;
    },
  });

  const { data: roles = [] } = useQuery({
    queryKey: ["identity", "roles", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/identity/roles");
      if (error || !data) throw new Error("Failed to load roles");
      return data.data;
    },
  });

  const inviteMember = useMutation({
    mutationFn: async (body: { email: string; full_name?: string; role_id: string }) => {
      const { error } = await apiClient.POST("/identity/members", { body });
      if (error) throw new Error("Failed to invite member");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["identity", "members"] }),
  });

  const [email, setEmail] = React.useState("");
  const [fullName, setFullName] = React.useState("");
  const [roleId, setRoleId] = React.useState("");

  React.useEffect(() => {
    if (roles[0] && !roleId) setRoleId(roles[0].id);
  }, [roles, roleId]);

  async function handleInvite(e: React.FormEvent) {
    e.preventDefault();
    if (!email || !roleId) return;
    await inviteMember.mutateAsync({ email, full_name: fullName, role_id: roleId });
    setEmail("");
    setFullName("");
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">Team & RBAC Access</h1>
        <p className="text-sm text-slate-500">
          Invite users into {activeTenant?.name} and assign tenant-scoped roles.
        </p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Invite Member</CardTitle>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleInvite} className="grid gap-3 sm:grid-cols-4">
            <FormField label="Email">
              <Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="colleague@acme.com" required />
            </FormField>
            <FormField label="Full Name">
              <Input value={fullName} onChange={(e) => setFullName(e.target.value)} placeholder="Tariq Hasan" />
            </FormField>
            <FormField label="Role">
              <SelectInput value={roleId} onChange={(e) => setRoleId(e.target.value)}>
                {roles.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.name}
                  </option>
                ))}
              </SelectInput>
            </FormField>
            <div className="flex items-end">
              <Button type="submit" className="w-full" disabled={inviteMember.isPending}>
                {inviteMember.isPending ? "Adding..." : "Add to Workspace"}
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Workspace Members ({members.length})</CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          {members.map((m) => (
            <div key={m.id} className="flex items-center justify-between rounded-lg border border-slate-200 p-3 text-sm">
              <div>
                <p className="font-medium text-slate-900">{m.full_name}</p>
                <p className="text-xs text-slate-500">{m.email}</p>
              </div>
              <div className="flex items-center gap-2">
                <Badge variant="info">{m.role_name}</Badge>
                <Badge variant="success">{m.status}</Badge>
              </div>
            </div>
          ))}
        </CardContent>
      </Card>
    </div>
  );
}

