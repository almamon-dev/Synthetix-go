"use client";

import * as React from "react";
import type { ColumnDef } from "@tanstack/react-table";
import type { Schemas } from "@erp/api-contract";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { DataTable } from "@/shared/components/data-table";
import { FormField, Input, SelectInput } from "@/shared/components/form-inputs";
import { formatCents } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";
import { useAccounts, useCreateAccount, useCreateVoucher, useVouchers } from "./hooks";

export function AccountingView() {
  const { activeTenant } = useTenantSession();
  const currency = activeTenant?.currency ?? "USD";
  const { data: accounts = [], isLoading: loadingAccounts } = useAccounts();
  const { data: vouchers = [] } = useVouchers();
  const createAccount = useCreateAccount();
  const createVoucher = useCreateVoucher();

  const [code, setCode] = React.useState("");
  const [name, setName] = React.useState("");
  const [type, setType] = React.useState<"asset" | "liability" | "equity" | "revenue" | "expense">("expense");

  const [voucherNo, setVoucherNo] = React.useState(`JV-${new Date().getFullYear()}-001`);
  const [entryDate, setEntryDate] = React.useState(new Date().toISOString().slice(0, 10));
  const [description, setDescription] = React.useState("");
  const [debitAccountId, setDebitAccountId] = React.useState("");
  const [creditAccountId, setCreditAccountId] = React.useState("");
  const [amountDollars, setAmountDollars] = React.useState("100.00");

  React.useEffect(() => {
    if (accounts.length >= 2 && !debitAccountId && !creditAccountId) {
      setDebitAccountId(accounts[0].id);
      setCreditAccountId(accounts[1].id);
    }
  }, [accounts, debitAccountId, creditAccountId]);

  const accountColumns: ColumnDef<Schemas["Account"]>[] = [
    { accessorKey: "code", header: "Code" },
    { accessorKey: "name", header: "Account Name" },
    {
      accessorKey: "type",
      header: "Type",
      cell: ({ row }) => <Badge variant="info">{row.original.type}</Badge>,
    },
    {
      accessorKey: "total_debit_cents",
      header: "Debits",
      cell: ({ row }) => formatCents(row.original.total_debit_cents, currency),
    },
    {
      accessorKey: "total_credit_cents",
      header: "Credits",
      cell: ({ row }) => formatCents(row.original.total_credit_cents, currency),
    },
  ];

  async function handleCreateAccount(e: React.FormEvent) {
    e.preventDefault();
    if (!code || !name) return;
    await createAccount.mutateAsync({ code, name, type });
    setCode("");
    setName("");
  }

  async function handlePostVoucher(e: React.FormEvent) {
    e.preventDefault();
    const cents = Math.round(parseFloat(amountDollars || "0") * 100);
    if (!debitAccountId || !creditAccountId || cents <= 0) return;
    await createVoucher.mutateAsync({
      voucher_no: voucherNo,
      entry_date: entryDate,
      description,
      lines: [
        { account_id: debitAccountId, debit_cents: cents, credit_cents: 0, memo: description },
        { account_id: creditAccountId, debit_cents: 0, credit_cents: cents, memo: description },
      ],
    });
    setDescription("");
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">Accounting & General Ledger</h1>
        <p className="text-sm text-slate-500">
          Double-entry Chart of Accounts and balanced journal vouchers isolated by tenant RLS.
        </p>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Add Account</CardTitle>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleCreateAccount} className="grid gap-3 sm:grid-cols-3">
              <FormField label="Code">
                <Input value={code} onChange={(e) => setCode(e.target.value)} placeholder="5100" required />
              </FormField>
              <FormField label="Account Name">
                <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Cloud Hosting" required />
              </FormField>
              <FormField label="Type">
                <SelectInput
                  value={type}
                  onChange={(e) => setType(e.target.value as typeof type)}
                >
                  <option value="asset">Asset</option>
                  <option value="liability">Liability</option>
                  <option value="equity">Equity</option>
                  <option value="revenue">Revenue</option>
                  <option value="expense">Expense</option>
                </SelectInput>
              </FormField>
              <div className="sm:col-span-3">
                <Button type="submit" disabled={createAccount.isPending}>
                  {createAccount.isPending ? "Saving..." : "Create Account"}
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Post Double-Entry Voucher</CardTitle>
          </CardHeader>
          <CardContent>
            <form onSubmit={handlePostVoucher} className="grid gap-3 sm:grid-cols-2">
              <FormField label="Voucher No">
                <Input value={voucherNo} onChange={(e) => setVoucherNo(e.target.value)} required />
              </FormField>
              <FormField label="Entry Date">
                <Input type="date" value={entryDate} onChange={(e) => setEntryDate(e.target.value)} required />
              </FormField>
              <FormField label="Debit Account">
                <SelectInput value={debitAccountId} onChange={(e) => setDebitAccountId(e.target.value)}>
                  {accounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.code} - {a.name}
                    </option>
                  ))}
                </SelectInput>
              </FormField>
              <FormField label="Credit Account">
                <SelectInput value={creditAccountId} onChange={(e) => setCreditAccountId(e.target.value)}>
                  {accounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.code} - {a.name}
                    </option>
                  ))}
                </SelectInput>
              </FormField>
              <FormField label={`Amount (${currency})`}>
                <Input
                  type="number"
                  step="0.01"
                  min="0.01"
                  value={amountDollars}
                  onChange={(e) => setAmountDollars(e.target.value)}
                  required
                />
              </FormField>
              <FormField label="Description">
                <Input
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="Monthly invoice settlement"
                />
              </FormField>
              <div className="sm:col-span-2">
                <Button type="submit" disabled={createVoucher.isPending || accounts.length < 2}>
                  {createVoucher.isPending ? "Posting..." : "Post Balanced Voucher"}
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Chart of Accounts</CardTitle>
        </CardHeader>
        <CardContent>
          {loadingAccounts ? (
            <p className="text-sm text-slate-500">Loading chart of accounts...</p>
          ) : (
            <DataTable columns={accountColumns} data={accounts} searchPlaceholder="Search accounts..." />
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Recent Journal Vouchers ({vouchers.length})</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          {vouchers.length === 0 ? (
            <p className="text-sm text-slate-500">No journal vouchers posted yet.</p>
          ) : (
            vouchers.map((v) => (
              <div key={v.id} className="rounded-lg border border-slate-200 p-3">
                <div className="flex items-center justify-between">
                  <div>
                    <span className="font-semibold text-slate-900">{v.voucher_no}</span>
                    <span className="ml-2 text-xs text-slate-500">{v.entry_date}</span>
                    {v.description && <p className="text-xs text-slate-600">{v.description}</p>}
                  </div>
                  <Badge variant="success">{v.status}</Badge>
                </div>
                <div className="mt-2 grid gap-1 border-t border-slate-100 pt-2 text-xs text-slate-600">
                  {v.lines.map((l) => (
                    <div key={l.id} className="flex justify-between">
                      <span>
                        {l.account_code} {l.account_name}
                      </span>
                      <span>
                        {l.debit_cents > 0
                          ? `DR ${formatCents(l.debit_cents, currency)}`
                          : `CR ${formatCents(l.credit_cents, currency)}`}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            ))
          )}
        </CardContent>
      </Card>
    </div>
  );
}

