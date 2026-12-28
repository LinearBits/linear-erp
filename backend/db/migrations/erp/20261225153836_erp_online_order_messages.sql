-- Migration: erp/20261225153836_erp_online_order_messages.sql
-- An online order keeps the guest's email, when they gave one, and its own
-- follow link, sealed, so the messages about it can carry the link. Both are
-- emptied with the guest's other contact details.

ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS email text DEFAULT ''::text NOT NULL;
ALTER TABLE erp.online_orders ADD COLUMN IF NOT EXISTS link_token_sealed text DEFAULT ''::text NOT NULL;
