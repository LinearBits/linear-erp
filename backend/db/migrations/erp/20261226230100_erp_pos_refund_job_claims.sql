-- Migration: erp/20261226230100_erp_pos_refund_job_claims.sql
-- A queued card refund is claimed before the payment service is asked, so that
-- two servers, or a server and a person, never run it at once, and one that
-- staff gave back by hand is ended for good. due_at is when the job is next
-- taken up by itself: for a running one the end of its claim, and empty once it
-- is over or was tried often enough.

ALTER TABLE erp.online_payment_refund_jobs
    ADD COLUMN IF NOT EXISTS due_at timestamp with time zone DEFAULT now();

ALTER TABLE erp.online_payment_refund_jobs
    DROP CONSTRAINT IF EXISTS online_payment_refund_jobs_status_check;
ALTER TABLE erp.online_payment_refund_jobs
    ADD CONSTRAINT online_payment_refund_jobs_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'running'::text, 'done'::text, 'failed'::text, 'cancelled'::text])));

DROP INDEX IF EXISTS erp.online_payment_refund_jobs_due_idx;
CREATE INDEX IF NOT EXISTS online_payment_refund_jobs_due_at_idx
    ON erp.online_payment_refund_jobs (due_at)
    WHERE (status = ANY (ARRAY['pending'::text, 'running'::text, 'failed'::text]));

-- Until now a return's refund could be marked as given back by hand while its
-- card refund stayed in the queue: that one is over, or the customer would be
-- paid twice. A card refund that was made never reached the return's payment;
-- taking it up again records it, and the payment service is not asked a second
-- time. The tables' owner is held to row security as well, so that is set aside
-- for these two changes.
ALTER TABLE ONLY erp.online_payment_refund_jobs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.payments NO FORCE ROW LEVEL SECURITY;
UPDATE erp.online_payment_refund_jobs j
    SET status = CASE WHEN j.provider_refund_id <> ''::text THEN 'done'::text ELSE 'cancelled'::text END,
        due_at = NULL, updated_at = now()
    WHERE j.status = ANY (ARRAY['pending'::text, 'failed'::text]) AND j.return_id IS NOT NULL
        AND EXISTS (SELECT 1 FROM erp.payments p
            WHERE p.tenant_id = j.tenant_id AND p.company_id = j.company_id
                AND p.reference_type = 'sale'::text AND p.reference_id = j.sale_id
                AND p.payment_method = 'prepaid_order'::text AND p.refund_status = 'manual'::text
                AND p.raw_payload ->> 'return_id'::text = j.return_id);
UPDATE erp.online_payment_refund_jobs j
    SET status = 'failed'::text, attempts = 0, due_at = now()
    WHERE j.status = 'done'::text AND j.return_id IS NOT NULL
        AND EXISTS (SELECT 1 FROM erp.payments p
            WHERE p.tenant_id = j.tenant_id AND p.company_id = j.company_id
                AND p.reference_type = 'sale'::text AND p.reference_id = j.sale_id
                AND p.payment_method = 'prepaid_order'::text AND p.status = 'pending'::text
                AND p.raw_payload ->> 'return_id'::text = j.return_id);
ALTER TABLE ONLY erp.payments FORCE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.online_payment_refund_jobs FORCE ROW LEVEL SECURITY;

CREATE INDEX IF NOT EXISTS online_payment_refund_jobs_return_idx
    ON erp.online_payment_refund_jobs (tenant_id, company_id, return_id)
    WHERE (return_id IS NOT NULL);
