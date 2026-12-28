-- Migration: erp/20261225144819_erp_customer_texts.sql
-- Text messages to customers: each company's own Twilio account, the queue its
-- texts leave from, how many left in a day, and the phones that said STOP,
-- kept as hashes so the list can outlast the erasure of a person's records.

CREATE TABLE IF NOT EXISTS erp.company_text_accounts (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    account_sid text NOT NULL,
    auth_token_sealed text NOT NULL,
    sender text NOT NULL,
    per_day integer DEFAULT 200 NOT NULL,
    order_texts boolean DEFAULT false NOT NULL,
    reply_key text NOT NULL,
    checked_at timestamp with time zone DEFAULT now() NOT NULL,
    problem text DEFAULT ''::text NOT NULL,
    problem_at timestamp with time zone,
    saved_by_id text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT company_text_accounts_pkey PRIMARY KEY (id),
    CONSTRAINT company_text_accounts_one UNIQUE (tenant_id, company_id),
    CONSTRAINT company_text_accounts_reply_key UNIQUE (reply_key),
    CONSTRAINT company_text_accounts_per_day_check CHECK (((per_day >= 1) AND (per_day <= 10000))),
    CONSTRAINT company_text_accounts_company_fkey FOREIGN KEY (tenant_id, company_id) REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE erp.company_text_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.company_text_accounts FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.company_text_accounts;
CREATE POLICY tenant_isolation ON erp.company_text_accounts USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));

CREATE TABLE IF NOT EXISTS erp.outbound_texts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    dedupe_key text NOT NULL,
    kind text NOT NULL,
    entity_type text DEFAULT ''::text NOT NULL,
    entity_id text DEFAULT ''::text NOT NULL,
    recipient text NOT NULL,
    body text NOT NULL,
    status text DEFAULT 'queued'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    round integer DEFAULT 0 NOT NULL,
    send_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    claimed_at timestamp with time zone,
    sent_at timestamp with time zone,
    error text DEFAULT ''::text NOT NULL,
    provider_message_id text,
    created_by_id text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT outbound_texts_pkey PRIMARY KEY (id),
    CONSTRAINT outbound_texts_dedupe_key UNIQUE (tenant_id, company_id, dedupe_key),
    CONSTRAINT outbound_texts_claim_check CHECK (((status <> 'sending'::text) OR (claimed_at IS NOT NULL))),
    CONSTRAINT outbound_texts_sent_check CHECK (((status = 'sent'::text) = (sent_at IS NOT NULL))),
    CONSTRAINT outbound_texts_status_check CHECK ((status = ANY (ARRAY['queued'::text, 'sending'::text, 'sent'::text, 'failed'::text, 'cancelled'::text]))),
    CONSTRAINT outbound_texts_company_fkey FOREIGN KEY (tenant_id, company_id) REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS outbound_texts_due_idx ON erp.outbound_texts USING btree (send_at) WHERE (status = 'queued'::text);
CREATE INDEX IF NOT EXISTS outbound_texts_sending_idx ON erp.outbound_texts USING btree (claimed_at) WHERE (status = 'sending'::text);
CREATE INDEX IF NOT EXISTS outbound_texts_settled_idx ON erp.outbound_texts USING btree (updated_at) WHERE (status = ANY (ARRAY['sent'::text, 'failed'::text, 'cancelled'::text]));
CREATE INDEX IF NOT EXISTS outbound_texts_record_idx ON erp.outbound_texts USING btree (tenant_id, company_id, entity_type, entity_id);
CREATE INDEX IF NOT EXISTS outbound_texts_recipient_idx ON erp.outbound_texts USING btree (tenant_id, company_id, recipient, created_at);

ALTER TABLE erp.outbound_texts ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.outbound_texts FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.outbound_texts;
CREATE POLICY tenant_isolation ON erp.outbound_texts USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));

CREATE TABLE IF NOT EXISTS erp.company_text_days (
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    day date NOT NULL,
    sent integer DEFAULT 0 NOT NULL,
    CONSTRAINT company_text_days_pkey PRIMARY KEY (tenant_id, company_id, day),
    CONSTRAINT company_text_days_sent_check CHECK ((sent >= 0)),
    CONSTRAINT company_text_days_company_fkey FOREIGN KEY (tenant_id, company_id) REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS company_text_days_day_idx ON erp.company_text_days USING btree (day);

ALTER TABLE erp.company_text_days ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.company_text_days FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.company_text_days;
CREATE POLICY tenant_isolation ON erp.company_text_days USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));

CREATE TABLE IF NOT EXISTS erp.text_stops (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    number_hash text NOT NULL,
    source text DEFAULT 'reply'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT text_stops_pkey PRIMARY KEY (id),
    CONSTRAINT text_stops_number_key UNIQUE (tenant_id, company_id, number_hash),
    CONSTRAINT text_stops_number_check CHECK ((number_hash ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT text_stops_source_check CHECK ((source = ANY (ARRAY['reply'::text, 'provider'::text]))),
    CONSTRAINT text_stops_company_fkey FOREIGN KEY (tenant_id, company_id) REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE erp.text_stops ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.text_stops FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.text_stops;
CREATE POLICY tenant_isolation ON erp.text_stops USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
