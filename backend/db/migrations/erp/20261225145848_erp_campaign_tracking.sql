-- Migration: erp/20261225145848_erp_campaign_tracking.sql
-- Created by `npm run new-migration -- erp erp_campaign_tracking`

-- A campaign counts who opened its mail and who followed its links. Campaigns
-- that exist already keep counting nothing; new ones count unless switched off.
ALTER TABLE erp.customer_campaigns
    ADD COLUMN IF NOT EXISTS track_engagement boolean DEFAULT false NOT NULL,
    ADD COLUMN IF NOT EXISTS opened_count integer DEFAULT 0 NOT NULL,
    ADD COLUMN IF NOT EXISTS clicked_count integer DEFAULT 0 NOT NULL;

ALTER TABLE erp.customer_campaigns ALTER COLUMN track_engagement SET DEFAULT true;

-- tracking_hash is the hash of the secret in the reader's own image and link
-- addresses. clicked_link_ids are the links they followed, each once.
ALTER TABLE erp.customer_campaign_people
    ADD COLUMN IF NOT EXISTS tracking_hash text,
    ADD COLUMN IF NOT EXISTS first_opened_at timestamp with time zone,
    ADD COLUMN IF NOT EXISTS last_opened_at timestamp with time zone,
    ADD COLUMN IF NOT EXISTS open_count integer DEFAULT 0 NOT NULL,
    ADD COLUMN IF NOT EXISTS first_clicked_at timestamp with time zone,
    ADD COLUMN IF NOT EXISTS last_clicked_at timestamp with time zone,
    ADD COLUMN IF NOT EXISTS click_count integer DEFAULT 0 NOT NULL,
    ADD COLUMN IF NOT EXISTS clicked_link_ids text[] DEFAULT '{}'::text[] NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS customer_campaign_people_tracking_idx
    ON erp.customer_campaign_people USING btree (tracking_hash) WHERE (tracking_hash IS NOT NULL);

-- The addresses a campaign's mail links to. A link in the mail names its row by
-- link_key, and the reader is sent to url: never to an address the request names.
CREATE TABLE IF NOT EXISTS erp.customer_campaign_links (
    id text DEFAULT (gen_random_uuid())::text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id text NOT NULL,
    campaign_id text NOT NULL,
    sort_order integer NOT NULL,
    link_key text NOT NULL,
    url text NOT NULL,
    label text DEFAULT ''::text NOT NULL,
    people_count integer DEFAULT 0 NOT NULL,
    click_count integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT customer_campaign_links_pkey PRIMARY KEY (id),
    CONSTRAINT customer_campaign_links_order_key UNIQUE (tenant_id, company_id, campaign_id, sort_order),
    CONSTRAINT customer_campaign_links_link_key UNIQUE (link_key),
    CONSTRAINT customer_campaign_links_campaign_fkey FOREIGN KEY (tenant_id, company_id, campaign_id)
        REFERENCES erp.customer_campaigns(tenant_id, company_id, id) ON DELETE CASCADE,
    CONSTRAINT customer_campaign_links_link_check CHECK ((length(link_key) >= 16)),
    CONSTRAINT customer_campaign_links_url_check CHECK ((url ~* '^https?://[^[:space:]]+$'::text))
);

ALTER TABLE erp.customer_campaign_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY erp.customer_campaign_links FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON erp.customer_campaign_links;
CREATE POLICY tenant_isolation ON erp.customer_campaign_links USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
