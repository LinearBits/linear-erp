-- Allow carryForward to draw a later year's leave balance negative when an
-- earlier year's balance shrinks after carry-over days were already spent.
-- used_days remains constrained to non-negative values.
ALTER TABLE erp.leave_balances
    DROP CONSTRAINT IF EXISTS leave_balances_nonnegative_check;

ALTER TABLE erp.leave_balances
    ADD CONSTRAINT leave_balances_nonnegative_check CHECK ((used_days >= (0)::numeric));
