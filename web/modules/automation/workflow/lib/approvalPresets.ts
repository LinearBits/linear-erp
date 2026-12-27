import type { ErpFormPreset } from '@erp/kit/entity';

type BuiltInApprover = 'supervisor' | 'manager' | 'company_admin';

interface StageLimit {
  readonly hours: number;
  readonly then: BuiltInApprover;
}

/** One stage any one holder of `role` decides; past the limit, `then` may decide it too. */
function stage(name: string, role: BuiltInApprover, limit?: StageLimit) {
  return {
    name,
    approver: { type: 'role', role },
    required_approvals: 1,
    ...(limit ? { sla_hours: limit.hours, escalate_to: { type: 'role', role: limit.then } } : {}),
  };
}

/**
 * Ready approval chains, at least one for every kind of record a chain can
 * route. Amounts are round numbers to adjust; the chain only starts routing
 * once the person saves it.
 */
export const APPROVAL_CHAIN_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'po-everyday',
    label: 'Everyday purchase orders',
    category: 'Purchasing',
    description: 'Up to 1,000. A supervisor decides, so small orders do not wait.',
    values: {
      name: 'Purchase orders up to 1,000',
      record_type: 'purchase_order',
      max_amount: 1000,
      is_active: true,
      stages: [stage('Supervisor approval', 'supervisor', { hours: 24, then: 'manager' })],
    },
  },
  {
    id: 'po-over-10k',
    label: 'Large purchase orders',
    category: 'Purchasing',
    description: 'From 10,000. A manager reviews, then a company admin signs off.',
    values: {
      name: 'Purchase orders from 10,000',
      record_type: 'purchase_order',
      min_amount: 10000,
      is_active: true,
      stages: [
        stage('Manager review', 'manager'),
        stage('Company admin sign-off', 'company_admin'),
      ],
    },
  },
  {
    id: 'supplier-bills',
    label: 'Supplier bills before they are issued',
    category: 'Purchasing',
    description: 'From 5,000. A manager checks the bill against the order and the delivery.',
    values: {
      name: 'Supplier bills from 5,000',
      record_type: 'supplier_bill',
      min_amount: 5000,
      is_active: true,
      stages: [
        stage('Match to the order and delivery', 'manager', { hours: 48, then: 'company_admin' }),
      ],
    },
  },
  {
    id: 'supplier-payments',
    label: 'Money going out to suppliers',
    category: 'Money',
    description: 'Every supplier payment. A manager checks it and a company admin releases it.',
    values: {
      name: 'Supplier payments and refunds',
      record_type: 'supplier_payment',
      is_active: true,
      stages: [
        stage('Check the bill and bank details', 'manager'),
        stage('Release the payment', 'company_admin'),
      ],
    },
  },
  {
    id: 'expenses-over-1k',
    label: 'Large expenses',
    category: 'Money',
    description: 'From 1,000. A supervisor checks the receipts, then a manager approves.',
    values: {
      name: 'Expenses from 1,000',
      record_type: 'expense',
      min_amount: 1000,
      is_active: true,
      stages: [stage('Check the receipts', 'supervisor'), stage('Manager approval', 'manager')],
    },
  },
  {
    id: 'customer-refunds',
    label: 'Customer refunds',
    category: 'Money',
    description: 'From 200. A manager decides within a day, so the customer is not left waiting.',
    values: {
      name: 'Customer refunds from 200',
      record_type: 'customer_refund',
      min_amount: 200,
      is_active: true,
      stages: [stage('Manager approval', 'manager', { hours: 24, then: 'company_admin' })],
    },
  },
  {
    id: 'manual-journals',
    label: 'Manual journals',
    category: 'Money',
    description: 'Every manual journal gets a second pair of eyes before it is posted.',
    values: {
      name: 'Manual journal review',
      record_type: 'journal_entry',
      is_active: true,
      stages: [stage('Second person review', 'manager')],
    },
  },
  {
    id: 'budgets',
    label: 'Budgets',
    category: 'Money',
    description: 'A manager reviews the numbers, then a company admin approves the budget.',
    values: {
      name: 'Budget approval',
      record_type: 'budget',
      is_active: true,
      stages: [stage('Manager review', 'manager'), stage('Final approval', 'company_admin')],
    },
  },
  {
    id: 'leave-requests',
    label: 'Short leave',
    category: 'People',
    description: 'Up to 5 days. A supervisor decides within two days.',
    values: {
      name: 'Leave up to 5 days',
      record_type: 'leave_request',
      max_amount: 5,
      is_active: true,
      stages: [stage('Supervisor approval', 'supervisor', { hours: 48, then: 'manager' })],
    },
  },
  {
    id: 'long-leave',
    label: 'Long leave',
    category: 'People',
    description: 'More than 5 days. The supervisor plans cover before a manager approves.',
    values: {
      name: 'Leave over 5 days',
      record_type: 'leave_request',
      min_amount: 5.01,
      is_active: true,
      stages: [
        stage('Cover is arranged', 'supervisor', { hours: 48, then: 'manager' }),
        stage('Manager approval', 'manager'),
      ],
    },
  },
  {
    id: 'timesheets',
    label: 'Timesheets with long hours',
    category: 'People',
    description: 'From 48 hours in one timesheet. A manager confirms the overtime.',
    values: {
      name: 'Timesheets from 48 hours',
      record_type: 'timesheet',
      min_amount: 48,
      is_active: true,
      stages: [stage('Confirm the overtime', 'manager')],
    },
  },
  {
    id: 'payroll-runs',
    label: 'Payroll runs',
    category: 'People',
    description: 'A manager checks the figures and a company admin signs off before payday.',
    values: {
      name: 'Payroll run sign-off',
      record_type: 'payroll_run',
      is_active: true,
      stages: [
        stage('Check the figures', 'manager', { hours: 24, then: 'company_admin' }),
        stage('Final sign-off', 'company_admin'),
      ],
    },
  },
  {
    id: 'stock-counts',
    label: 'Stock counts that do not match',
    category: 'Stock',
    description: 'A difference worth 500 or more. A manager asks for a recount or accepts it.',
    values: {
      name: 'Stock count differences from 500',
      record_type: 'stock_count',
      min_amount: 500,
      is_active: true,
      stages: [stage('Accept or recount', 'manager')],
    },
  },
  {
    id: 'stock-adjustments',
    label: 'Stock adjustments and write-offs',
    category: 'Stock',
    description: 'From 250 at cost. A supervisor checks the stock, then a manager approves.',
    values: {
      name: 'Stock adjustments from 250',
      record_type: 'stock_adjustment',
      min_amount: 250,
      is_active: true,
      stages: [stage('Check the stock', 'supervisor'), stage('Manager approval', 'manager')],
    },
  },
  {
    id: 'sales-orders',
    label: 'Large sales orders',
    category: 'Sales',
    description: 'From 10,000. A manager checks price, stock and credit before it is confirmed.',
    values: {
      name: 'Sales orders from 10,000',
      record_type: 'sales_order',
      min_amount: 10000,
      is_active: true,
      stages: [
        stage('Check price, stock and credit', 'manager', { hours: 8, then: 'company_admin' }),
      ],
    },
  },
  {
    id: 'credit-limits',
    label: 'Customer credit limits',
    category: 'Sales',
    description: 'From 5,000. A manager reviews how they pay, then a company admin approves.',
    values: {
      name: 'Credit limits from 5,000',
      record_type: 'customer_credit_limit',
      min_amount: 5000,
      is_active: true,
      stages: [
        stage('Review payment history', 'manager'),
        stage('Approve the limit', 'company_admin'),
      ],
    },
  },
];
