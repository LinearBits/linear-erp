-- Standalone cloud state persistence for custom-domain ERP modules and
-- idempotent inbound webhook event deduplication from Core Platform.

CREATE TABLE IF NOT EXISTS erp.extension_storage (
    account_id text NOT NULL,
    extension_id text NOT NULL,
    storage_key text NOT NULL,
    value jsonb DEFAULT '{}'::jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT extension_storage_pkey PRIMARY KEY (account_id, extension_id, storage_key)
);

-- Account-scoped (cross-workspace) preferences isolated per authenticated member
-- ID rather than tenant_id. Queries filter explicitly by account_id.
COMMENT ON TABLE erp.extension_storage IS
    'Account-scoped extension settings persisted on standalone ERP deployments.';

CREATE TABLE IF NOT EXISTS erp.inbound_webhook_deliveries (
    event_id text NOT NULL,
    topic text DEFAULT ''::text NOT NULL,
    processed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inbound_webhook_deliveries_pkey PRIMARY KEY (event_id)
);

CREATE INDEX IF NOT EXISTS idx_erp_inbound_webhook_deliveries_processed_at
    ON erp.inbound_webhook_deliveries (processed_at DESC);
