-- Migration: erp/20261227010000_erp_more_role_templates.sql
-- Ten more ready-made roles to start from (a returns desk, a stock counter, a
-- buyer, a recruiter and so on). New databases get them from the seed data as
-- well, under the same ids. The tables' owner is held to row security, which
-- has no rule for writing the rows every company shares, so that is set aside
-- while they are added.

ALTER TABLE ONLY erp.role_templates NO FORCE ROW LEVEL SECURITY;
INSERT INTO erp.role_templates
    (id, template_code, name, category, base_role_type, description, permissions, is_system_template, is_active)
VALUES
    ('b9ea3d21-db63-58a6-952d-2f48eecc99d4', 'returns_desk', 'Returns Desk', 'sales', 'cashier',
        'Takes returns and exchanges at the counter and keeps customer details right. Voiding a sale stays with a supervisor.',
        '{"return":{"view":true,"create":true,"edit":true},"customer":{"view":true,"edit":true}}'::jsonb, true, true),
    ('bde7ba40-01a1-5aed-ae63-1d82c8642145', 'stock_counter', 'Stock Counter', 'inventory', 'employee',
        'Counts stock and writes the numbers down. Someone else approves the count.',
        '{"stockcount":{"view":true,"create":true,"edit":true},"product":{"view":true},"productvariant":{"view":true},"stocklevel":{"view":true},"warehouse":{"view":true},"batch":{"view":true},"serialnumber":{"view":true}}'::jsonb, true, true),
    ('560df530-dc87-5d75-b201-9239fae634ab', 'receiving_clerk', 'Receiving Clerk', 'inventory', 'employee',
        'Checks deliveries in against purchase orders and records batches and serial numbers. Cannot order goods.',
        '{"goodsreceipt":{"view":true,"create":true,"edit":true},"purchaseorder":{"view":true,"receive":true},"product":{"view":true},"productvariant":{"view":true},"stocklevel":{"view":true},"vendor":{"view":true},"warehouse":{"view":true},"batch":{"view":true,"create":true},"serialnumber":{"view":true,"create":true}}'::jsonb, true, true),
    ('e140e1e9-0e60-54de-bf46-a8fc78a9d7e8', 'buyer', 'Buyer', 'purchasing', 'employee',
        'Asks suppliers for prices and writes purchase orders. Someone else approves the order and receives the goods.',
        '{"purchaserequest":{"view":true,"create":true,"edit":true},"rfq":{"view":true,"create":true,"edit":true},"vendorquotation":{"view":true,"create":true,"edit":true},"purchaseorder":{"view":true,"create":true,"edit":true},"vendor":{"view":true},"product":{"view":true},"productvariant":{"view":true},"stocklevel":{"view":true},"warehouse":{"view":true}}'::jsonb, true, true),
    ('6e7e3596-1a48-58b1-bdd6-90947ecd235c', 'accounts_payable_clerk', 'Accounts Payable Clerk', 'finance', 'employee',
        'Enters supplier bills and matches them to orders. Paying them stays with the accountant.',
        '{"invoice":{"view":true,"create":true,"edit":true},"accountspayable":{"view":true,"create":true,"edit":true},"purchaseorder":{"view":true},"payment":{"view":true},"vendor":{"view":true},"product":{"view":true},"account":{"view":true},"taxrule":{"view":true}}'::jsonb, true, true),
    ('59827810-7b66-53f8-af74-641b736f2eb8', 'collections_clerk', 'Collections Clerk', 'finance', 'employee',
        'Follows up on unpaid customer invoices. Reads payments but does not record them.',
        '{"invoice":{"view":true},"accountsreceivable":{"view":true,"edit":true},"customer":{"view":true},"payment":{"view":true},"customertransaction":{"view":true},"report":{"view":true}}'::jsonb, true, true),
    ('bc6ed84f-ad72-5216-991d-d7c1ba47c192', 'payroll_preparer', 'Payroll Preparer', 'people', 'employee',
        'Checks hours and prepares the payroll run. Someone else approves and pays it.',
        '{"payrollrun":{"view":true,"create":true},"payslip":{"view":true},"employeecompensation":{"view":true},"employee":{"view":true},"department":{"view":true},"timesheets":{"view":true},"timesheetentries":{"view":true}}'::jsonb, true, true),
    ('8f09b835-2a30-561e-8465-1ee489569732', 'recruiter', 'Recruiter', 'people', 'employee',
        'Posts job openings and moves applicants through interviews. Does not see pay.',
        '{"jobpostings":{"view":true,"create":true,"edit":true},"jobapplications":{"view":true,"create":true,"edit":true},"employee":{"view":true},"department":{"view":true}}'::jsonb, true, true),
    ('bce5c294-0572-5f42-bdb9-379012665be1', 'support_agent', 'Support Agent', 'support', 'employee',
        'Answers support tickets and looks up the orders behind them. Cannot refund or change an order.',
        '{"tickets":{"view":true,"create":true,"edit":true},"ticketcomments":{"view":true,"create":true,"edit":true},"supportcases":{"view":true,"create":true,"edit":true},"supportarticles":{"view":true},"customer":{"view":true},"product":{"view":true},"sale":{"view":true},"salesorder":{"view":true},"return":{"view":true}}'::jsonb, true, true),
    ('48831e81-cc75-5da7-b1f5-5227b8a0261c', 'external_auditor', 'External Auditor', 'finance', 'employee',
        'Reads the books, sales and the audit log, and exports reports. Cannot change any of them.',
        '{"account":{"view":true},"journalentry":{"view":true},"invoice":{"view":true},"payment":{"view":true},"sale":{"view":true},"return":{"view":true},"taxreport":{"view":true},"budget":{"view":true},"fiscalperiod":{"view":true},"report":{"view":true,"export":true},"auditlog":{"view":true,"export":true}}'::jsonb, true, true)
ON CONFLICT (id) DO NOTHING;
ALTER TABLE ONLY erp.role_templates FORCE ROW LEVEL SECURITY;
