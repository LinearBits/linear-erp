-- Migration: erp/20261229100000_erp_saved_templates.sql
-- Company-shared and private saved record form templates (replacing
-- per-account-only storage for teams).

CREATE TABLE IF NOT EXISTS erp.saved_templates (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    surface_key text NOT NULL,
    title text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    category text DEFAULT ''::text NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    visibility text DEFAULT 'private'::text NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_by_id text NOT NULL,
    created_by_name text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT saved_templates_pkey PRIMARY KEY (id),
    CONSTRAINT saved_templates_visibility_check CHECK (visibility IN ('private', 'company')),
    CONSTRAINT saved_templates_payload_object_check CHECK (jsonb_typeof(payload) = 'object'),
    CONSTRAINT saved_templates_company_fkey FOREIGN KEY (tenant_id, company_id)
        REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS saved_templates_lookup_idx
    ON erp.saved_templates (tenant_id, company_id, surface_key, visibility)
    WHERE (deleted_at IS NULL);

ALTER TABLE erp.saved_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.saved_templates FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.saved_templates;
CREATE POLICY tenant_isolation ON erp.saved_templates
    USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid))
    WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
