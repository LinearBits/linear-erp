-- Migration: erp/20261226190000_erp_payslip_paid_through.sql
-- The last day whose salary a payslip pays. A final run pays a leaver up to
-- their last day; when they are hired again, or stay longer, the month's run
-- pays the days after it. NULL on a payslip without salary, and on one written
-- before this column: a run then takes the whole period as paid.

ALTER TABLE erp.payslips ADD COLUMN IF NOT EXISTS salary_paid_through date;
