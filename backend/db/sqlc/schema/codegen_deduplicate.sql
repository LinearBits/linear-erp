-- sqlc-only schema normalization (appended after migrations in sqlc.yaml).
-- Drops tables whose names singularize to the same Go struct as a canonical ERP table.
-- Runtime PostgreSQL retains these tables; sqlc queries do not reference them.

DROP TABLE IF EXISTS erp.customer_loyalty CASCADE;
DROP TABLE IF EXISTS erp.sys_admin_indices CASCADE;

-- sqlc resolves bare names in public. The generated queries use PostgreSQL's
-- runtime search path (erp, public), so move queried tables into public for codegen.
ALTER TABLE erp.sales SET SCHEMA public;
ALTER TABLE erp.tenants SET SCHEMA public;
