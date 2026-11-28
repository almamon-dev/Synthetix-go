-- Enable UUID generation and crypto extensions
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Create a dedicated non-superuser application role so PostgreSQL Row-Level Security (RLS)
-- is strictly enforced on all tenant-scoped queries (superusers bypass RLS by default).
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'erp_app') THEN
    CREATE ROLE erp_app LOGIN PASSWORD 'erp_app_secret';
  END IF;
END
$$;

GRANT CONNECT ON DATABASE erp_saas TO erp_app;
GRANT USAGE ON SCHEMA public TO erp_app;
ALTER DEFAULT PRIVILEGES FOR ROLE erp IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO erp_app;
ALTER DEFAULT PRIVILEGES FOR ROLE erp IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO erp_app;
