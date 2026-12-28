-- Migration: erp/20261226141101_erp_revoke_public_definer_helpers.sql
-- Revoke default PUBLIC EXECUTE from internal SECURITY DEFINER ERP helpers so
-- read-only roles (e.g. linear_backup_reader) cannot probe cross-tenant state
-- or take FOR SHARE locks on erp.code_revisions.

REVOKE EXECUTE ON FUNCTION erp.check_published_revision_reference(text, jsonb) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION erp.workspace_is_being_erased(uuid) FROM PUBLIC;
