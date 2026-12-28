-- Migration: erp/20261225161557_erp_order_prepay.sql
-- A guest pays a restaurant's online order by card on the order's page. The
-- company switches it on for its payment account and says on its ordering page
-- whether guests may or must pay that way. The money is held for the order
-- until the till rings it up, and goes back through the provider when the order
-- is called off.

ALTER TABLE erp.online_payment_accounts ADD COLUMN IF NOT EXISTS pay_orders boolean DEFAULT false NOT NULL;

-- What this server asked a provider to give back of a payment, so that the
-- same refund is never asked for twice and the provider's message about it is
-- told from a refund somebody made by hand.
CREATE TABLE IF NOT EXISTS erp.online_payment_refunds (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    attempt_id text NOT NULL,
    refund_key text NOT NULL,
    amount_minor bigint NOT NULL,
    status text DEFAULT 'asked'::text NOT NULL,
    tries integer DEFAULT 0 NOT NULL,
    provider_refund_id text,
    problem text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT online_payment_refunds_pkey PRIMARY KEY (id),
    CONSTRAINT online_payment_refunds_one UNIQUE (tenant_id, company_id, refund_key),
    CONSTRAINT online_payment_refunds_amount_check CHECK ((amount_minor > 0)),
    CONSTRAINT online_payment_refunds_status_check CHECK ((status = ANY (ARRAY['asked'::text, 'done'::text]))),
    CONSTRAINT online_payment_refunds_company_fkey FOREIGN KEY (tenant_id, company_id)
        REFERENCES erp.companies(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT online_payment_refunds_attempt_fkey FOREIGN KEY (attempt_id)
        REFERENCES erp.online_payment_attempts(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS online_payment_refunds_attempt_idx
    ON erp.online_payment_refunds (attempt_id);

ALTER TABLE erp.online_payment_refunds ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.online_payment_refunds FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON erp.online_payment_refunds;
CREATE POLICY tenant_isolation ON erp.online_payment_refunds
    USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));

-- How guests pay on the ordering page: at the shop or on delivery (shop), as
-- they choose (choice), or by card on the page only (online).
ALTER TABLE erp.online_order_pages ADD COLUMN IF NOT EXISTS payment text DEFAULT 'shop'::text NOT NULL;
ALTER TABLE erp.online_order_pages DROP CONSTRAINT IF EXISTS online_order_pages_payment_check;
ALTER TABLE erp.online_order_pages ADD CONSTRAINT online_order_pages_payment_check
    CHECK ((payment = ANY (ARRAY['shop'::text, 'choice'::text, 'online'::text])));

-- An order that is paid on the page: what arrived, what the till's sale took
-- of it, what has to go back to the guest and what went back.
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS pay_online boolean DEFAULT false NOT NULL;
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS pay_review boolean DEFAULT false NOT NULL;
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS pay_expires_at timestamp with time zone;
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS paid_at timestamp with time zone;
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS paid_amount numeric(18,4) DEFAULT 0 NOT NULL;
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS sale_paid_amount numeric(18,4) DEFAULT 0 NOT NULL;
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS refund_due_amount numeric(18,4) DEFAULT 0 NOT NULL;
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS refunded_amount numeric(18,4) DEFAULT 0 NOT NULL;
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS refund_problem text DEFAULT ''::text NOT NULL;
ALTER TABLE erp.online_orders DROP CONSTRAINT IF EXISTS online_orders_prepaid_check;
ALTER TABLE erp.online_orders ADD CONSTRAINT online_orders_prepaid_check CHECK (
    ((paid_amount >= (0)::numeric) AND (sale_paid_amount >= (0)::numeric) AND (refund_due_amount >= (0)::numeric)
        AND (refunded_amount >= (0)::numeric)
        AND (((sale_paid_amount + refund_due_amount) + refunded_amount) <= paid_amount)
        AND (pay_online OR (paid_amount = (0)::numeric))));

CREATE INDEX IF NOT EXISTS online_orders_unpaid_idx
    ON erp.online_orders (created_at)
    WHERE (pay_online AND (paid_amount = (0)::numeric) AND (NOT pay_review) AND (status = 'new'::text));
CREATE INDEX IF NOT EXISTS online_orders_refund_due_idx
    ON erp.online_orders (tenant_id, company_id)
    WHERE (refund_due_amount > (0)::numeric);

-- A deposit the till's sale took: the sale's own journal takes it off what the
-- company owes, so this use has no journal and no allocation of its own.
ALTER TABLE erp.deposit_uses ADD COLUMN IF NOT EXISTS sale_id text;
ALTER TABLE erp.deposit_uses DROP CONSTRAINT IF EXISTS deposit_uses_kind_check;
ALTER TABLE erp.deposit_uses ADD CONSTRAINT deposit_uses_kind_check
    CHECK ((kind = ANY (ARRAY['applied'::text, 'refunded'::text, 'kept'::text, 'sold'::text])));
ALTER TABLE erp.deposit_uses DROP CONSTRAINT IF EXISTS deposit_uses_target_check;
ALTER TABLE erp.deposit_uses ADD CONSTRAINT deposit_uses_target_check CHECK (
    (((kind = 'applied'::text) AND (invoice_id IS NOT NULL) AND (allocation_id IS NOT NULL) AND (refund_id IS NULL) AND (account_id IS NULL) AND (sale_id IS NULL))
    OR ((kind = 'refunded'::text) AND (refund_id IS NOT NULL) AND (invoice_id IS NULL) AND (allocation_id IS NULL) AND (account_id IS NULL) AND (sale_id IS NULL))
    OR ((kind = 'kept'::text) AND (account_id IS NOT NULL) AND (btrim(COALESCE(reason, ''::text)) <> ''::text) AND (invoice_id IS NULL) AND (allocation_id IS NULL) AND (refund_id IS NULL) AND (sale_id IS NULL))
    OR ((kind = 'sold'::text) AND (sale_id IS NOT NULL) AND (invoice_id IS NULL) AND (allocation_id IS NULL) AND (refund_id IS NULL) AND (account_id IS NULL))));
