-- +goose Up
-- Enforce PostgreSQL Row-Level Security (RLS) on all tenant-scoped tables.
-- Tenant-scoped transactions set: SELECT set_config('app.current_tenant_id', $1, true);
-- User membership discovery sets: SELECT set_config('app.current_user_id', $1, true);

-- +goose StatementBegin
DO $$
DECLARE
    tbl TEXT;
    tenant_tables TEXT[] := ARRAY[
        'audit_logs',
        'accounts',
        'journal_entries',
        'journal_lines',
        'departments',
        'employees',
        'attendance_records',
        'payroll_runs',
        'payslips',
        'warehouses',
        'products',
        'stock_levels',
        'stock_movements'
    ];
BEGIN
    FOREACH tbl IN ARRAY tenant_tables LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', tbl);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', tbl);
        EXECUTE format(
            'CREATE POLICY tenant_isolation_%I ON %I USING (tenant_id = NULLIF(current_setting(''app.current_tenant_id'', true), '''')::uuid) WITH CHECK (tenant_id = NULLIF(current_setting(''app.current_tenant_id'', true), '''')::uuid)',
            tbl, tbl
        );
    END LOOP;
END
$$;
-- +goose StatementEnd

-- tenant_memberships: visible to current tenant OR to the user discovering their own workspaces
ALTER TABLE tenant_memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_memberships FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_memberships ON tenant_memberships
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        OR user_id = NULLIF(current_setting('app.current_user_id', true), '')::uuid
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
    );

-- roles: visible to current tenant OR via user's own memberships
ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE roles FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_roles ON roles
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        OR EXISTS (
            SELECT 1 FROM tenant_memberships tm
            WHERE tm.role_id = roles.id
              AND tm.user_id = NULLIF(current_setting('app.current_user_id', true), '')::uuid
        )
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
    );

-- +goose Down
DROP POLICY IF EXISTS tenant_isolation_roles ON roles;
ALTER TABLE roles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE roles DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation_tenant_memberships ON tenant_memberships;
ALTER TABLE tenant_memberships NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenant_memberships DISABLE ROW LEVEL SECURITY;

-- +goose StatementBegin
DO $$
DECLARE
    tbl TEXT;
    tenant_tables TEXT[] := ARRAY[
        'audit_logs',
        'accounts',
        'journal_entries',
        'journal_lines',
        'departments',
        'employees',
        'attendance_records',
        'payroll_runs',
        'payslips',
        'warehouses',
        'products',
        'stock_levels',
        'stock_movements'
    ];
BEGIN
    FOREACH tbl IN ARRAY tenant_tables LOOP
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation_%I ON %I', tbl, tbl);
        EXECUTE format('ALTER TABLE %I NO FORCE ROW LEVEL SECURITY', tbl);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', tbl);
    END LOOP;
END
$$;
-- +goose StatementEnd
