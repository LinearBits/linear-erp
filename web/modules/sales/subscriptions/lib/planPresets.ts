import type { ErpFormPreset } from '@erp/kit/entity';

export const PLAN_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'starter-monthly',
    label: 'Entry plan, monthly',
    category: 'Software and services',
    description: 'The smallest plan. No trial, and each invoice counts as revenue at once.',
    values: {
      name: 'Starter',
      plan_code: 'STARTER',
      trial_days: 0,
      revenue_recognition: 'immediate',
      status: 'draft',
      display_order: 1,
      description: 'For one person or a small shop getting started.',
    },
  },
  {
    id: 'pro-monthly-trial',
    label: 'Main plan with a 14-day trial',
    category: 'Software and services',
    description: 'The plan most customers should pick. Set a monthly and a yearly price.',
    values: {
      name: 'Pro',
      plan_code: 'PRO',
      trial_days: 14,
      revenue_recognition: 'immediate',
      status: 'draft',
      display_order: 2,
      description: 'For growing teams. Try it free for 14 days.',
    },
  },
  {
    id: 'enterprise-annual',
    label: 'Top plan, paid yearly',
    category: 'Software and services',
    description: 'A yearly payment spread over the months it covers.',
    values: {
      name: 'Enterprise',
      plan_code: 'ENTERPRISE',
      trial_days: 0,
      revenue_recognition: 'deferred',
      status: 'draft',
      display_order: 3,
      description: 'For larger companies.',
    },
  },
  {
    id: 'care-plan',
    label: 'Care or maintenance plan',
    category: 'Software and services',
    description: 'Regular check-ups after a sale, spread over the period.',
    values: {
      name: 'Care plan',
      plan_code: 'CARE',
      trial_days: 0,
      revenue_recognition: 'deferred',
      status: 'draft',
      display_order: 4,
      description: 'Regular check-ups after a sale.',
    },
  },
  {
    id: 'monthly-box',
    label: 'Monthly box',
    category: 'Goods and places',
    description: 'Products sent every month, counted when billed.',
    values: {
      name: 'Monthly box',
      plan_code: 'BOX',
      trial_days: 0,
      revenue_recognition: 'immediate',
      status: 'draft',
      display_order: 1,
      description: 'A new selection every month.',
    },
  },
  {
    id: 'membership-pass',
    label: 'Gym, club or coworking pass',
    category: 'Goods and places',
    description: 'A week to try it, then paid each month.',
    values: {
      name: 'Monthly pass',
      plan_code: 'PASS',
      trial_days: 7,
      revenue_recognition: 'immediate',
      status: 'draft',
      display_order: 1,
      description: 'A pass for one month at a time.',
    },
  },
];

/** Payment terms are the customer's own: a preset would change them without saying so. */
export const SUBSCRIPTION_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'monthly-now',
    label: 'Monthly, starts next month',
    category: 'Monthly',
    description: 'First bill on the first of next month.',
    values: {
      billing_cycle: 'monthly',
      next_billing_date: '@monthStart+1m',
      email_invoices: 'company',
    },
  },
  {
    id: 'monthly-after-trial',
    label: 'Monthly, after a 14-day trial',
    category: 'Monthly',
    description: 'First bill two weeks from today.',
    values: {
      billing_cycle: 'monthly',
      next_billing_date: '@today+14d',
      email_invoices: 'company',
      description: 'After a 14-day trial.',
    },
  },
  {
    id: 'quarterly',
    label: 'Quarterly, start of next quarter',
    category: 'Longer periods',
    description: 'Billed every three months.',
    values: {
      billing_cycle: 'quarterly',
      next_billing_date: '@quarterStart+3m',
      email_invoices: 'company',
    },
  },
  {
    id: 'annual-upfront',
    label: 'Yearly, paid up front',
    category: 'Longer periods',
    description: 'One invoice a year, the first one today.',
    values: {
      billing_cycle: 'annually',
      next_billing_date: '@today',
      email_invoices: 'company',
    },
  },
];
