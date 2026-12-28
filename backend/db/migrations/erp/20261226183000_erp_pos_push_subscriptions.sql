-- Migration: erp/20261226183000_erp_pos_push_subscriptions.sql
-- Web Push subscriptions for staff to receive background alerts when new
-- online restaurant orders arrive while the till browser tab is closed.

CREATE TABLE IF NOT EXISTS erp.pos_push_subscriptions (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    user_id text NOT NULL,
    register_id text,
    endpoint text NOT NULL,
    p256dh text NOT NULL,
    auth text NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone,
    CONSTRAINT pos_push_subscriptions_pkey PRIMARY KEY (id),
    CONSTRAINT pos_push_subscriptions_unique UNIQUE (tenant_id, company_id, user_id, endpoint),
    CONSTRAINT pos_push_subscriptions_company_fkey FOREIGN KEY (tenant_id, company_id)
        REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS pos_push_subscriptions_active_idx
    ON erp.pos_push_subscriptions (tenant_id, company_id)
    WHERE (revoked_at IS NULL);

ALTER TABLE erp.pos_push_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.pos_push_subscriptions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.pos_push_subscriptions;
CREATE POLICY tenant_isolation ON erp.pos_push_subscriptions
    USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
