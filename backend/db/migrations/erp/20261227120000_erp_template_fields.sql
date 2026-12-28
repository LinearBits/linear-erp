-- Migration: erp/20261227120000_erp_template_fields.sql
-- Adds template-referenced fields missing from records: webhook display name
-- and delivery_zone on sales orders and deliveries.

ALTER TABLE erp.webhooks ADD COLUMN IF NOT EXISTS name text DEFAULT ''::text NOT NULL;
ALTER TABLE erp.sales_deliveries ADD COLUMN IF NOT EXISTS delivery_zone text DEFAULT ''::text NOT NULL;
ALTER TABLE erp.sales_orders ADD COLUMN IF NOT EXISTS delivery_zone text DEFAULT ''::text NOT NULL;
