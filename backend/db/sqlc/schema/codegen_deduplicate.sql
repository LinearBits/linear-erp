-- sqlc-only schema normalization (appended after migrations in sqlc.yaml).
-- Drops tables whose names singularize to the same Go struct as a canonical ERP table.
-- Runtime PostgreSQL retains these tables; sqlc queries do not reference them.

DROP TABLE IF EXISTS commerce.customer_loyalty CASCADE;
DROP TABLE IF EXISTS crm_ops.customer_loyalty CASCADE;
DROP TABLE IF EXISTS kernel.sys_admin_indices CASCADE;
DROP TABLE IF EXISTS public.customer_loyalty CASCADE;
DROP TABLE IF EXISTS public.sys_admin_indices CASCADE;

-- sqlc resolves bare names in public. The generated queries use PostgreSQL's
-- runtime search path, so only move the queried tables in the codegen catalog.
ALTER TABLE commerce.sales SET SCHEMA public;
ALTER TABLE kernel.tenants SET SCHEMA public;
