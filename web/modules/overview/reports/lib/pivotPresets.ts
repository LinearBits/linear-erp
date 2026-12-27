import type { PivotSetup } from './savedPivots';

/** A pivot that answers one common question; opening it only changes the address. */
interface PivotPreset {
  readonly id: string;
  readonly title: string;
  /** The question it answers. */
  readonly answers: string;
  readonly setup: PivotSetup;
}

const pivot = (
  id: string,
  title: string,
  answers: string,
  entity: string,
  rows: string,
  more: Partial<Omit<PivotSetup, 'entity' | 'rows'>> = {},
): PivotPreset => ({
  id,
  title,
  answers,
  // An empty part is the page's own default: a count, over 90 days, as a table.
  setup: { entity, rows, cols: '', measure: '', period: '', view: 'table', ...more },
});

export const PIVOT_PRESETS: readonly PivotPreset[] = [
  pivot(
    'sales-month-payment',
    'Sales by month and payment method',
    'Are people moving from cash to card?',
    'sales',
    'sale_date:month',
    { cols: 'payment_method', measure: 'sum:total', period: '12m', view: 'chart' },
  ),
  pivot(
    'sales-cashier',
    'Sales by cashier',
    'Who rang up the most in the last 30 days?',
    'sales',
    'cashier_name',
    { measure: 'sum:total', period: '30d' },
  ),
  pivot(
    'discounts-cashier',
    'Discounts by cashier',
    'Who gives the most money away at the till?',
    'sales',
    'cashier_name',
    { measure: 'sum:discount', period: '30d' },
  ),
  pivot(
    'average-sale-month',
    'Average sale by month',
    'Are customers spending more per visit?',
    'sales',
    'sale_date:month',
    { measure: 'avg:total', period: '12m', view: 'chart' },
  ),
  pivot(
    'returns-month-method',
    'Refunds by month and method',
    'Are refunds growing, and how are they paid back?',
    'returns',
    'created_at:month',
    { cols: 'payment_method_refunded', measure: 'sum:total', period: '12m', view: 'chart' },
  ),
  pivot(
    'quotes-outcome',
    'Quotes by month and outcome',
    'How much of what you quote turns into work?',
    'quotations',
    'created_at:month',
    { cols: 'status', measure: 'sum:total', period: '12m' },
  ),
  pivot(
    'open-balances',
    'Open balances by customer',
    'Which customers owe the most right now?',
    'invoices',
    'customer_name',
    { cols: 'invoice_type', measure: 'sum:balance_due', period: 'all' },
  ),
  pivot(
    'customers-tier',
    'Customer spend by loyalty tier',
    'Do your top tiers bring in the most?',
    'customers',
    'loyalty_tier',
    { measure: 'sum:total_purchases', period: 'all' },
  ),
  pivot(
    'stock-moves-warehouse',
    'Stock movements by warehouse',
    'What comes in and goes out of each warehouse?',
    'stock-movements',
    'movement_type',
    { cols: 'warehouse_name', measure: 'sum:quantity' },
  ),
  pivot(
    'stock-value-reason',
    'Stock changes by reason',
    'Why did stock change by hand, and what was it worth?',
    'stock-movements',
    'reason',
    { cols: 'movement_type', measure: 'sum:total_value' },
  ),
  pivot(
    'orders-stage-month',
    'Purchase orders by stage and month',
    'How much is ordered but not here yet?',
    'purchase-orders',
    'status',
    { cols: 'created_at:month', measure: 'sum:total', period: '12m' },
  ),
  pivot(
    'spending-category',
    'Spending by category and month',
    'Which costs are going up?',
    'expenses',
    'category',
    { cols: 'created_at:month', measure: 'sum:amount', period: '12m' },
  ),
  pivot(
    'money-in-out',
    'Money in and out by month',
    'Did more come in than go out?',
    'payments',
    'paid_at:month',
    { cols: 'direction', measure: 'sum:amount', period: '12m', view: 'chart' },
  ),
  pivot(
    'tickets-priority',
    'Support tickets by priority',
    'How many urgent tickets are still open?',
    'tickets',
    'priority',
    { cols: 'status' },
  ),
  pivot(
    'tickets-channel',
    'Support tickets by channel',
    'Where do customers ask for help?',
    'tickets',
    'created_at:month',
    { cols: 'channel', period: '12m', view: 'chart' },
  ),
  pivot(
    'team-jobs',
    'Team by job and contract',
    'Who works here, and on what kind of contract?',
    'employees',
    'job_title',
    { cols: 'employment_type', period: 'all' },
  ),
  pivot(
    'leave-month',
    'Leave days by month',
    'When is the team away the most?',
    'leave',
    'start_date:month',
    { cols: 'status', measure: 'sum:days', period: '12m' },
  ),
  pivot(
    'payroll-month',
    'Payroll cost by month',
    'What do salaries cost before tax?',
    'payroll-runs',
    'period_start:month',
    { measure: 'sum:total_gross', period: '12m', view: 'chart' },
  ),
];
