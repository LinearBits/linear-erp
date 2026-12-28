-- Migration: erp/20261226190100_erp_workflow_wait_outputs.sql
-- A parked workflow run is rebuilt from its run history, which masks
-- credentials. The real outputs its next steps need are kept here, encrypted
-- with the company's workflow key, until the run resumes and the row goes.

ALTER TABLE erp.workflow_run_waits
    ADD COLUMN IF NOT EXISTS sealed_outputs text;
