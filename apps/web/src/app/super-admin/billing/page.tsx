"use client";

import { Badge, Button } from "@erp/ui";
import { formatCents } from "@/shared/api/client";
import {
  useAdminBilling,
  useAdminInvoices,
  useApproveInvoice,
  useRejectInvoice,
} from "@/modules/superadmin/hooks";

export default function SuperAdminBillingPage() {
  const { data: invoices = [], isLoading: loadingInvoices } = useAdminInvoices();
  const { data: events = [], isLoading: loadingEvents } = useAdminBilling();
  const approve = useApproveInvoice();
  const reject = useRejectInvoice();

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-lg font-semibold tracking-tight text-neutral-900">Billing & Payments</h1>
        <p className="text-xs text-neutral-500">
          Approve manual bank transfer slips and monitor subscription payments across all tenants.
        </p>
      </div>

      {/* Subscription Invoices / Manual Bank Transfer Approvals */}
      <div className="overflow-x-auto rounded-lg border border-neutral-200 bg-white">
        <div className="border-b border-neutral-200 px-4 py-3">
          <h2 className="text-sm font-semibold text-neutral-900">
            Subscription Invoices & Bank Transfer Approvals
          </h2>
        </div>
        <table className="w-full text-left text-xs">
          <thead className="border-b border-neutral-200 bg-neutral-50 text-[11px] font-medium uppercase tracking-wider text-neutral-500">
            <tr>
              <th className="px-4 py-2.5">Tenant</th>
              <th className="px-4 py-2.5">Plan / Cycle</th>
              <th className="px-4 py-2.5">Method & Slip</th>
              <th className="px-4 py-2.5">Amount</th>
              <th className="px-4 py-2.5">Status</th>
              <th className="px-4 py-2.5 text-right">Action</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-neutral-100">
            {loadingInvoices ? (
              <tr>
                <td colSpan={6} className="px-4 py-8 text-center text-neutral-500">
                  Loading invoices...
                </td>
              </tr>
            ) : invoices.length === 0 ? (
              <tr>
                <td colSpan={6} className="px-4 py-8 text-center text-neutral-500">
                  No subscription invoices yet.
                </td>
              </tr>
            ) : (
              invoices.map((inv) => (
                <tr key={inv.id} className="hover:bg-neutral-50">
                  <td className="px-4 py-2.5 font-medium text-neutral-900">{inv.tenant_name}</td>
                  <td className="px-4 py-2.5 text-neutral-600">
                    {inv.plan_name} ({inv.billing_cycle})
                  </td>
                  <td className="px-4 py-2.5 text-neutral-600">
                    <span>{inv.payment_method.replace("_", " ")}</span>
                    {inv.receipt_url && (
                      <span className="ml-2 font-mono text-[11px] text-neutral-400">
                        {inv.receipt_url.startsWith("data:") ? "[Uploaded slip]" : inv.receipt_url}
                      </span>
                    )}
                  </td>
                  <td className="px-4 py-2.5 font-medium tabular-nums text-neutral-900">
                    {formatCents(inv.amount)}
                  </td>
                  <td className="px-4 py-2.5">
                    <Badge
                      variant={
                        inv.status === "paid" ? "success" : inv.status === "rejected" ? "danger" : "warning"
                      }
                    >
                      {inv.status}
                    </Badge>
                  </td>
                  <td className="px-4 py-2.5 text-right">
                    {inv.status === "pending" && (
                      <div className="inline-flex gap-1.5">
                        <Button
                          size="sm"
                          disabled={approve.isPending}
                          onClick={() => approve.mutate(inv.id)}
                        >
                          Approve
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={reject.isPending}
                          onClick={() => reject.mutate(inv.id)}
                        >
                          Reject
                        </Button>
                      </div>
                    )}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {/* Billing Events Ledger */}
      <div className="overflow-x-auto rounded-lg border border-neutral-200 bg-white">
        <div className="border-b border-neutral-200 px-4 py-3">
          <h2 className="text-sm font-semibold text-neutral-900">Billing Event Ledger</h2>
        </div>
        <table className="w-full text-left text-xs">
          <thead className="border-b border-neutral-200 bg-neutral-50 text-[11px] font-medium uppercase tracking-wider text-neutral-500">
            <tr>
              <th className="px-4 py-2.5">Tenant</th>
              <th className="px-4 py-2.5">Event</th>
              <th className="px-4 py-2.5">Description</th>
              <th className="px-4 py-2.5">Amount</th>
              <th className="px-4 py-2.5">Occurred</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-neutral-100">
            {loadingEvents ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-neutral-500">
                  Loading billing ledger...
                </td>
              </tr>
            ) : events.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-neutral-500">
                  No billing events recorded yet.
                </td>
              </tr>
            ) : (
              events.map((ev) => (
                <tr key={ev.id} className="hover:bg-neutral-50">
                  <td className="px-4 py-2.5 font-medium text-neutral-900">{ev.tenant_name}</td>
                  <td className="px-4 py-2.5">
                    <Badge
                      variant={
                        ev.event_type === "payment_failed"
                          ? "danger"
                          : ev.event_type === "refund"
                            ? "warning"
                            : "success"
                      }
                    >
                      {ev.event_type.replace("_", " ")}
                    </Badge>
                  </td>
                  <td className="px-4 py-2.5 text-neutral-600">{ev.description}</td>
                  <td className="px-4 py-2.5 font-medium tabular-nums text-neutral-900">
                    {formatCents(ev.amount_cents, ev.currency)}
                  </td>
                  <td className="px-4 py-2.5 tabular-nums text-neutral-500">
                    {new Date(ev.occurred_at).toLocaleString()}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
