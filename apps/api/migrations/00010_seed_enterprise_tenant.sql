-- +goose Up
-- Seed a sample Enterprise tenant workspace (Apex Horizon Ltd) with an active annual subscription.
-- Tenant Owner login: owner@apexhorizon.com / Password123!

-- +goose StatementBegin
DO $$
DECLARE
    v_tenant_id     UUID;
    v_plan_id       UUID;
    v_hq_id         UUID;
    v_owner_role    UUID;
    v_user_id       UUID;
    v_default_hash  TEXT := '$2b$10$VU2uFYTZHw/qWYTx2BwL5unfwCd7lN7QWlh6jV3G/luX0E9rRTMsG';
BEGIN
    PERFORM set_config('app.platform_admin', 'true', true);

    SELECT id INTO v_plan_id FROM plans WHERE code = 'enterprise' LIMIT 1;

    SELECT id INTO v_tenant_id FROM tenants WHERE slug = 'apex-horizon' LIMIT 1;
    IF v_tenant_id IS NULL THEN
        INSERT INTO tenants (
            name, slug, subdomain, brand_color, contact_email, contact_phone, address,
            plan, status, currency, enabled_modules,
            max_users, max_branches, max_employees, max_products,
            current_period_end, mrr_cents
        )
        VALUES (
            'Apex Horizon Ltd',
            'apex-horizon',
            'apex',
            '#006a4e',
            'contact@apexhorizon.com',
            '+880 1700-000000',
            'Level 12, Gulshan North C/A, Dhaka 1212',
            'enterprise',
            'active',
            'USD',
            '["accounting","hrm","inventory"]'::jsonb,
            500, 100, 5000, 50000,
            NOW() + INTERVAL '365 days',
            19900
        )
        RETURNING id INTO v_tenant_id;
    END IF;

    PERFORM set_config('app.current_tenant_id', v_tenant_id::text, true);

    -- Active annual Enterprise subscription + paid invoice + billing event
    IF v_plan_id IS NOT NULL THEN
        INSERT INTO tenant_subscriptions (tenant_id, plan_id, status, current_period_end, grace_period_days)
        VALUES (v_tenant_id, v_plan_id, 'active', NOW() + INTERVAL '365 days', 3)
        ON CONFLICT (tenant_id) DO UPDATE
            SET plan_id = EXCLUDED.plan_id,
                status = 'active',
                current_period_end = EXCLUDED.current_period_end;

        IF NOT EXISTS (
            SELECT 1 FROM subscription_invoices WHERE tenant_id = v_tenant_id AND status = 'paid'
        ) THEN
            INSERT INTO subscription_invoices (tenant_id, plan_id, amount, payment_method, status, billing_cycle, paid_at)
            VALUES (v_tenant_id, v_plan_id, 199000, 'gateway', 'paid', 'yearly', NOW());

            INSERT INTO billing_events (tenant_id, event_type, amount_cents, currency, description)
            VALUES (v_tenant_id, 'invoice_paid', 199000, 'USD', 'Enterprise Annual Subscription — Apex Horizon Ltd');
        END IF;
    END IF;

    -- Built-in roles + permissions
    INSERT INTO roles (tenant_id, name, description, is_system)
    VALUES
        (v_tenant_id, 'Owner', 'Full access to all ERP modules and tenant settings', TRUE),
        (v_tenant_id, 'Accountant', 'Manage chart of accounts and journal vouchers', TRUE),
        (v_tenant_id, 'HR Manager', 'Manage employees, attendance, and payroll', TRUE),
        (v_tenant_id, 'Warehouse Manager', 'Manage products, warehouses, and stock movements', TRUE)
    ON CONFLICT (tenant_id, name) DO NOTHING;

    INSERT INTO role_permissions (role_id, permission_id)
    SELECT r.id, p.id
    FROM roles r
    JOIN permissions p ON (
        r.name = 'Owner'
        OR (r.name = 'Accountant' AND (p.module = 'accounting' OR p.code = 'identity.users.read'))
        OR (r.name = 'HR Manager' AND (p.module = 'hrm' OR p.code = 'identity.users.read'))
        OR (r.name = 'Warehouse Manager' AND (p.module = 'inventory' OR p.code = 'identity.users.read'))
    )
    WHERE r.tenant_id = v_tenant_id
    ON CONFLICT DO NOTHING;

    SELECT id INTO v_owner_role FROM roles WHERE tenant_id = v_tenant_id AND name = 'Owner' LIMIT 1;

    -- Company branches
    INSERT INTO branches (tenant_id, code, name, address, is_headquarters)
    VALUES
        (v_tenant_id, 'HQ', 'Dhaka Headquarters', 'Gulshan North C/A, Dhaka', TRUE),
        (v_tenant_id, 'CTG', 'Chattogram Branch', 'Agrabad C/A, Chattogram', FALSE)
    ON CONFLICT (tenant_id, code) DO NOTHING;

    SELECT id INTO v_hq_id FROM branches WHERE tenant_id = v_tenant_id AND code = 'HQ' LIMIT 1;

    -- Default Chart of Accounts
    IF NOT EXISTS (SELECT 1 FROM accounts WHERE tenant_id = v_tenant_id) THEN
        INSERT INTO accounts (tenant_id, code, name, type)
        VALUES
            (v_tenant_id, '1000', 'Cash & Bank', 'asset'),
            (v_tenant_id, '1200', 'Accounts Receivable', 'asset'),
            (v_tenant_id, '1400', 'Inventory Asset', 'asset'),
            (v_tenant_id, '2000', 'Accounts Payable', 'liability'),
            (v_tenant_id, '3000', 'Owner Equity', 'equity'),
            (v_tenant_id, '4000', 'Sales Revenue', 'revenue'),
            (v_tenant_id, '5000', 'Operating Expenses', 'expense');
    END IF;

    -- Default Warehouse
    INSERT INTO warehouses (tenant_id, branch_id, code, name, location)
    VALUES (v_tenant_id, v_hq_id, 'WH-MAIN', 'Central Warehouse', 'Dhaka Headquarters')
    ON CONFLICT (tenant_id, code) DO NOTHING;

    -- Tenant Owner account
    INSERT INTO users (email, password_hash, full_name, is_platform_admin)
    VALUES ('owner@apexhorizon.com', v_default_hash, 'Tariq Mahmud', FALSE)
    ON CONFLICT (email) DO UPDATE SET full_name = EXCLUDED.full_name;

    SELECT id INTO v_user_id FROM users WHERE email = 'owner@apexhorizon.com';
    INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status)
    VALUES (v_tenant_id, v_user_id, v_owner_role, 'active')
    ON CONFLICT (tenant_id, user_id) DO NOTHING;
END
$$;
-- +goose StatementEnd

-- +goose Down
DELETE FROM users WHERE email = 'owner@apexhorizon.com';
DELETE FROM tenants WHERE slug = 'apex-horizon';

