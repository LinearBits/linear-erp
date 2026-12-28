-- Migration: erp/20261227060700_erp_rule_runs_by_record.sql
-- A company can put a rule of its own before every change of a record. Each
-- decision is kept with the record it was about, so the record's page can show
-- which rules let a change through and which refused it.

ALTER TABLE erp.logic_executions
    ADD COLUMN IF NOT EXISTS entity_type text,
    ADD COLUMN IF NOT EXISTS entity_id text;

CREATE INDEX IF NOT EXISTS idx_logic_executions_record
    ON erp.logic_executions (tenant_id, company_id, entity_type, entity_id, created_at DESC)
    WHERE entity_id IS NOT NULL;
