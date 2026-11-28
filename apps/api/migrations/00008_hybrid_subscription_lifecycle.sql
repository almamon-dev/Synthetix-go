-- +goose Up
-- Hybrid SaaS Subscriptions (14-day trial, 3-day grace period, and billing wall)
CREATE TABLE IF NOT EXISTS tenant_subscriptions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL UNIQUE REFERENCES tenants(id) ON DELETE CASCADE,
    plan_id            UUID NOT NULL REFERENCES plans(id) ON DELETE RESTRICT,
    status             TEXT NOT NULL DEFAULT 'trialing' CHECK (status IN ('trialing', 'active', 'past_due', 'expired')),
    current_period_end TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '14 days'),
    grace_period_days  INTEGER NOT NULL DEFAULT 3 CHECK (grace_period_days >= 0),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Subscription Invoices (Gateway + Manual Bank Transfer slips)
CREATE TABLE IF NOT EXISTS subscription_invoices (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    plan_id        UUID NOT NULL REFERENCES plans(id) ON DELETE RESTRICT,
    amount         BIGINT NOT NULL CHECK (amount >= 0),
    payment_method TEXT NOT NULL CHECK (payment_method IN ('gateway', 'bank_transfer')),
    receipt_url    TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'rejected')),
    billing_cycle  TEXT NOT NULL DEFAULT 'monthly' CHECK (billing_cycle IN ('monthly', 'yearly')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paid_at        TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_subscription_invoices_tenant ON subscription_invoices(tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_subscription_invoices_status ON subscription_invoices(status, created_at DESC);

-- Backfill tenant_subscriptions for existing tenants
INSERT INTO tenant_subscriptions (tenant_id, plan_id, status, current_period_end, grace_period_days)
SELECT
    t.id,
    COALESCE((SELECT p.id FROM plans p WHERE p.code = t.plan LIMIT 1), (SELECT p.id FROM plans p ORDER BY p.monthly_price_cents ASC LIMIT 1)),
    CASE t.status
        WHEN 'trial' THEN 'trialing'
        WHEN 'active' THEN 'active'
        WHEN 'suspended' THEN 'past_due'
        ELSE 'expired'
    END,
    t.current_period_end,
    3
FROM tenants t
WHERE NOT EXISTS (
    SELECT 1 FROM tenant_subscriptions ts WHERE ts.tenant_id = t.id
);

-- Enable PostgreSQL RLS on subscription tables (with platform admin bypass for superadmin/webhooks)
ALTER TABLE tenant_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_subscriptions ON tenant_subscriptions
    USING (
        NULLIF(current_setting('app.platform_admin', true), '') = 'true'
        OR tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
    )
    WITH CHECK (
        NULLIF(current_setting('app.platform_admin', true), '') = 'true'
        OR tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
    );

ALTER TABLE subscription_invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE subscription_invoices FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_subscription_invoices ON subscription_invoices
    USING (
        NULLIF(current_setting('app.platform_admin', true), '') = 'true'
        OR tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
    )
    WITH CHECK (
        NULLIF(current_setting('app.platform_admin', true), '') = 'true'
        OR tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
    );

-- +goose Down
DROP POLICY IF EXISTS tenant_isolation_subscription_invoices ON subscription_invoices;
ALTER TABLE subscription_invoices NO FORCE ROW LEVEL SECURITY;
ALTER TABLE subscription_invoices DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation_tenant_subscriptions ON tenant_subscriptions;
ALTER TABLE tenant_subscriptions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenant_subscriptions DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS subscription_invoices;
DROP TABLE IF EXISTS tenant_subscriptions;

