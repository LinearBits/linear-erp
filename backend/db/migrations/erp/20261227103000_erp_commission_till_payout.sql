-- Migration: erp/20261227103000_erp_commission_till_payout.sql
-- A commission paid in cash from an open till is a drawer movement of its own,
-- as a tip payout is. The check left it out, so the payout was refused.

ALTER TABLE erp.cash_movements
    DROP CONSTRAINT IF EXISTS cash_movements_type_check;
ALTER TABLE erp.cash_movements
    ADD CONSTRAINT cash_movements_type_check CHECK ((movement_type = ANY (ARRAY['cash_in'::text, 'drop'::text, 'pay_in'::text, 'refund'::text, 'expense'::text, 'tip_payout'::text, 'commission_payout'::text, 'overage'::text, 'shortage'::text])));
