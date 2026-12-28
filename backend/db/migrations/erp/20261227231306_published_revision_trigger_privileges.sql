-- Migration: erp/20261227231306_published_revision_trigger_privileges.sql
-- The trigger needs the owner's privileges to call the private revision checker.
ALTER FUNCTION erp.validate_published_revision_reference()
    SECURITY DEFINER
    SET search_path TO pg_catalog, erp, pg_temp;
