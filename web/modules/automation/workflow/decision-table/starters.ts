import type { ConditionOp, DecisionCellCondition, DecisionTableDoc, HitPolicy } from './model';

/** Ready decision tables to start from, each with a scenario that shows it working. */
export interface DecisionTableStarter {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly category: StarterCategory;
  readonly sampleInput: Readonly<Record<string, unknown>>;
  readonly doc: DecisionTableDoc;
}

type StarterCategory = 'sales' | 'finance' | 'stock' | 'people' | 'support';

export const STARTER_CATEGORIES: readonly {
  readonly id: StarterCategory;
  readonly label: string;
}[] = [
  { id: 'sales', label: 'Sales' },
  { id: 'finance', label: 'Finance' },
  { id: 'stock', label: 'Stock and suppliers' },
  { id: 'people', label: 'People' },
  { id: 'support', label: 'Support' },
];

const CONDITION = /^(==|!=|>=|<=|>|<|in|contains) (.+)$/;

/** `>= 500`, `== opened`, `in rent, salaries`; an empty cell takes anything. */
function condition(cell: string): DecisionCellCondition {
  const [, op, value] = CONDITION.exec(cell) ?? [];
  return op && value ? { op: op as ConditionOp, value } : { op: 'any', value: '' };
}

type Row = readonly [description: string, when: readonly string[], then: readonly string[]];

function table(
  inputs: readonly string[],
  outputs: readonly string[],
  rows: readonly Row[],
  hitPolicy: HitPolicy = 'first',
): DecisionTableDoc {
  return {
    hitPolicy,
    inputs,
    outputs,
    rules: rows.map(([description, when, then], index) => ({
      id: `r${index + 1}`,
      description,
      when: Object.fromEntries(inputs.map((name, i) => [name, condition(when[i] ?? '')])),
      then: Object.fromEntries(outputs.map((name, i) => [name, then[i] ?? ''])),
    })),
  };
}
export const DECISION_TABLE_STARTERS: readonly DecisionTableStarter[] = [
  {
    id: 'volume-discount',
    name: 'Volume discount tiers',
    description: 'A bigger discount for a bigger order, by amount and quantity.',
    category: 'sales',
    sampleInput: { amount: 600, quantity: 12 },
    doc: table(
      ['amount', 'quantity'],
      ['discount_percent', 'tier_label'],
      [
        ['Wholesale tier', ['>= 1000', '>= 20'], ['15', 'Wholesale']],
        ['Bulk tier', ['>= 500', ''], ['10', 'Bulk']],
        ['Standard tier', ['>= 100', ''], ['5', 'Standard']],
        ['Default', ['', ''], ['0', 'Base']],
      ],
    ),
  },
  {
    id: 'approval-routing',
    name: 'Purchase approval routing',
    description: 'Sends expenses and purchase orders to the right approver.',
    category: 'finance',
    sampleInput: { amount: 4500, department: 'engineering' },
    doc: table(
      ['amount', 'department'],
      ['approver_role', 'auto_approve'],
      [
        ['Executive threshold', ['>= 10000', ''], ['finance_director', 'false']],
        ['Manager threshold', ['>= 1000', ''], ['manager', 'false']],
        ['Auto-approve small spend', ['< 1000', ''], ['none', 'true']],
      ],
    ),
  },
  {
    id: 'return-restocking',
    name: 'Return restocking fee',
    description: 'Says whether a return is allowed and what it costs, by age and condition.',
    category: 'sales',
    sampleInput: { sale_age_days: 18, condition: 'opened' },
    doc: table(
      ['sale_age_days', 'condition'],
      ['allowed', 'restocking_fee_pct'],
      [
        ['Outside 30-day window', ['> 30', ''], ['false', '0']],
        ['Opened box fee', ['<= 30', '== opened'], ['true', '10']],
        ['Unopened full refund', ['<= 30', ''], ['true', '0']],
      ],
    ),
  },
  {
    id: 'delivery-fee',
    name: 'Delivery fee by distance',
    description: 'Free delivery for large orders near you, a fee that grows with distance.',
    category: 'sales',
    sampleInput: { order_total: 180, distance_km: 7 },
    doc: table(
      ['order_total', 'distance_km'],
      ['delivery_fee', 'promise'],
      [
        ['Too far', ['', '> 40'], ['null', 'Pickup only']],
        ['Free for large orders', ['>= 300', '<= 15'], ['0', 'Same day']],
        ['Nearby', ['', '<= 5'], ['10', 'Same day']],
        ['In the city', ['', '<= 15'], ['20', 'Next day']],
        ['Outside the city', ['', ''], ['45', 'Within 3 days']],
      ],
    ),
  },
  {
    id: 'order-checks',
    name: 'Checks before an order ships',
    description: 'Lists every check an order needs. All the rows that match apply.',
    category: 'sales',
    sampleInput: { order_total: 7200, first_order: true, discount_percent: 5 },
    doc: table(
      ['order_total', 'first_order', 'discount_percent'],
      ['check', 'who'],
      [
        ['Large order', ['>= 5000', '', ''], ['Ask for a deposit', 'company_admin']],
        ['New customer', ['', '== true', ''], ['Call to confirm the address', 'supervisor']],
        ['Deep discount', ['', '', '>= 20'], ['Confirm the discount', 'manager']],
      ],
      'collect',
    ),
  },
  {
    id: 'lead-routing',
    name: 'New enquiry routing',
    description: 'Picks the team for a new enquiry and how fast it must be answered.',
    category: 'sales',
    sampleInput: { expected_value: 12000, source: 'website' },
    doc: table(
      ['expected_value', 'source'],
      ['team', 'reply_within_hours'],
      [
        ['Large deal', ['>= 10000', ''], ['Key accounts', '2']],
        ['Referred by a customer', ['', '== referral'], ['Sales', '4']],
        [
          'From the website or social media',
          ['', 'in website, instagram, facebook'],
          ['Sales', '8'],
        ],
        ['Everything else', ['', ''], ['Sales', '24']],
      ],
    ),
  },
  {
    id: 'loyalty-points',
    name: 'Loyalty points per order',
    description: 'More points for higher tiers, and a bonus on large orders.',
    category: 'sales',
    sampleInput: { tier: 'gold', order_total: 650 },
    doc: table(
      ['tier', 'order_total'],
      ['points_multiplier', 'bonus_points'],
      [
        ['Gold, large order', ['== gold', '>= 500'], ['3', '200']],
        ['Gold', ['== gold', ''], ['3', '0']],
        ['Silver, large order', ['== silver', '>= 500'], ['2', '100']],
        ['Silver', ['== silver', ''], ['2', '0']],
        ['Everyone else', ['', ''], ['1', '0']],
      ],
    ),
  },
  {
    id: 'commission-tiers',
    name: 'Sales commission tiers',
    description: 'The commission percent for a month, by how much of the target was sold.',
    category: 'people',
    sampleInput: { target_percent: 108 },
    doc: table(
      ['target_percent'],
      ['commission_percent', 'level'],
      [
        ['Well over target', ['>= 120'], ['6', 'Outstanding']],
        ['Target reached', ['>= 100'], ['4', 'On target']],
        ['Close to target', ['>= 80'], ['2', 'Almost there']],
        ['Below target', [''], ['0', 'Below target']],
      ],
    ),
  },
  {
    id: 'leave-routing',
    name: 'Leave request routing',
    description: 'Who decides on a leave request, and whether cover must be arranged first.',
    category: 'people',
    sampleInput: { days: 6, notice_days: 10 },
    doc: table(
      ['days', 'notice_days'],
      ['approver_role', 'arrange_cover'],
      [
        ['Long leave', ['> 10', ''], ['company_admin', 'true']],
        ['Several days at short notice', ['> 3', '< 7'], ['company_admin', 'true']],
        ['Several days', ['> 3', ''], ['manager', 'true']],
        ['A few days', ['', ''], ['supervisor', 'false']],
      ],
    ),
  },
  {
    id: 'credit-sale',
    name: 'Credit sale decision',
    description: 'Whether to sell on credit, by how much credit is used and how late they pay.',
    category: 'finance',
    sampleInput: { credit_used_percent: 85, days_overdue: 0 },
    doc: table(
      ['credit_used_percent', 'days_overdue'],
      ['decision', 'reason'],
      [
        ['Very late', ['', '> 30'], ['stop', 'An invoice is more than 30 days late']],
        ['Over the limit', ['> 100', ''], ['ask', 'The order goes over the credit limit']],
        ['A little late', ['', '> 0'], ['ask', 'An invoice is late']],
        ['Close to the limit', ['>= 80', ''], ['allow', 'Remind them of the limit']],
        ['Good standing', ['', ''], ['allow', 'No open problem']],
      ],
    ),
  },
  {
    id: 'late-payment-steps',
    name: 'Late payment steps',
    description: 'The next step for an overdue invoice, by how late and how large it is.',
    category: 'finance',
    sampleInput: { days_overdue: 16, balance_due: 900 },
    doc: table(
      ['days_overdue', 'balance_due'],
      ['next_step', 'who'],
      [
        ['Very late and large', ['> 60', '>= 5000'], ['Agree a payment plan', 'company_admin']],
        ['Very late', ['> 60', ''], ['Stop credit sales', 'manager']],
        ['Late', ['> 14', ''], ['Call the customer', 'supervisor']],
        ['A few days late', ['> 0', ''], ['Send a reminder', 'supervisor']],
        ['Not due yet', ['', ''], ['Wait', 'nobody']],
      ],
    ),
  },
  {
    id: 'expense-policy',
    name: 'Expense policy',
    description: 'What an expense needs before it is paid back, by category and amount.',
    category: 'finance',
    sampleInput: { category: 'travel', amount: 320 },
    doc: table(
      ['category', 'amount'],
      ['needs_receipt', 'approver_role'],
      [
        ['Large, any category', ['', '>= 1000'], ['true', 'company_admin']],
        ['Travel and meals', ['in travel, meals', '>= 50'], ['true', 'manager']],
        ['Small purchases', ['', '< 50'], ['false', 'supervisor']],
        ['Everything else', ['', ''], ['true', 'supervisor']],
      ],
    ),
  },
  {
    id: 'till-difference',
    name: 'Till cash difference',
    description: 'What to do when the counted cash does not match, by the size of the gap.',
    category: 'finance',
    sampleInput: { difference_without_sign: 35 },
    doc: table(
      ['difference_without_sign'],
      ['action', 'recount'],
      [
        ['Large gap', ['>= 100'], ['Tell the company admin today', 'true']],
        ['Noticeable gap', ['>= 20'], ['Ask the cashier to explain it', 'true']],
        ['Small change', ['> 0'], ['Write it down', 'false']],
        ['No gap', [''], ['Close the session', 'false']],
      ],
    ),
  },
  {
    id: 'reorder-urgency',
    name: 'Reorder urgency',
    description: 'How soon to buy a product again, by the days of stock left and its sales.',
    category: 'stock',
    sampleInput: { days_of_stock_left: 6, sales_rank: 'A' },
    doc: table(
      ['days_of_stock_left', 'sales_rank'],
      ['urgency', 'action'],
      [
        ['Out of stock best seller', ['<= 0', '== A'], ['urgent', 'Buy from the fastest supplier']],
        ['Out of stock', ['<= 0', ''], ['high', 'Order today']],
        ['Best seller running low', ['<= 14', '== A'], ['high', 'Order today']],
        ['Running low', ['<= 7', ''], ['normal', 'Add to the next order']],
        ['Enough stock', ['', ''], ['none', 'Do nothing']],
      ],
    ),
  },
  {
    id: 'slow-stock-markdown',
    name: 'Markdown for slow stock',
    description: 'How far to cut the price of a product that sits on the shelf.',
    category: 'stock',
    sampleInput: { days_without_sale: 95, margin_percent: 40 },
    doc: table(
      ['days_without_sale', 'margin_percent'],
      ['markdown_percent', 'note'],
      [
        ['Thin margin', ['', '< 10'], ['0', 'Bundle it instead']],
        ['Half a year', ['>= 180', ''], ['50', 'Clear it']],
        ['Three months', ['>= 90', ''], ['25', 'Move it to the front']],
        ['Two months', ['>= 60', ''], ['10', 'Put it in the newsletter']],
        ['Still selling', ['', ''], ['0', 'Leave the price']],
      ],
    ),
  },
  {
    id: 'supplier-grade',
    name: 'Supplier grade',
    description: 'Grades a supplier by deliveries on time and items that arrive faulty.',
    category: 'stock',
    sampleInput: { on_time_percent: 91, faulty_percent: 1.5 },
    doc: table(
      ['on_time_percent', 'faulty_percent'],
      ['grade', 'action'],
      [
        ['Too many faults', ['', '> 5'], ['C', 'Find a second supplier']],
        ['Reliable', ['>= 95', '<= 1'], ['A', 'Offer a longer contract']],
        ['Good enough', ['>= 85', ''], ['B', 'Review again next quarter']],
        ['Often late', ['', ''], ['C', 'Agree new delivery dates']],
      ],
    ),
  },
  {
    id: 'ticket-priority',
    name: 'Support ticket priority',
    description: 'Sets the priority and the reply time from the topic and the customer.',
    category: 'support',
    sampleInput: { topic: 'payment', customer_tier: 'silver' },
    doc: table(
      ['topic', 'customer_tier'],
      ['priority', 'reply_within_hours'],
      [
        ['Cannot pay or cannot work', ['in payment, outage', ''], ['urgent', '1']],
        ['Best customers', ['', '== gold'], ['high', '4']],
        ['Late or missing order', ['== delivery', ''], ['high', '8']],
        ['Questions', ['', ''], ['normal', '24']],
      ],
    ),
  },
  {
    id: 'warranty-check',
    name: 'Warranty check',
    description: 'Whether a repair is covered, by the product’s age and what went wrong.',
    category: 'support',
    sampleInput: { months_since_sale: 9, damage: 'fault' },
    doc: table(
      ['months_since_sale', 'damage'],
      ['covered', 'next_step'],
      [
        ['Dropped or wet', ['', 'in dropped, water'], ['false', 'Offer a paid repair']],
        ['New product', ['<= 1', ''], ['true', 'Replace it']],
        ['Within a year', ['<= 12', ''], ['true', 'Repair it free of charge']],
        ['Out of warranty', ['', ''], ['false', 'Offer a paid repair']],
      ],
    ),
  },
  {
    id: 'credit-note-approval',
    name: 'Credit note approval',
    description:
      'Decides whether a customer credit note needs a supervisor, by amount and invoice age.',
    category: 'finance',
    sampleInput: { credit_amount: 750, days_since_invoice: 45 },
    doc: table(
      ['credit_amount', 'days_since_invoice'],
      ['allowed', 'requires_approval'],
      [
        ['Too old', ['', '> 90'], ['false', 'true']],
        ['Large credit', ['>= 500', ''], ['true', 'true']],
        ['Late credit', ['', '> 30'], ['true', 'true']],
        ['Small recent credit', ['', ''], ['true', 'false']],
      ],
    ),
  },
  {
    id: 'booking-cancellation-fee',
    name: 'Booking cancellation fee',
    description: 'Sets the refund percent and fee when a customer cancels a booking.',
    category: 'sales',
    sampleInput: { hours_before_start: 12, booking_amount: 200 },
    doc: table(
      ['hours_before_start', 'booking_amount'],
      ['refund_percent', 'cancellation_fee'],
      [
        ['Too late (under 2 hours)', ['< 2', ''], ['0', '50']],
        ['Same day (under 24 hours)', ['< 24', ''], ['50', '25']],
        ['In advance', ['', ''], ['100', '0']],
      ],
    ),
  },
  {
    id: 'subscription-dunning',
    name: 'Subscription dunning steps',
    description: 'Decides whether to remind, pause, or cancel an overdue subscription.',
    category: 'finance',
    sampleInput: { days_overdue: 18, failed_attempts: 2 },
    doc: table(
      ['days_overdue', 'failed_attempts'],
      ['action', 'notify_customer'],
      [
        ['Long overdue', ['>= 30', ''], ['cancel', 'true']],
        ['Two weeks overdue', ['>= 14', ''], ['suspend', 'true']],
        ['Recently overdue', ['> 0', ''], ['retry', 'true']],
        ['Current', ['', ''], ['grace', 'false']],
      ],
    ),
  },
];
