-- +goose Up
-- Chart of Accounts (Multi-tenant)
CREATE TABLE accounts (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code        TEXT NOT NULL,
    name        TEXT NOT NULL,
    type        TEXT NOT NULL CHECK (type IN ('asset', 'liability', 'equity', 'revenue', 'expense')),
    parent_id   UUID REFERENCES accounts(id) ON DELETE SET NULL,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);

CREATE INDEX idx_accounts_tenant_type ON accounts(tenant_id, type);

-- Journal Entries / Vouchers
CREATE TABLE journal_entries (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    voucher_no   TEXT NOT NULL,
    entry_date   DATE NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'posted', 'void')),
    created_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    posted_at    TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, voucher_no)
);

CREATE INDEX idx_journal_entries_tenant_date ON journal_entries(tenant_id, entry_date DESC);

-- Double-Entry Journal Lines (Amounts stored in minor currency units / cents as BIGINT)
CREATE TABLE journal_lines (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    journal_entry_id UUID NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    account_id       UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    debit_cents      BIGINT NOT NULL DEFAULT 0 CHECK (debit_cents >= 0),
    credit_cents     BIGINT NOT NULL DEFAULT 0 CHECK (credit_cents >= 0),
    memo             TEXT NOT NULL DEFAULT '',
    CHECK ((debit_cents > 0 AND credit_cents = 0) OR (credit_cents > 0 AND debit_cents = 0))
);

CREATE INDEX idx_journal_lines_entry ON journal_lines(tenant_id, journal_entry_id);
CREATE INDEX idx_journal_lines_account ON journal_lines(tenant_id, account_id);

-- +goose Down
DROP TABLE IF EXISTS journal_lines;
DROP TABLE IF EXISTS journal_entries;
DROP TABLE IF EXISTS accounts;

