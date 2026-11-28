-- +goose Up
-- Subscription Plans catalog
CREATE TABLE IF NOT EXISTS plans (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                TEXT NOT NULL UNIQUE,
    name                TEXT NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    monthly_price_cents BIGINT NOT NULL DEFAULT 0 CHECK (monthly_price_cents >= 0),
    annual_price_cents  BIGINT NOT NULL DEFAULT 0 CHECK (annual_price_cents >= 0),
    max_users           INTEGER NOT NULL DEFAULT 10,
    max_branches        INTEGER NOT NULL DEFAULT 3,
    max_employees       INTEGER NOT NULL DEFAULT 50,
    max_products        INTEGER NOT NULL DEFAULT 500,
    included_modules    JSONB NOT NULL DEFAULT '["accounting","hrm","inventory"]'::jsonb,
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO plans (code, name, description, monthly_price_cents, annual_price_cents, max_users, max_branches, max_employees, max_products, included_modules)
VALUES
    ('starter', 'Starter', 'Core ERP for early-stage teams and single-branch operations', 0, 0, 10, 3, 50, 500, '["accounting","hrm","inventory"]'::jsonb),
    ('growth', 'Growth', 'Multi-branch ERP with expanded workforce and inventory capacity', 4900, 49000, 50, 10, 250, 5000, '["accounting","hrm","inventory"]'::jsonb),
    ('enterprise', 'Enterprise', 'High-volume multi-branch ERP with dedicated scale quotas', 19900, 199000, 500, 100, 5000, 50000, '["accounting","hrm","inventory"]'::jsonb)
ON CONFLICT (code) DO NOTHING;

-- Tenant subscription expiry, MRR tracking, and manual module overrides
ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS current_period_end TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '14 days'),
    ADD COLUMN IF NOT EXISTS mrr_cents BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tenant_module_overrides JSONB NOT NULL DEFAULT '{}'::jsonb;

UPDATE tenants
SET mrr_cents = CASE plan
    WHEN 'enterprise' THEN 19900
    WHEN 'growth' THEN 4900
    ELSE 0
END
WHERE mrr_cents = 0;

-- Platform billing & subscription lifecycle event ledger
CREATE TABLE IF NOT EXISTS billing_events (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    event_type   TEXT NOT NULL CHECK (event_type IN ('invoice_paid', 'payment_failed', 'subscription_started', 'plan_upgraded', 'refund')),
    amount_cents BIGINT NOT NULL DEFAULT 0,
    currency     CHAR(3) NOT NULL DEFAULT 'USD',
    description  TEXT NOT NULL DEFAULT '',
    occurred_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_billing_events_occurred ON billing_events(occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_billing_events_tenant ON billing_events(tenant_id, occurred_at DESC);

-- +goose Down
DROP TABLE IF EXISTS billing_events;
ALTER TABLE tenants
    DROP COLUMN IF EXISTS tenant_module_overrides,
    DROP COLUMN IF EXISTS mrr_cents,
    DROP COLUMN IF EXISTS current_period_end;
DROP TABLE IF EXISTS plans;

