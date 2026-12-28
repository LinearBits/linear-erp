CREATE TABLE IF NOT EXISTS erp.stripe_webhook_events (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    event_id text NOT NULL,
    source text DEFAULT 'erp'::text NOT NULL,
    tenant_id uuid DEFAULT erp.system_tenant_id() NOT NULL,
    event_type text DEFAULT ''::text NOT NULL,
    api_version text,
    processed boolean DEFAULT false NOT NULL,
    received_at timestamp with time zone DEFAULT now() NOT NULL,
    processed_at timestamp with time zone DEFAULT now(),
    payload jsonb DEFAULT '{}'::jsonb,
    status text,
    error text,
    claim_token text,
    dismissed_at timestamp with time zone,
    dismissed_by uuid,
    CONSTRAINT erp_stripe_webhook_events_pkey PRIMARY KEY (event_id),
    CONSTRAINT erp_stripe_webhook_events_source_check CHECK ((source = 'erp'::text))
);

ALTER TABLE ONLY erp.stripe_webhook_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.stripe_webhook_events FORCE ROW LEVEL SECURITY;

CREATE INDEX IF NOT EXISTS idx_erp_stripe_webhook_events_backlog
    ON erp.stripe_webhook_events USING btree (processed_at DESC)
    WHERE ((status = ANY (ARRAY['processing'::text, 'failed'::text])) AND (dismissed_at IS NULL));
CREATE INDEX IF NOT EXISTS idx_erp_stripe_webhook_events_failed
    ON erp.stripe_webhook_events USING btree (processed_at DESC)
    WHERE ((status = 'failed'::text) AND (dismissed_at IS NULL));
CREATE INDEX IF NOT EXISTS idx_erp_stripe_webhook_events_processed_id
    ON erp.stripe_webhook_events USING btree (processed_at DESC NULLS LAST, event_id DESC);
CREATE INDEX IF NOT EXISTS idx_erp_stripe_webhook_events_tenant
    ON erp.stripe_webhook_events USING btree (tenant_id, received_at DESC);

DROP POLICY IF EXISTS tenant_isolation ON erp.stripe_webhook_events;
CREATE POLICY tenant_isolation ON erp.stripe_webhook_events
    USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));


DO $$
BEGIN
  IF to_regclass('billing.stripe_webhook_events') IS NOT NULL THEN
    INSERT INTO erp.stripe_webhook_events
      (id, event_id, source, tenant_id, event_type, api_version, processed, received_at,
       processed_at, payload, status, error, claim_token, dismissed_at, dismissed_by)
    SELECT id, event_id, source, tenant_id, event_type, api_version, processed, received_at,
           processed_at, payload, status, error, claim_token, dismissed_at, dismissed_by
    FROM billing.stripe_webhook_events
    WHERE source = 'erp'
    ON CONFLICT (event_id) DO NOTHING;
  END IF;
END $$;
