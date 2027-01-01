-- Seed default ERP platform plans (including full-featured trial so workspace
-- admins can activate optional modules during onboarding/trial, plus starter,
-- growth, and enterprise tiers) and remove workspace billing read access from
-- non-owner manager role templates.

INSERT INTO erp.platform_plans (
    code,
    name,
    description,
    currency,
    price_monthly_cents,
    price_yearly_cents,
    stripe_price_monthly,
    stripe_price_yearly,
    included_modules,
    is_active,
    display_order,
    people_limit,
    company_limit,
    till_limit
) VALUES
(
    'trial',
    'Trial',
    'Full-featured trial with all optional apps available to activate.',
    'usd',
    0,
    0,
    NULL,
    NULL,
    '["assets","b2b","benefits","bookings","budgeting","collaboration","commissions","events","forecasting","giftcards","knowledge_management","loyalty","memberships","payroll","performance","promotions","recruitment","reservations","rma","scheduling","subscriptions","support","ticketing","tickets","timesheets","tips","training"]'::jsonb,
    true,
    0,
    25,
    3,
    5
),
(
    'starter',
    'Starter',
    'Core retail, cafe, or service operations for a single location.',
    'usd',
    2900,
    29000,
    NULL,
    NULL,
    '["bookings","collaboration","giftcards","knowledge_management","loyalty","payroll","promotions","reservations","scheduling","support","timesheets","tips"]'::jsonb,
    true,
    1,
    10,
    1,
    2
),
(
    'growth',
    'Growth',
    'Multi-location commerce, B2B wholesale, HR, and recurring billing.',
    'usd',
    7900,
    79000,
    NULL,
    NULL,
    '["assets","b2b","bookings","budgeting","collaboration","commissions","events","giftcards","knowledge_management","loyalty","memberships","payroll","promotions","recruitment","reservations","rma","scheduling","subscriptions","support","ticketing","tickets","timesheets","tips","training"]'::jsonb,
    true,
    2,
    50,
    5,
    10
),
(
    'enterprise',
    'Enterprise',
    'Unlimited locations, people, and registers with every ERP module.',
    'usd',
    19900,
    199000,
    NULL,
    NULL,
    '["assets","b2b","benefits","bookings","budgeting","collaboration","commissions","events","forecasting","giftcards","knowledge_management","loyalty","memberships","payroll","performance","promotions","recruitment","reservations","rma","scheduling","subscriptions","support","ticketing","tickets","timesheets","tips","training"]'::jsonb,
    true,
    3,
    NULL,
    NULL,
    NULL
)
ON CONFLICT (code) DO NOTHING;

UPDATE erp.role_templates
   SET permissions = permissions - 'billing',
       updated_at = NOW()
 WHERE is_system_template = true
   AND template_code IN ('sales_manager', 'inventory_manager', 'store_manager')
   AND permissions ? 'billing';
