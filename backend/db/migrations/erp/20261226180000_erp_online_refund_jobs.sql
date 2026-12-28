-- Migration: erp/20261226180000_erp_online_refund_jobs.sql
-- Durable outbox queue for card refunds requested inside database transactions
-- (for example, POS returns of prepaid online orders). A background sweep and
-- manual retry execute onlinepay.Service.Refund outside any DB transaction.

CREATE TABLE IF NOT EXISTS erp.online_payment_refund_jobs (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    purpose text NOT NULL,
    reference_id text NOT NULL,
    sale_id text,
    return_id text,
    amount numeric(20,6) NOT NULL,
    currency text NOT NULL,
    refund_key text NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    provider_refund_id text DEFAULT ''::text NOT NULL,
    problem text DEFAULT ''::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT online_payment_refund_jobs_pkey PRIMARY KEY (id),
    CONSTRAINT online_payment_refund_jobs_key UNIQUE (tenant_id, company_id, refund_key),
    CONSTRAINT online_payment_refund_jobs_amount_check CHECK ((amount > (0)::numeric)),
    CONSTRAINT online_payment_refund_jobs_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'done'::text, 'failed'::text]))),
    CONSTRAINT online_payment_refund_jobs_company_fkey FOREIGN KEY (tenant_id, company_id)
        REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS online_payment_refund_jobs_due_idx
    ON erp.online_payment_refund_jobs (status, updated_at)
    WHERE (status <> 'done'::text);

ALTER TABLE erp.online_payment_refund_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.online_payment_refund_jobs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.online_payment_refund_jobs;
CREATE POLICY tenant_isolation ON erp.online_payment_refund_jobs
    USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
