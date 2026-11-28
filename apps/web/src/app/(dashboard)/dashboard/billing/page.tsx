"use client";

import * as React from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Check, CreditCard, Landmark } from "lucide-react";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { apiClient, formatCents } from "@/shared/api/client";
import { FormField, Input } from "@/shared/components/form-inputs";
import { useBillingStatus } from "@/shared/components/SubscriptionBanner";

export default function BillingPage() {
  const qc = useQueryClient();
  const { data, isLoading } = useBillingStatus();
  const [selectedPlanId, setSelectedPlanId] = React.useState("");
  const [billingCycle, setBillingCycle] = React.useState<"monthly" | "yearly">("monthly");
  const [payTab, setPayTab] = React.useState<"gateway" | "bank_transfer">("gateway");
  const [receiptUrl, setReceiptUrl] = React.useState("");
  const [statusMsg, setStatusMsg] = React.useState("");
  const [errorMsg, setErrorMsg] = React.useState("");

  React.useEffect(() => {
    if (!selectedPlanId && data?.plans.length) {
      const current = data.plans.find((p) => p.id === data.subscription.plan_id);
      const paidFallback = data.plans.find((p) => p.monthly_price_cents > 0) ?? data.plans[0];
      setSelectedPlanId((current && current.monthly_price_cents > 0 ? current.id : paidFallback.id) ?? "");
    }
  }, [data, selectedPlanId]);

  const checkoutGateway = useMutation({
    mutationFn: async () => {
      const { data: res, error } = await apiClient.POST("/billing/checkout", {
        body: {
          plan_id: selectedPlanId,
          billing_cycle: billingCycle,
          payment_method: "gateway",
        },
      });
      if (error || !res) throw new Error("Could not initiate online checkout");
      const invoiceId = res.data.invoice.id;

      // Simulate instant gateway payment confirmation webhook
      const { error: whErr } = await apiClient.POST("/billing/webhook", {
        body: { invoice_id: invoiceId, event: "payment.succeeded" },
      });
      if (whErr) throw new Error("Payment webhook failed");
      return invoiceId;
    },
    onSuccess: () => {
      setStatusMsg("Payment confirmed! Your subscription is active and all ERP modules are unlocked.");
      setErrorMsg("");
      qc.invalidateQueries({ queryKey: ["billing"] });
      qc.invalidateQueries({ queryKey: ["identity"] });
      window.location.href = "/dashboard";
    },
    onError: (err: Error) => {
      setErrorMsg(err.message);
      setStatusMsg("");
    },
  });

  const submitBankTransfer = useMutation({
    mutationFn: async () => {
      const { error } = await apiClient.POST("/billing/checkout", {
        body: {
          plan_id: selectedPlanId,
          billing_cycle: billingCycle,
          payment_method: "bank_transfer",
          receipt_url: receiptUrl,
        },
      });
      if (error) throw new Error("Could not submit bank transfer slip");
    },
    onSuccess: () => {
      setReceiptUrl("");
      setStatusMsg("Bank transfer slip submitted! Awaiting Super Admin verification.");
      setErrorMsg("");
      qc.invalidateQueries({ queryKey: ["billing"] });
    },
    onError: (err: Error) => {
      setErrorMsg(err.message);
      setStatusMsg("");
    },
  });

  function handleSlipUpload(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === "string") setReceiptUrl(reader.result);
    };
    reader.readAsDataURL(file);
  }

  if (isLoading || !data) {
    return <p className="text-sm text-slate-500">Loading subscription & billing details...</p>;
  }

  const { subscription, plans, invoices } = data;
  const selectedPlan = plans.find((p) => p.id === selectedPlanId) ?? plans[0];
  const amountCents =
    billingCycle === "yearly" ? selectedPlan?.annual_price_cents ?? 0 : selectedPlan?.monthly_price_cents ?? 0;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Subscription & Billing</h1>
          <p className="text-sm text-slate-500">
            Manage your plan, renew online or via bank transfer slip, and review invoices.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Badge variant="info">Plan: {subscription.plan_name}</Badge>
          <Badge variant={subscription.is_expired || subscription.in_grace_period ? "danger" : "success"}>
            {subscription.status}
          </Badge>
        </div>
      </div>

      {/* Current Subscription Summary */}
      <div className="grid gap-4 sm:grid-cols-3">
        <Card>
          <CardHeader><CardTitle className="text-xs uppercase text-slate-500">Current Plan</CardTitle></CardHeader>
          <CardContent>
            <p className="text-xl font-bold text-slate-900">{subscription.plan_name}</p>
            <p className="mt-1 text-xs text-slate-500">Grace window: {subscription.grace_period_days} days</p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader><CardTitle className="text-xs uppercase text-slate-500">Period Expires</CardTitle></CardHeader>
          <CardContent>
            <p className="text-xl font-bold text-slate-900">
              {new Date(subscription.current_period_end).toLocaleDateString()}
            </p>
            <p className="mt-1 text-xs text-slate-500">
              {subscription.days_remaining >= 0
                ? `${subscription.days_remaining} day(s) remaining`
                : `${Math.abs(subscription.days_remaining)} day(s) overdue`}
            </p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader><CardTitle className="text-xs uppercase text-slate-500">Access Status</CardTitle></CardHeader>
          <CardContent>
            <p className="text-xl font-bold text-slate-900">
              {subscription.is_expired ? "Locked (402)" : subscription.in_grace_period ? "Grace Period" : "Active"}
            </p>
            <p className="mt-1 text-xs text-slate-500">Instant unlock upon payment</p>
          </CardContent>
        </Card>
      </div>

      {statusMsg && <div className="rounded-md bg-emerald-50 px-4 py-3 text-sm text-emerald-800">{statusMsg}</div>}
      {errorMsg && <div className="rounded-md bg-rose-50 px-4 py-3 text-sm text-rose-800">{errorMsg}</div>}

      {/* Plan Selector + Checkout Tabs */}
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <CardTitle>Upgrade or Renew Plan</CardTitle>
            <div className="inline-flex rounded-md border border-slate-200 bg-slate-50 p-0.5 text-xs">
              <button
                type="button"
                onClick={() => setBillingCycle("monthly")}
                className={`rounded px-3 py-1 font-medium ${billingCycle === "monthly" ? "bg-white text-slate-900 shadow-sm" : "text-slate-600"}`}
              >
                Monthly
              </button>
              <button
                type="button"
                onClick={() => setBillingCycle("yearly")}
                className={`rounded px-3 py-1 font-medium ${billingCycle === "yearly" ? "bg-white text-slate-900 shadow-sm" : "text-slate-600"}`}
              >
                Yearly (Save ~17%)
              </button>
            </div>
          </div>
        </CardHeader>

        <CardContent className="space-y-6">
          <div className="grid gap-4 md:grid-cols-3">
            {plans.map((plan) => {
              const selected = plan.id === selectedPlanId;
              const price = billingCycle === "yearly" ? plan.annual_price_cents : plan.monthly_price_cents;
              return (
                <button
                  key={plan.id}
                  type="button"
                  onClick={() => setSelectedPlanId(plan.id)}
                  className={`flex flex-col justify-between rounded-lg border p-4 text-left transition-all ${
                    selected ? "border-slate-900 ring-1 ring-slate-900" : "border-slate-200 hover:border-slate-300"
                  }`}
                >
                  <div>
                    <div className="flex items-center justify-between">
                      <span className="font-semibold text-slate-900">{plan.name}</span>
                      {selected && <Check className="h-4 w-4 text-slate-900" />}
                    </div>
                    <p className="mt-1 text-xs text-slate-500">{plan.description}</p>
                    <p className="mt-3 text-2xl font-bold text-slate-900">
                      {formatCents(price)}
                      <span className="text-xs font-normal text-slate-400"> / {billingCycle === "yearly" ? "yr" : "mo"}</span>
                    </p>
                  </div>
                  <div className="mt-3 border-t border-slate-100 pt-2 text-[11px] text-slate-500">
                    {plan.max_users} Users • {plan.max_branches} Branches • {plan.included_modules.join(", ")}
                  </div>
                </button>
              );
            })}
          </div>

          {/* Two Payment Tabs */}
          <div className="rounded-lg border border-slate-200 p-4">
            <div className="mb-4 flex gap-2 border-b border-slate-200 pb-3">
              <button
                type="button"
                onClick={() => setPayTab("gateway")}
                className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium ${
                  payTab === "gateway" ? "bg-slate-900 text-white" : "bg-slate-100 text-slate-700"
                }`}
              >
                <CreditCard className="h-3.5 w-3.5" />
                Instant Online Pay
              </button>
              <button
                type="button"
                onClick={() => setPayTab("bank_transfer")}
                className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium ${
                  payTab === "bank_transfer" ? "bg-slate-900 text-white" : "bg-slate-100 text-slate-700"
                }`}
              >
                <Landmark className="h-3.5 w-3.5" />
                Bank Transfer (Upload Slip)
              </button>
            </div>

            {payTab === "gateway" ? (
              <div className="flex flex-wrap items-center justify-between gap-4">
                <div className="text-xs text-slate-600">
                  <p className="font-medium text-slate-900">
                    Total due: {formatCents(amountCents)} ({selectedPlan?.name} • {billingCycle})
                  </p>
                  <p className="mt-0.5">
                    Creates a gateway checkout session and processes instant webhook activation.
                  </p>
                </div>
                <Button
                  disabled={!selectedPlanId || checkoutGateway.isPending}
                  onClick={() => checkoutGateway.mutate()}
                >
                  {checkoutGateway.isPending ? "Processing payment..." : `Pay ${formatCents(amountCents)} Now`}
                </Button>
              </div>
            ) : (
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  submitBankTransfer.mutate();
                }}
                className="space-y-3"
              >
                <p className="text-xs text-slate-600">
                  Transfer <strong>{formatCents(amountCents)}</strong> to <strong>Strata ERP Holdings • Acc # 0192-8837-4410</strong>, then paste a reference or upload your bank slip below.
                </p>
                <FormField label="Bank Transfer Reference / Slip URL">
                  <Input
                    value={receiptUrl}
                    onChange={(e) => setReceiptUrl(e.target.value)}
                    placeholder="TXN-992831 or https://..."
                    required
                  />
                </FormField>
                <div>
                  <label className="block text-xs font-medium text-slate-700">Or upload slip image</label>
                  <input type="file" accept="image/*,.pdf" onChange={handleSlipUpload} className="mt-1 text-xs" />
                </div>
                <Button type="submit" disabled={!receiptUrl || submitBankTransfer.isPending}>
                  {submitBankTransfer.isPending ? "Submitting..." : "Submit Bank Transfer Slip"}
                </Button>
              </form>
            )}
          </div>
        </CardContent>
      </Card>

      {/* Invoice History */}
      <Card>
        <CardHeader><CardTitle>Subscription Invoices ({invoices.length})</CardTitle></CardHeader>
        <CardContent>
          {invoices.length === 0 ? (
            <p className="text-sm text-slate-500">No subscription invoices created yet.</p>
          ) : (
            <div className="divide-y divide-slate-100">
              {invoices.map((inv) => (
                <div key={inv.id} className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
                  <div>
                    <p className="font-medium text-slate-900">
                      {inv.plan_name} ({inv.billing_cycle}) — {inv.payment_method.replace("_", " ")}
                    </p>
                    <p className="text-xs text-slate-500">
                      {new Date(inv.created_at).toLocaleString()}
                      {inv.receipt_url && !inv.receipt_url.startsWith("data:") ? ` • Ref: ${inv.receipt_url}` : ""}
                    </p>
                  </div>
                  <div className="flex items-center gap-3">
                    <span className="font-semibold text-slate-900">{formatCents(inv.amount)}</span>
                    <Badge
                      variant={
                        inv.status === "paid" ? "success" : inv.status === "rejected" ? "danger" : "warning"
                      }
                    >
                      {inv.status}
                    </Badge>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

