-- +goose Up
-- Platform Super-Admin capability on global users
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS is_platform_admin BOOLEAN NOT NULL DEFAULT FALSE;

-- Extend tenants with branding, domain, contact details, quotas, modules, and lifecycle timestamps
ALTER TABLE tenants DROP CONSTRAINT IF EXISTS tenants_status_check;

ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS subdomain TEXT UNIQUE,
    ADD COLUMN IF NOT EXISTS custom_domain TEXT UNIQUE,
    ADD COLUMN IF NOT EXISTS logo_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS brand_color TEXT NOT NULL DEFAULT '#0f172a',
    ADD COLUMN IF NOT EXISTS contact_email TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS contact_phone TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS address TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS tax_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS enabled_modules JSONB NOT NULL DEFAULT '["accounting","hrm","inventory"]'::jsonb,
    ADD COLUMN IF NOT EXISTS max_users INTEGER NOT NULL DEFAULT 10,
    ADD COLUMN IF NOT EXISTS max_branches INTEGER NOT NULL DEFAULT 3,
    ADD COLUMN IF NOT EXISTS max_employees INTEGER NOT NULL DEFAULT 50,
    ADD COLUMN IF NOT EXISTS max_products INTEGER NOT NULL DEFAULT 500,
    ADD COLUMN IF NOT EXISTS activated_at TIMESTAMPTZ DEFAULT NOW(),
    ADD COLUMN IF NOT EXISTS suspended_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS suspension_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS offboarding_reason TEXT NOT NULL DEFAULT '';

ALTER TABLE tenants
    ADD CONSTRAINT tenants_status_check
    CHECK (status IN ('pending_activation', 'trial', 'active', 'suspended', 'archived'));

UPDATE tenants SET subdomain = slug WHERE subdomain IS NULL;

-- Multi-Branch Support (Tenant-scoped with RLS)
CREATE TABLE branches (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code            TEXT NOT NULL,
    name            TEXT NOT NULL,
    address         TEXT NOT NULL DEFAULT '',
    phone           TEXT NOT NULL DEFAULT '',
    email           TEXT NOT NULL DEFAULT '',
    is_headquarters BOOLEAN NOT NULL DEFAULT FALSE,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);

CREATE INDEX idx_branches_tenant ON branches(tenant_id);

-- Optional branch linkage across ERP modules
ALTER TABLE warehouses ADD COLUMN IF NOT EXISTS branch_id UUID REFERENCES branches(id) ON DELETE SET NULL;
ALTER TABLE employees ADD COLUMN IF NOT EXISTS branch_id UUID REFERENCES branches(id) ON DELETE SET NULL;
ALTER TABLE journal_entries ADD COLUMN IF NOT EXISTS branch_id UUID REFERENCES branches(id) ON DELETE SET NULL;

-- Enforce PostgreSQL RLS on branches
ALTER TABLE branches ENABLE ROW LEVEL SECURITY;
ALTER TABLE branches FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_branches ON branches
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

-- New RBAC permissions for tenant settings & branches
INSERT INTO permissions (code, module, description) VALUES
    ('identity.tenant.write', 'identity', 'Edit tenant profile, branding, domain, and offboarding'),
    ('identity.branches.read', 'identity', 'View company branches'),
    ('identity.branches.write', 'identity', 'Create and manage company branches')
ON CONFLICT (code) DO NOTHING;

-- Grant new permissions to existing system Owner roles
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.name = 'Owner'
  AND p.code IN ('identity.tenant.write', 'identity.branches.read', 'identity.branches.write')
ON CONFLICT DO NOTHING;

-- Ensure existing tenants have a default Headquarters branch
INSERT INTO branches (tenant_id, code, name, is_headquarters)
SELECT t.id, 'HQ', 'Headquarters', TRUE
FROM tenants t
WHERE NOT EXISTS (
    SELECT 1 FROM branches b WHERE b.tenant_id = t.id
);

-- +goose Down
DROP POLICY IF EXISTS tenant_isolation_branches ON branches;
ALTER TABLE branches NO FORCE ROW LEVEL SECURITY;
ALTER TABLE branches DISABLE ROW LEVEL SECURITY;

ALTER TABLE journal_entries DROP COLUMN IF EXISTS branch_id;
ALTER TABLE employees DROP COLUMN IF EXISTS branch_id;
ALTER TABLE warehouses DROP COLUMN IF EXISTS branch_id;
DROP TABLE IF EXISTS branches;

