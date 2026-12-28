-- Migration: erp/20261227084500_erp_request_category.sql
-- What a ticket or a support case is about, in the company's own words:
-- billing, delivery, an outage. The rule that says when a request is due
-- (support.sla_policy) reads it. NULL on a request without one.

ALTER TABLE erp.tickets ADD COLUMN IF NOT EXISTS category text;
ALTER TABLE erp.support_cases ADD COLUMN IF NOT EXISTS category text;
