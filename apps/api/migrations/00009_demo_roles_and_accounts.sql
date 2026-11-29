-- +goose Up
-- Seed permissions for built-in system roles and provision quick-demo accounts
-- (Password for all seeded demo accounts: Password123!)

-- +goose StatementBegin
DO $$
DECLARE
    v_tenant_id     UUID;
    v_plan_id       UUID;
    v_hq_id         UUID;
    v_owner_role    UUID;
    v_acct_role     UUID;
    v_hr_role       UUID;
    v_wh_role       UUID;
    v_user_id       UUID;
    v_demo_hash     TEXT := '$2b$10$VU2uFYTZHw/qWYTx2BwL5unfwCd7lN7QWlh6jV3G/luX0E9rRTMsG';
BEGIN
    PERFORM set_config('app.platform_admin', 'true', true);

    SELECT id INTO v_tenant_id
    FROM tenants
    ORDER BY created_at ASC
    LIMIT 1;

    IF v_tenant_id IS NULL THEN
        INSERT INTO tenants (
            name, slug, subdomain, plan, status, currency,
            enabled_modules, max_users, max_branches, max_employees, max_products, mrr_cents
        )
        VALUES (
            'Acme Holdings Ltd', 'acme-holdings-ltd', 'acme', 'growth', 'trial', 'USD',
            '["accounting","hrm","inventory"]'::jsonb, 50, 10, 250, 5000, 4900
        )
        RETURNING id INTO v_tenant_id;

        PERFORM set_config('app.current_tenant_id', v_tenant_id::text, true);

        SELECT id INTO v_plan_id FROM plans WHERE code = 'growth' LIMIT 1;
        IF v_plan_id IS NOT NULL THEN
            INSERT INTO tenant_subscriptions (tenant_id, plan_id, status, current_period_end, grace_period_days)
            VALUES (v_tenant_id, v_plan_id, 'trialing', NOW() + INTERVAL '14 days', 3)
            ON CONFLICT (tenant_id) DO NOTHING;
        END IF;

        INSERT INTO branches (tenant_id, code, name, is_headquarters)
        VALUES (v_tenant_id, 'HQ', 'Headquarters', TRUE)
        RETURNING id INTO v_hq_id;

        INSERT INTO accounts (tenant_id, code, name, type)
        VALUES
            (v_tenant_id, '1000', 'Cash & Bank', 'asset'),
            (v_tenant_id, '1200', 'Accounts Receivable', 'asset'),
            (v_tenant_id, '1400', 'Inventory Asset', 'asset'),
            (v_tenant_id, '2000', 'Accounts Payable', 'liability'),
            (v_tenant_id, '3000', 'Owner Equity', 'equity'),
            (v_tenant_id, '4000', 'Sales Revenue', 'revenue'),
            (v_tenant_id, '5000', 'Operating Expenses', 'expense');

        INSERT INTO warehouses (tenant_id, branch_id, code, name, location)
        VALUES (v_tenant_id, v_hq_id, 'WH-MAIN', 'Main Warehouse', 'Headquarters');
    ELSE
        PERFORM set_config('app.current_tenant_id', v_tenant_id::text, true);
    END IF;

    -- Ensure built-in roles exist for the primary tenant
    INSERT INTO roles (tenant_id, name, description, is_system)
    VALUES
        (v_tenant_id, 'Owner', 'Full access to all ERP modules and tenant settings', TRUE),
        (v_tenant_id, 'Accountant', 'Manage chart of accounts and journal vouchers', TRUE),
        (v_tenant_id, 'HR Manager', 'Manage employees, attendance, and payroll', TRUE),
        (v_tenant_id, 'Warehouse Manager', 'Manage products, warehouses, and stock movements', TRUE)
    ON CONFLICT (tenant_id, name) DO NOTHING;

    -- Grant full permissions to Owner across all tenants and module permissions to built-in roles
    INSERT INTO role_permissions (role_id, permission_id)
    SELECT r.id, p.id
    FROM roles r
    JOIN permissions p ON (
        r.name = 'Owner'
        OR (r.name = 'Accountant' AND (p.module = 'accounting' OR p.code = 'identity.users.read'))
        OR (r.name = 'HR Manager' AND (p.module = 'hrm' OR p.code = 'identity.users.read'))
        OR (r.name = 'Warehouse Manager' AND (p.module = 'inventory' OR p.code = 'identity.users.read'))
    )
    ON CONFLICT DO NOTHING;

    SELECT id INTO v_owner_role FROM roles WHERE tenant_id = v_tenant_id AND name = 'Owner' LIMIT 1;
    SELECT id INTO v_acct_role FROM roles WHERE tenant_id = v_tenant_id AND name = 'Accountant' LIMIT 1;
    SELECT id INTO v_hr_role FROM roles WHERE tenant_id = v_tenant_id AND name = 'HR Manager' LIMIT 1;
    SELECT id INTO v_wh_role FROM roles WHERE tenant_id = v_tenant_id AND name = 'Warehouse Manager' LIMIT 1;

    -- Seed Super Admin
    INSERT INTO users (email, password_hash, full_name, is_platform_admin)
    VALUES ('superadmin@synthetix.local', v_demo_hash, 'Platform Super Admin', TRUE)
    ON CONFLICT (email) DO UPDATE SET is_platform_admin = TRUE
    RETURNING id INTO v_user_id;
    INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status)
    VALUES (v_tenant_id, v_user_id, v_owner_role, 'active')
    ON CONFLICT (tenant_id, user_id) DO NOTHING;

    -- Seed Company Owner
    INSERT INTO users (email, password_hash, full_name, is_platform_admin)
    VALUES ('owner@acme.com', v_demo_hash, 'Test Owner', TRUE)
    ON CONFLICT (email) DO NOTHING;
    SELECT id INTO v_user_id FROM users WHERE email = 'owner@acme.com';
    INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status)
    VALUES (v_tenant_id, v_user_id, v_owner_role, 'active')
    ON CONFLICT (tenant_id, user_id) DO NOTHING;

    -- Seed Branch Admin
    INSERT INTO users (email, password_hash, full_name, is_platform_admin)
    VALUES ('admin@acme.com', v_demo_hash, 'Branch Admin', FALSE)
    ON CONFLICT (email) DO NOTHING;
    SELECT id INTO v_user_id FROM users WHERE email = 'admin@acme.com';
    INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status)
    VALUES (v_tenant_id, v_user_id, v_owner_role, 'active')
    ON CONFLICT (tenant_id, user_id) DO NOTHING;

    -- Seed Accountant
    INSERT INTO users (email, password_hash, full_name, is_platform_admin)
    VALUES ('accountant@acme.com', v_demo_hash, 'Chief Accountant', FALSE)
    ON CONFLICT (email) DO NOTHING;
    SELECT id INTO v_user_id FROM users WHERE email = 'accountant@acme.com';
    INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status)
    VALUES (v_tenant_id, v_user_id, v_acct_role, 'active')
    ON CONFLICT (tenant_id, user_id) DO NOTHING;

    -- Seed HR Manager
    INSERT INTO users (email, password_hash, full_name, is_platform_admin)
    VALUES ('hr@acme.com', v_demo_hash, 'HR Manager', FALSE)
    ON CONFLICT (email) DO NOTHING;
    SELECT id INTO v_user_id FROM users WHERE email = 'hr@acme.com';
    INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status)
    VALUES (v_tenant_id, v_user_id, v_hr_role, 'active')
    ON CONFLICT (tenant_id, user_id) DO NOTHING;

    -- Seed Warehouse Manager
    INSERT INTO users (email, password_hash, full_name, is_platform_admin)
    VALUES ('warehouse@acme.com', v_demo_hash, 'Warehouse Manager', FALSE)
    ON CONFLICT (email) DO NOTHING;
    SELECT id INTO v_user_id FROM users WHERE email = 'warehouse@acme.com';
    INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status)
    VALUES (v_tenant_id, v_user_id, v_wh_role, 'active')
    ON CONFLICT (tenant_id, user_id) DO NOTHING;
END
$$;
-- +goose StatementEnd

-- +goose Down
DELETE FROM users WHERE email IN (
    'superadmin@synthetix.local',
    'admin@acme.com',
    'accountant@acme.com',
    'hr@acme.com',
    'warehouse@acme.com'
);

