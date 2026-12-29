-- Migration: erp/20261229110000_erp_host_sign_in_after.sql
ALTER TABLE erp.workspace_members ADD COLUMN IF NOT EXISTS host_sign_in_after timestamptz;
