"use client";

import * as React from "react";
import type { ColumnDef } from "@tanstack/react-table";
import type { Schemas } from "@erp/api-contract";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle } from "@erp/ui";
import { DataTable } from "@/shared/components/data-table";
import { FormField, Input } from "@/shared/components/form-inputs";
import { formatCents } from "@/shared/api/client";
import { useTenantSession } from "@/shared/providers/app-provider";
import { useCreateEmployee, useEmployees, usePayrollRuns, useRunPayroll } from "./hooks";

export function HrmView() {
  const { activeTenant } = useTenantSession();
  const currency = activeTenant?.currency ?? "USD";
  const { data: employees = [], isLoading } = useEmployees();
  const { data: payrollRuns = [] } = usePayrollRuns();
  const createEmployee = useCreateEmployee();
  const runPayroll = useRunPayroll();

  const [empCode, setEmpCode] = React.useState("");
  const [fullName, setFullName] = React.useState("");
  const [email, setEmail] = React.useState("");
  const [designation, setDesignation] = React.useState("");
  const [salaryDollars, setSalaryDollars] = React.useState("3000");

  const [periodStart, setPeriodStart] = React.useState(
    new Date(new Date().getFullYear(), new Date().getMonth(), 1).toISOString().slice(0, 10)
  );
  const [periodEnd, setPeriodEnd] = React.useState(new Date().toISOString().slice(0, 10));

  const columns: ColumnDef<Schemas["Employee"]>[] = [
    { accessorKey: "employee_code", header: "Code" },
    { accessorKey: "full_name", header: "Employee" },
    { accessorKey: "email", header: "Email" },
    { accessorKey: "designation", header: "Role / Title" },
    {
      accessorKey: "base_salary_cents",
      header: "Base Salary",
      cell: ({ row }) => formatCents(row.original.base_salary_cents, currency),
    },
    {
      accessorKey: "status",
      header: "Status",
      cell: ({ row }) => <Badge variant="success">{row.original.status}</Badge>,
    },
  ];

  async function handleAddEmployee(e: React.FormEvent) {
    e.preventDefault();
    await createEmployee.mutateAsync({
      employee_code: empCode,
      full_name: fullName,
      email,
      designation,
      base_salary_cents: Math.round(parseFloat(salaryDollars || "0") * 100),
    });
    setEmpCode("");
    setFullName("");
    setEmail("");
    setDesignation("");
  }

  async function handleRunPayroll(e: React.FormEvent) {
    e.preventDefault();
    await runPayroll.mutateAsync({ period_start: periodStart, period_end: periodEnd });
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">HRM & Payroll</h1>
        <p className="text-sm text-slate-500">
          Manage your employee directory and generate tenant-isolated payroll runs.
        </p>
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>Add Employee</CardTitle>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleAddEmployee} className="grid gap-3 sm:grid-cols-3">
              <FormField label="Employee Code">
                <Input value={empCode} onChange={(e) => setEmpCode(e.target.value)} placeholder="EMP-001" required />
              </FormField>
              <FormField label="Full Name">
                <Input value={fullName} onChange={(e) => setFullName(e.target.value)} placeholder="Amina Rahman" required />
              </FormField>
              <FormField label="Work Email">
                <Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="amina@company.com" required />
              </FormField>
              <FormField label="Designation">
                <Input value={designation} onChange={(e) => setDesignation(e.target.value)} placeholder="Senior Engineer" />
              </FormField>
              <FormField label={`Monthly Salary (${currency})`}>
                <Input
                  type="number"
                  step="0.01"
                  value={salaryDollars}
                  onChange={(e) => setSalaryDollars(e.target.value)}
                  required
                />
              </FormField>
              <div className="flex items-end">
                <Button type="submit" disabled={createEmployee.isPending} className="w-full">
                  {createEmployee.isPending ? "Saving..." : "Add Employee"}
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Run Payroll</CardTitle>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleRunPayroll} className="space-y-3">
              <FormField label="Period Start">
                <Input type="date" value={periodStart} onChange={(e) => setPeriodStart(e.target.value)} required />
              </FormField>
              <FormField label="Period End">
                <Input type="date" value={periodEnd} onChange={(e) => setPeriodEnd(e.target.value)} required />
              </FormField>
              <Button type="submit" className="w-full" disabled={runPayroll.isPending || employees.length === 0}>
                {runPayroll.isPending ? "Processing..." : "Generate Payroll Run"}
              </Button>
            </form>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Employee Directory</CardTitle>
        </CardHeader>
        <CardContent>
          {isLoading ? (
            <p className="text-sm text-slate-500">Loading employees...</p>
          ) : (
            <DataTable columns={columns} data={employees} searchPlaceholder="Search employees..." />
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Payroll History ({payrollRuns.length})</CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          {payrollRuns.length === 0 ? (
            <p className="text-sm text-slate-500">No payroll runs generated yet.</p>
          ) : (
            payrollRuns.map((run) => (
              <div key={run.id} className="flex items-center justify-between rounded-lg border border-slate-200 p-3 text-sm">
                <div>
                  <p className="font-medium text-slate-900">
                    {run.period_start} → {run.period_end}
                  </p>
                  <p className="text-xs text-slate-500">Gross: {formatCents(run.total_gross_cents, currency)}</p>
                </div>
                <div className="flex items-center gap-3">
                  <span className="font-semibold text-slate-900">{formatCents(run.total_net_cents, currency)}</span>
                  <Badge variant="success">{run.status}</Badge>
                </div>
              </div>
            ))
          )}
        </CardContent>
      </Card>
    </div>
  );
}

