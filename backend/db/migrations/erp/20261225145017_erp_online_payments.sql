-- Migration: erp/20261225145017_erp_online_payments.sql
-- Created by `npm run new-migration -- erp erp_online_payments`

-- A company's own account with a payment provider, the payments its customers
-- start from a document's page, and the provider's messages already handled.

CREATE TABLE IF NOT EXISTS erp.online_payment_accounts (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    provider text NOT NULL,
    secret_key_sealed text DEFAULT ''::text NOT NULL,
    webhook_secret_sealed text DEFAULT ''::text NOT NULL,
    webhook_key text NOT NULL,
    key_hint text DEFAULT ''::text NOT NULL,
    live boolean DEFAULT false NOT NULL,
    pay_invoices boolean DEFAULT false NOT NULL,
    checked_at timestamp with time zone,
    webhook_seen_at timestamp with time zone,
    saved_by_id text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT online_payment_accounts_pkey PRIMARY KEY (id),
    CONSTRAINT online_payment_accounts_one UNIQUE (tenant_id, company_id),
    CONSTRAINT online_payment_accounts_webhook_key_key UNIQUE (webhook_key),
    CONSTRAINT online_payment_accounts_company_fkey FOREIGN KEY (tenant_id, company_id)
        REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE erp.online_payment_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.online_payment_accounts FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.online_payment_accounts;
CREATE POLICY tenant_isolation ON erp.online_payment_accounts
    USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));

CREATE TABLE IF NOT EXISTS erp.online_payment_attempts (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    provider text NOT NULL,
    purpose text NOT NULL,
    reference_id text NOT NULL,
    amount numeric(20,6) NOT NULL,
    amount_minor bigint NOT NULL,
    currency text NOT NULL,
    status text DEFAULT 'created'::text NOT NULL,
    provider_session_id text,
    provider_payment_id text,
    checkout_url text,
    return_url text DEFAULT ''::text NOT NULL,
    expires_at timestamp with time zone,
    paid_at timestamp with time zone,
    refunded_minor bigint DEFAULT 0 NOT NULL,
    payment_id text,
    review_reason text DEFAULT ''::text NOT NULL,
    review_note text DEFAULT ''::text NOT NULL,
    reviewed_at timestamp with time zone,
    reviewed_by_id text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT online_payment_attempts_pkey PRIMARY KEY (id),
    CONSTRAINT online_payment_attempts_amount_check CHECK (((amount > (0)::numeric) AND (amount_minor > 0))),
    CONSTRAINT online_payment_attempts_refunded_check CHECK ((refunded_minor >= 0)),
    CONSTRAINT online_payment_attempts_status_check CHECK ((status = ANY (ARRAY['created'::text, 'processing'::text, 'paid'::text, 'expired'::text, 'failed'::text, 'refunded'::text, 'needs_review'::text]))),
    CONSTRAINT online_payment_attempts_company_fkey FOREIGN KEY (tenant_id, company_id)
        REFERENCES erp.companies(tenant_id, id)
);

-- One payment at a time can be open for a document.
CREATE UNIQUE INDEX IF NOT EXISTS online_payment_attempts_open_key
    ON erp.online_payment_attempts (tenant_id, company_id, purpose, reference_id)
    WHERE (status = ANY (ARRAY['created'::text, 'processing'::text]));
CREATE INDEX IF NOT EXISTS online_payment_attempts_reference_idx
    ON erp.online_payment_attempts (tenant_id, company_id, purpose, reference_id, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS online_payment_attempts_session_key
    ON erp.online_payment_attempts (tenant_id, company_id, provider, provider_session_id)
    WHERE (provider_session_id IS NOT NULL);
CREATE INDEX IF NOT EXISTS online_payment_attempts_payment_idx
    ON erp.online_payment_attempts (tenant_id, company_id, provider, provider_payment_id)
    WHERE (provider_payment_id IS NOT NULL);
CREATE INDEX IF NOT EXISTS online_payment_attempts_review_idx
    ON erp.online_payment_attempts (tenant_id, company_id, updated_at)
    WHERE ((review_reason <> ''::text) AND (reviewed_at IS NULL));

ALTER TABLE erp.online_payment_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.online_payment_attempts FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.online_payment_attempts;
CREATE POLICY tenant_isolation ON erp.online_payment_attempts
    USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));

CREATE TABLE IF NOT EXISTS erp.online_payment_events (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    provider text NOT NULL,
    event_id text NOT NULL,
    event_type text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT online_payment_events_pkey PRIMARY KEY (id),
    CONSTRAINT online_payment_events_one UNIQUE (tenant_id, company_id, provider, event_id),
    CONSTRAINT online_payment_events_company_fkey FOREIGN KEY (tenant_id, company_id)
        REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE erp.online_payment_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.online_payment_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.online_payment_events;
CREATE POLICY tenant_isolation ON erp.online_payment_events
    USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
