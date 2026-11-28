-- +goose Up
-- Departments
CREATE TABLE departments (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    code       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);

-- Employees
CREATE TABLE employees (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id          UUID REFERENCES users(id) ON DELETE SET NULL,
    department_id    UUID REFERENCES departments(id) ON DELETE SET NULL,
    employee_code    TEXT NOT NULL,
    full_name        TEXT NOT NULL,
    email            TEXT NOT NULL,
    designation      TEXT NOT NULL DEFAULT '',
    base_salary_cents BIGINT NOT NULL DEFAULT 0 CHECK (base_salary_cents >= 0),
    hire_date        DATE NOT NULL DEFAULT CURRENT_DATE,
    status           TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'on_leave', 'terminated')),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, employee_code),
    UNIQUE (tenant_id, email)
);

CREATE INDEX idx_employees_tenant_dept ON employees(tenant_id, department_id);

-- Attendance Records
CREATE TABLE attendance_records (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    employee_id  UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    work_date    DATE NOT NULL,
    status       TEXT NOT NULL CHECK (status IN ('present', 'absent', 'late', 'leave')),
    check_in_at  TIMESTAMPTZ,
    check_out_at TIMESTAMPTZ,
    notes        TEXT NOT NULL DEFAULT '',
    UNIQUE (tenant_id, employee_id, work_date)
);

CREATE INDEX idx_attendance_tenant_date ON attendance_records(tenant_id, work_date DESC);

-- Payroll Runs
CREATE TABLE payroll_runs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    period_start      DATE NOT NULL,
    period_end        DATE NOT NULL,
    status            TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'approved', 'paid')),
    total_gross_cents BIGINT NOT NULL DEFAULT 0,
    total_net_cents   BIGINT NOT NULL DEFAULT 0,
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, period_start, period_end)
);

CREATE TABLE payslips (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    payroll_run_id   UUID NOT NULL REFERENCES payroll_runs(id) ON DELETE CASCADE,
    employee_id      UUID NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    gross_cents      BIGINT NOT NULL DEFAULT 0,
    deductions_cents BIGINT NOT NULL DEFAULT 0,
    net_cents        BIGINT NOT NULL DEFAULT 0,
    UNIQUE (tenant_id, payroll_run_id, employee_id)
);

-- +goose Down
DROP TABLE IF EXISTS payslips;
DROP TABLE IF EXISTS payroll_runs;
DROP TABLE IF EXISTS attendance_records;
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS departments;

