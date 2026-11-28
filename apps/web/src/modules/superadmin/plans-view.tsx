"use client";

import * as React from "react";
import { Plus, X } from "lucide-react";
import type { Schemas } from "@erp/api-contract";
import { Badge, Button, Input } from "@erp/ui";
import { formatCents } from "@/shared/api/client";
import { useAdminPlans, useSavePlan } from "./hooks";

const ALL_MODULES = ["accounting", "hrm", "inventory"] as const;

export function PlansView() {
  const { data: plans = [], isLoading } = useAdminPlans();
  const savePlan = useSavePlan();

  const [modalOpen, setModalOpen] = React.useState(false);
  const [editingId, setEditingId] = React.useState<string | undefined>(undefined);
  const [code, setCode] = React.useState("");
  const [name, setName] = React.useState("");
  const [description, setDescription] = React.useState("");
  const [monthlyDollars, setMonthlyDollars] = React.useState("49");
  const [annualDollars, setAnnualDollars] = React.useState("490");
  const [maxUsers, setMaxUsers] = React.useState("50");
  const [maxBranches, setMaxBranches] = React.useState("10");
  const [maxEmployees, setMaxEmployees] = React.useState("250");
  const [maxProducts, setMaxProducts] = React.useState("5000");
  const [modules, setModules] = React.useState<string[]>(["accounting", "hrm", "inventory"]);

  function openCreate() {
    setEditingId(undefined);
    setCode("");
    setName("");
    setDescription("");
    setMonthlyDollars("99");
    setAnnualDollars("990");
    setMaxUsers("100");
    setMaxBranches("20");
    setMaxEmployees("500");
    setMaxProducts("10000");
    setModules(["accounting", "hrm", "inventory"]);
    setModalOpen(true);
  }

  function openEdit(p: Schemas["Plan"]) {
    setEditingId(p.id);
    setCode(p.code);
    setName(p.name);
    setDescription(p.description);
    setMonthlyDollars(String(p.monthly_price_cents / 100));
    setAnnualDollars(String(p.annual_price_cents / 100));
    setMaxUsers(String(p.max_users));
    setMaxBranches(String(p.max_branches));
    setMaxEmployees(String(p.max_employees));
    setMaxProducts(String(p.max_products));
    setModules(p.included_modules);
    setModalOpen(true);
  }

  function toggleModule(mod: string) {
    setModules((prev) => (prev.includes(mod) ? prev.filter((m) => m !== mod) : [...prev, mod]));
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    await savePlan.mutateAsync({
      id: editingId,
      code,
      name,
      description,
      monthly_price_cents: Math.round(parseFloat(monthlyDollars || "0") * 100),
      annual_price_cents: Math.round(parseFloat(annualDollars || "0") * 100),
      max_users: parseInt(maxUsers || "10", 10),
      max_branches: parseInt(maxBranches || "3", 10),
      max_employees: parseInt(maxEmployees || "50", 10),
      max_products: parseInt(maxProducts || "500", 10),
      included_modules: modules,
      is_active: true,
    });
    setModalOpen(false);
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-neutral-900">Plans & Modules</h1>
          <p className="text-xs text-neutral-500">
            Configure subscription tiers, included ERP modules, and tenant resource limits.
          </p>
        </div>
        <Button size="sm" onClick={openCreate}>
          <Plus className="h-3.5 w-3.5" />
          New Plan
        </Button>
      </div>

      {isLoading ? (
        <p className="text-xs text-neutral-500">Loading subscription plans...</p>
      ) : (
        <div className="grid gap-4 md:grid-cols-3">
          {plans.map((p) => (
            <div key={p.id} className="flex flex-col justify-between rounded-lg border border-neutral-200 bg-white p-4">
              <div>
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-semibold text-neutral-900">{p.name}</h2>
                  <Badge variant={p.is_active ? "success" : "default"}>
                    {p.subscriber_count} orgs
                  </Badge>
                </div>
                <p className="mt-1 text-xs text-neutral-500">{p.description}</p>
                <p className="mt-3 text-2xl font-semibold tracking-tight text-neutral-900 tabular-nums">
                  {formatCents(p.monthly_price_cents)}
                  <span className="text-xs font-normal text-neutral-400"> / mo</span>
                </p>

                <div className="mt-4 grid grid-cols-2 gap-2 border-t border-neutral-100 pt-3 text-xs text-neutral-600 tabular-nums">
                  <span>Users: {p.max_users}</span>
                  <span>Branches: {p.max_branches}</span>
                  <span>Employees: {p.max_employees}</span>
                  <span>SKUs: {p.max_products}</span>
                </div>

                <div className="mt-3 flex flex-wrap gap-1">
                  {p.included_modules.map((m) => (
                    <Badge key={m} variant="info">
                      {m}
                    </Badge>
                  ))}
                </div>
              </div>

              <Button variant="outline" size="sm" className="mt-4 w-full" onClick={() => openEdit(p)}>
                Edit Plan & Modules
              </Button>
            </div>
          ))}
        </div>
      )}

      {modalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-neutral-950/30 p-4">
          <div className="w-full max-w-md rounded-lg border border-neutral-200 bg-white p-5 shadow-xl">
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-sm font-semibold text-neutral-900">
                {editingId ? "Edit Subscription Plan" : "Create Subscription Plan"}
              </h3>
              <button type="button" onClick={() => setModalOpen(false)} className="text-neutral-400 hover:text-neutral-700">
                <X className="h-4 w-4" />
              </button>
            </div>
            <form onSubmit={handleSave} className="space-y-3 text-xs">
              <div className="grid grid-cols-2 gap-2">
                <label className="space-y-1">
                  <span className="font-medium text-neutral-700">Plan Code</span>
                  <Input value={code} onChange={(e) => setCode(e.target.value)} disabled={Boolean(editingId)} placeholder="scale" required />
                </label>
                <label className="space-y-1">
                  <span className="font-medium text-neutral-700">Display Name</span>
                  <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Scale" required />
                </label>
              </div>
              <label className="block space-y-1">
                <span className="font-medium text-neutral-700">Description</span>
                <Input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="For growing multi-branch businesses" />
              </label>
              <div className="grid grid-cols-2 gap-2">
                <label className="space-y-1">
                  <span className="font-medium text-neutral-700">Monthly Price ($)</span>
                  <Input type="number" step="0.01" value={monthlyDollars} onChange={(e) => setMonthlyDollars(e.target.value)} required />
                </label>
                <label className="space-y-1">
                  <span className="font-medium text-neutral-700">Annual Price ($)</span>
                  <Input type="number" step="0.01" value={annualDollars} onChange={(e) => setAnnualDollars(e.target.value)} required />
                </label>
              </div>
              <div className="grid grid-cols-2 gap-2">
                <label className="space-y-1">
                  <span className="font-medium text-neutral-700">Max Users</span>
                  <Input type="number" value={maxUsers} onChange={(e) => setMaxUsers(e.target.value)} required />
                </label>
                <label className="space-y-1">
                  <span className="font-medium text-neutral-700">Max Branches</span>
                  <Input type="number" value={maxBranches} onChange={(e) => setMaxBranches(e.target.value)} required />
                </label>
                <label className="space-y-1">
                  <span className="font-medium text-neutral-700">Max Employees</span>
                  <Input type="number" value={maxEmployees} onChange={(e) => setMaxEmployees(e.target.value)} required />
                </label>
                <label className="space-y-1">
                  <span className="font-medium text-neutral-700">Max Products</span>
                  <Input type="number" value={maxProducts} onChange={(e) => setMaxProducts(e.target.value)} required />
                </label>
              </div>

              <div className="space-y-1.5 pt-1">
                <span className="block font-medium text-neutral-700">Included ERP Modules</span>
                <div className="flex gap-3">
                  {ALL_MODULES.map((m) => (
                    <label key={m} className="inline-flex items-center gap-1.5 rounded border border-neutral-200 px-2.5 py-1.5">
                      <input type="checkbox" checked={modules.includes(m)} onChange={() => toggleModule(m)} />
                      <span className="capitalize">{m}</span>
                    </label>
                  ))}
                </div>
              </div>

              <div className="flex justify-end gap-2 pt-3">
                <Button type="button" variant="outline" size="sm" onClick={() => setModalOpen(false)}>
                  Cancel
                </Button>
                <Button type="submit" size="sm" disabled={savePlan.isPending}>
                  {savePlan.isPending ? "Saving..." : "Save Plan"}
                </Button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}

