"use client";

import * as React from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { apiClient } from "@/shared/api/client";
import { FormField, Input, SelectInput } from "@/shared/components/form-inputs";
import { useTenantSession } from "@/shared/providers/app-provider";

function UsageMeter({ label, used, max }: { label: string; used: number; max: number }) {
  const pct = Math.min(100, Math.round((used / Math.max(max, 1)) * 100));
  return (
    <div className="space-y-1">
      <div className="flex justify-between text-xs">
        <span className="font-medium text-slate-700">{label}</span>
        <span className="text-slate-500">
          {used} / {max} ({pct}%)
        </span>
      </div>
      <div className="h-2 w-full overflow-hidden rounded-full bg-slate-100">
        <div
          className={`h-full rounded-full ${pct >= 90 ? "bg-rose-600" : pct >= 70 ? "bg-amber-500" : "bg-slate-900"}`}
          style={{ width: `${pct}%` }}
        />
      </div>
    </div>
  );
}

export default function CompanySettingsPage() {
  const { activeTenant, logout } = useTenantSession();
  const qc = useQueryClient();

  const { data: profile, isLoading } = useQuery({
    queryKey: ["identity", "tenant", activeTenant?.id],
    enabled: Boolean(activeTenant?.id),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/identity/tenant");
      if (error || !data) throw new Error("Failed to load tenant profile");
      return data.data;
    },
  });

  const [name, setName] = React.useState("");
  const [subdomain, setSubdomain] = React.useState("");
  const [customDomain, setCustomDomain] = React.useState("");
  const [logoUrl, setLogoUrl] = React.useState("");
  const [brandColor, setBrandColor] = React.useState("#0f172a");
  const [contactEmail, setContactEmail] = React.useState("");
  const [contactPhone, setContactPhone] = React.useState("");
  const [address, setAddress] = React.useState("");
  const [taxId, setTaxId] = React.useState("");
  const [currency, setCurrency] = React.useState("USD");
  const [timezone, setTimezone] = React.useState("UTC");
  const [savedMsg, setSavedMsg] = React.useState("");
  const [errorMsg, setErrorMsg] = React.useState("");
  const [offboardReason, setOffboardReason] = React.useState("");

  React.useEffect(() => {
    if (!profile) return;
    setName(profile.name);
    setSubdomain(profile.subdomain);
    setCustomDomain(profile.custom_domain);
    setLogoUrl(profile.logo_url);
    setBrandColor(profile.brand_color || "#0f172a");
    setContactEmail(profile.contact_email);
    setContactPhone(profile.contact_phone);
    setAddress(profile.address);
    setTaxId(profile.tax_id);
    setCurrency(profile.currency);
    setTimezone(profile.timezone || "UTC");
  }, [profile]);

  const updateProfile = useMutation({
    mutationFn: async () => {
      const { error } = await apiClient.PUT("/identity/tenant", {
        body: {
          name,
          subdomain,
          custom_domain: customDomain,
          logo_url: logoUrl,
          brand_color: brandColor,
          contact_email: contactEmail,
          contact_phone: contactPhone,
          address,
          tax_id: taxId,
          currency,
          timezone,
        },
      });
      if (error) throw new Error("Failed to update tenant profile (domain may already be taken)");
    },
    onSuccess: () => {
      setSavedMsg("Company profile, domain, and branding saved.");
      setErrorMsg("");
      qc.invalidateQueries({ queryKey: ["identity", "tenant"] });
    },
    onError: (err: Error) => {
      setErrorMsg(err.message);
      setSavedMsg("");
    },
  });

  const offboardTenant = useMutation({
    mutationFn: async () => {
      const { error } = await apiClient.POST("/identity/tenant/offboard", {
        body: { reason: offboardReason },
      });
      if (error) throw new Error("Could not archive workspace");
    },
    onSuccess: () => {
      logout();
      window.location.href = "/login";
    },
  });

  function handleLogoUpload(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === "string") setLogoUrl(reader.result);
    };
    reader.readAsDataURL(file);
  }

  if (isLoading || !profile) {
    return <p className="text-sm text-slate-500">Loading company profile...</p>;
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Company Profile, Domain & Branding</h1>
          <p className="text-sm text-slate-500">
            Configure custom domain, brand logo, contact details, and monitor plan resource limits.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Badge variant="info">Plan: {profile.plan}</Badge>
          <Badge variant={profile.status === "active" ? "success" : "warning"}>
            Status: {profile.status}
          </Badge>
        </div>
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>Profile, Domain & Brand Setup</CardTitle>
          </CardHeader>
          <CardContent>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                updateProfile.mutate();
              }}
              className="space-y-4"
            >
              {savedMsg && <div className="rounded-md bg-emerald-50 px-3 py-2 text-sm text-emerald-700">{savedMsg}</div>}
              {errorMsg && <div className="rounded-md bg-rose-50 px-3 py-2 text-sm text-rose-700">{errorMsg}</div>}

              <div className="grid gap-3 sm:grid-cols-2">
                <FormField label="Company Name">
                  <Input value={name} onChange={(e) => setName(e.target.value)} required />
                </FormField>
                <FormField label="Tax ID / Trade License">
                  <Input value={taxId} onChange={(e) => setTaxId(e.target.value)} placeholder="BIN-001928374" />
                </FormField>
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <FormField label="Tenant Subdomain">
                  <Input value={subdomain} onChange={(e) => setSubdomain(e.target.value)} placeholder="acme" />
                </FormField>
                <FormField label="Custom Domain">
                  <Input
                    value={customDomain}
                    onChange={(e) => setCustomDomain(e.target.value)}
                    placeholder="erp.yourcompany.com"
                  />
                </FormField>
              </div>

              <div className="grid gap-3 sm:grid-cols-3">
                <FormField label="Logo URL (or upload below)" className="sm:col-span-2">
                  <Input value={logoUrl} onChange={(e) => setLogoUrl(e.target.value)} placeholder="https://..." />
                </FormField>
                <FormField label="Brand Color">
                  <div className="flex items-center gap-2">
                    <input
                      type="color"
                      value={brandColor}
                      onChange={(e) => setBrandColor(e.target.value)}
                      className="h-9 w-12 cursor-pointer rounded border border-slate-200"
                    />
                    <Input value={brandColor} onChange={(e) => setBrandColor(e.target.value)} />
                  </div>
                </FormField>
              </div>

              <div className="flex items-center gap-4 rounded-lg border border-dashed border-slate-300 p-3">
                {logoUrl ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img src={logoUrl} alt="Brand Logo Preview" className="h-12 w-12 rounded-lg border object-cover" />
                ) : (
                  <div
                    className="flex h-12 w-12 items-center justify-center rounded-lg text-sm font-bold text-white"
                    style={{ backgroundColor: brandColor }}
                  >
                    {name.slice(0, 2).toUpperCase()}
                  </div>
                )}
                <div className="text-xs text-slate-600">
                  <p className="font-medium text-slate-800">Upload Brand Logo</p>
                  <input type="file" accept="image/*" onChange={handleLogoUpload} className="mt-1 block text-xs" />
                </div>
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <FormField label="Contact Email">
                  <Input type="email" value={contactEmail} onChange={(e) => setContactEmail(e.target.value)} />
                </FormField>
                <FormField label="Contact Phone">
                  <Input value={contactPhone} onChange={(e) => setContactPhone(e.target.value)} />
                </FormField>
              </div>

              <div className="grid gap-3 sm:grid-cols-3">
                <FormField label="Headquarters Address" className="sm:col-span-2">
                  <Input value={address} onChange={(e) => setAddress(e.target.value)} placeholder="Dhaka / New York" />
                </FormField>
                <FormField label="Currency">
                  <SelectInput value={currency} onChange={(e) => setCurrency(e.target.value)}>
                    <option value="USD">USD</option>
                    <option value="BDT">BDT</option>
                    <option value="EUR">EUR</option>
                    <option value="GBP">GBP</option>
                  </SelectInput>
                </FormField>
              </div>

              <Button type="submit" disabled={updateProfile.isPending}>
                {updateProfile.isPending ? "Saving..." : "Save Company Profile"}
              </Button>
            </form>
          </CardContent>
        </Card>

        <div className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle>Resource Usage & Quotas</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              <UsageMeter label="Active Users" used={profile.usage.users_count} max={profile.max_users} />
              <UsageMeter label="Branches" used={profile.usage.branches_count} max={profile.max_branches} />
              <UsageMeter label="Employees" used={profile.usage.employees_count} max={profile.max_employees} />
              <UsageMeter label="Product SKUs" used={profile.usage.products_count} max={profile.max_products} />
              <div className="border-t border-slate-100 pt-3 text-xs text-slate-600">
                <p className="font-medium text-slate-800">Enabled ERP Modules</p>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {profile.enabled_modules.map((m) => (
                    <Badge key={m} variant="success">
                      {m}
                    </Badge>
                  ))}
                </div>
              </div>
            </CardContent>
          </Card>

          <Card className="border-rose-200">
            <CardHeader>
              <CardTitle className="text-rose-700">Archival & Offboarding</CardTitle>
            </CardHeader>
            <CardContent className="space-y-3">
              <p className="text-xs text-slate-600">
                Archiving offboards this tenant workspace, disables API access immediately, and preserves ledger/audit data until reactivated by a Platform Admin.
              </p>
              <FormField label="Offboarding Reason">
                <Input
                  value={offboardReason}
                  onChange={(e) => setOffboardReason(e.target.value)}
                  placeholder="Closing branch / migrating account"
                />
              </FormField>
              <Button
                variant="destructive"
                size="sm"
                className="w-full"
                disabled={offboardReason.trim().length < 3 || offboardTenant.isPending}
                onClick={() => offboardTenant.mutate()}
              >
                {offboardTenant.isPending ? "Archiving..." : "Archive & Offboard Tenant"}
              </Button>
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
}

