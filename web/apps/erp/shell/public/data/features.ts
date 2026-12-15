import {
  BadgeCheck,
  BadgeDollarSign,
  Banknote,
  BarChart3,
  BookOpen,
  Building2,
  CalendarCheck,
  CalendarClock,
  CircleDollarSign,
  ClipboardList,
  Coins,
  Container,
  Cpu,
  CreditCard,
  FileText,
  Gift,
  GitBranch,
  Handshake,
  Headphones,
  Layers,
  LifeBuoy,
  Network,
  Percent,
  Plug,
  Receipt,
  ReceiptText,
  Sparkles,
  Ticket,
  UserSearch,
  Users,
  Workflow,
  Zap,
  type LucideIcon,
} from 'lucide-react';
import { findBySlug, normalizeSlugForLookup } from './slugUtils';
import { PUBLIC_MODULES } from './modules';
import type { PublicCategoryKey } from './categories';
import type { PublicScreenKey } from './screens';

type FeatureStage = 'ga' | 'beta' | 'planned';

interface PublicFeatureSection {
  title: string;
  description: string;
  bullets?: string[];
}

export interface PublicFeatureDefinition {
  slug: string;
  title: string;
  summary: string;
  body: string;
  category: PublicCategoryKey;
  icon: LucideIcon;
  modules: string[];
  relatedSlugs?: string[];
  stage: FeatureStage;
  /** Real screenshot of the app this feature lives in. */
  screen?: PublicScreenKey;
  sections?: PublicFeatureSection[];
}

export const PUBLIC_FEATURES: PublicFeatureDefinition[] = [
  {
    slug: 'split-tender-payments',
    title: 'Split and partial payments',
    summary: 'Let customers pay with a combination of cash, cards, and gift cards.',
    body: 'Take a partial payment or split a sale across payment methods. Each payment appears separately in the ledger and the end-of-shift totals.',
    category: 'sell',
    icon: CreditCard,
    modules: ['pos', 'sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Payment methods',
        description: 'Record each payment against the same sale.',
        bullets: ['Multi-tender tickets', 'Partial balance capture', 'Change & rounding rules'],
      },
      {
        title: 'Reconciliation',
        description: 'Compare the totals for each payment method with the drawer and ledger.',
        bullets: ['Per-tender posting', 'Drawer attribution', 'Payment audit trail'],
      },
    ],
  },
  {
    slug: 'returns-and-rma',
    title: 'Returns and refunds',
    summary: 'Process returns against the original order and record refunds and stock changes.',
    body: 'Look up the sale, issue a return merchandise authorization (RMA) if required, and record returned items. Review the refund, stock adjustment, and credit note together.',
    category: 'sell',
    icon: ReceiptText,
    modules: ['pos', 'sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Return processing',
        description: 'Reverse a sale against its original transaction.',
        bullets: ['Receipt-linked returns', 'Return authorization', 'Restock on receipt'],
      },
      {
        title: 'Refunds and inventory',
        description: 'Check the refund against the items returned to stock.',
        bullets: ['Original-tender refunds', 'Credit note issuance', 'Finance posting'],
      },
    ],
  },
  {
    slug: 'quotation-to-order',
    title: 'Quote-to-order conversion',
    summary: 'Create a sales order from an approved quote.',
    body: 'Prepare a quote with item quantities, prices, and sales terms. When the customer accepts, copy the quote lines to the order for invoicing.',
    category: 'sell',
    icon: FileText,
    modules: ['sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Quote builder',
        description: 'Assemble priced quotes ready for customer approval.',
        bullets: ['Line-item drafting', 'Terms & validity dates', 'Revision tracking'],
      },
      {
        title: 'Order creation',
        description: 'Carry the approved prices and quantities into the sales order.',
        bullets: ['One-click promotion', 'Inherited pricing', 'Invoice linkage'],
      },
    ],
  },
  {
    slug: 'customer-price-lists',
    title: 'Customer price lists',
    summary: 'Use each customer’s agreed prices when entering orders.',
    body: 'Assign price lists and volume discounts to individual customers or groups. Apply the same terms at checkout, on sales orders, and in the wholesale portal.',
    category: 'sell',
    icon: BadgeDollarSign,
    modules: ['sales', 'b2b'],
    stage: 'ga',
    sections: [
      {
        title: 'Price lists',
        description: 'Set prices for a customer or customer group.',
        bullets: ['Per-customer lists', 'Group-level pricing', 'Volume tiers'],
      },
      {
        title: 'Sales channels',
        description: 'Use the same rates at the register and online.',
        bullets: ['POS enforcement', 'Portal pricing', 'Order-line defaults'],
      },
    ],
  },
  {
    slug: 'promotions-and-coupons',
    title: 'Promotions and coupons',
    summary: 'Set start and end dates for discounts and coupon codes.',
    body: 'Choose whether a discount applies automatically or requires a coupon code. Review the redemptions for each offer at the register and online.',
    category: 'sell',
    icon: Percent,
    modules: ['pos', 'sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Offer settings',
        description: 'Set eligibility rules and expiration dates.',
        bullets: ['Coupon code rules', 'Validity windows', 'Discount thresholds'],
      },
      {
        title: 'Redemption history',
        description: 'Tie every redemption back to its offer.',
        bullets: ['Auto & manual apply', 'Redemption tracking', 'Usage limits'],
      },
    ],
  },
  {
    slug: 'loyalty-points-ledger',
    title: 'Loyalty points ledger',
    summary: 'See which sales earned or used loyalty points.',
    body: 'Set rules for earning and redeeming points. Follow each change in a customer’s balance back to the original order.',
    category: 'sell',
    icon: Coins,
    modules: ['loyalty', 'pos'],
    stage: 'ga',
    sections: [
      {
        title: 'Earning rules',
        description: 'Choose how many points customers earn.',
        bullets: ['Spend-based accrual', 'Rule configuration', 'Cross-channel earning'],
      },
      {
        title: 'Balance history',
        description: 'Review each credit and redemption by transaction.',
        bullets: ['Ledger entries', 'Order-linked history', 'Redemption at checkout'],
      },
    ],
  },
  {
    slug: 'membership-tiers',
    title: 'Membership tiers',
    summary: 'Offer different rewards as customers qualify for higher tiers.',
    body: 'Set benefits and earning rates for each membership level. Use the customer’s current tier at the register and online.',
    category: 'sell',
    icon: BadgeCheck,
    modules: ['loyalty'],
    stage: 'ga',
    sections: [
      {
        title: 'Membership levels',
        description: 'Define levels and what each one earns.',
        bullets: ['Tier thresholds', 'Per-tier benefits', 'Qualifying activity'],
      },
      {
        title: 'Member benefits',
        description: 'Apply the customer’s benefits at checkout.',
        bullets: ['Tier-based pricing', 'Bonus earning rates', 'Channel-wide recognition'],
      },
    ],
  },
  {
    slug: 'gift-card-management',
    title: 'Gift card management',
    summary: 'Issue gift cards and track the remaining balance across stores.',
    body: 'Activate a card at the time of sale. Review amounts loaded and redeemed in the ledger to see how much credit remains outstanding.',
    category: 'sell',
    icon: Gift,
    modules: ['loyalty', 'pos'],
    stage: 'ga',
    sections: [
      {
        title: 'Card activation',
        description: 'Sell and activate gift cards.',
        bullets: ['Card activation', 'Reloadable balances', 'Bulk issuance'],
      },
      {
        title: 'Redemption',
        description: 'Apply purchases at different stores to the same balance.',
        bullets: ['Redemption at any register', 'Partial spend', 'Liability tracking'],
      },
    ],
  },
  {
    slug: 'customer-segments',
    title: 'Customer segments',
    summary: 'Group customers by purchase history and profile details.',
    body: 'Use a customer group to decide who qualifies for a promotion, receives a price list, or gets a particular loyalty offer.',
    category: 'sell',
    icon: Users,
    modules: ['sales', 'loyalty'],
    stage: 'ga',
    sections: [
      {
        title: 'Customer groups',
        description: 'Define groups from live customer data.',
        bullets: ['Dynamic segments', 'Customer groups', 'Attribute filters'],
      },
      {
        title: 'Offers and pricing',
        description: 'Use the same group for pricing and promotions.',
        bullets: ['Promotion targeting', 'Group pricing', 'Loyalty targeting'],
      },
    ],
  },
  {
    slug: 'b2b-contracts',
    title: 'B2B contracts and pricing tiers',
    summary: 'Set wholesale prices and terms for each business customer.',
    body: 'Record the contract value, dates, and status. Apply the agreed tier discount to the customer’s sales orders and invoices.',
    category: 'sell',
    icon: Building2,
    modules: ['b2b', 'sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Contract terms',
        description: 'Record prices, order minimums, and effective dates for each account.',
        bullets: ['Contract price tiers', 'Minimum order amounts', 'Contract value and dates'],
      },
      {
        title: 'Automatic pricing',
        description: 'Use the contract discount on sales orders and invoices.',
        bullets: [
          'Tier discount on every order',
          'Customer-scoped contracts',
          'Activation and termination history',
        ],
      },
    ],
  },
  {
    slug: 'subscription-billing',
    title: 'Subscription billing',
    summary: 'Schedule invoices for recurring subscriptions.',
    body: 'Choose monthly, quarterly, or annual renewal invoices. If an invoice remains unpaid after the grace period, renewal pauses until payment.',
    category: 'sell',
    icon: CalendarClock,
    modules: ['b2b', 'sales'],
    stage: 'beta',
    sections: [
      {
        title: 'Billing schedule',
        description: 'Choose how often to invoice each subscription.',
        bullets: [
          'Monthly, quarterly, or annual cycles',
          'Plan pricing',
          'Automatic renewal invoices',
        ],
      },
      {
        title: 'Subscription status',
        description: 'Pause, resume, or cancel a subscription and review overdue payments.',
        bullets: ['Pause & resume', 'Renewal invoicing', 'Cancellation handling'],
      },
    ],
  },
  {
    slug: 'cycle-counting',
    title: 'Cycle counting',
    summary: 'Count part of your inventory at a time while the warehouse stays open.',
    body: 'Schedule counts by warehouse zone, product category, or how quickly items sell. Check who performed each count, when it happened, and which adjustments followed.',
    category: 'operate',
    icon: ClipboardList,
    modules: ['inventory'],
    stage: 'ga',
    sections: [
      {
        title: 'Count schedule',
        description: 'Divide inventory into smaller groups for recurring counts.',
        bullets: ['Zone-based count queues', 'Velocity-driven scheduling', 'Blind-count option'],
      },
      {
        title: 'Stock adjustments',
        description: 'Compare counts with recorded quantities and review proposed adjustments.',
        bullets: ['Discrepancy flagging', 'Adjustment approval', 'Full audit trail'],
      },
    ],
  },
  {
    slug: 'serial-batch-traceability',
    title: 'Serial and batch tracking',
    summary: 'Trace an item or batch from delivery to sale.',
    body: 'Assign serial or batch numbers when goods arrive. For recalls and warranty claims, review where the items came from, where they moved, and which customers received them.',
    category: 'operate',
    icon: GitBranch,
    modules: ['inventory'],
    stage: 'ga',
    sections: [
      {
        title: 'Movement history',
        description: 'Follow serial and batch numbers through receipts and transfers.',
        bullets: ['Serial capture at receipt', 'Batch/lot assignment', 'Forward & backward trace'],
      },
      {
        title: 'Recalls',
        description: 'Identify the units affected by a recall.',
        bullets: ['Lot-level lookups', 'Affected-unit reports', 'Recall tracing'],
      },
    ],
  },
  {
    slug: 'landed-cost-allocation',
    title: 'Landed cost allocation',
    summary: 'Include freight, duty, and handling charges in the cost of each item.',
    body: 'Allocate shipping, customs, insurance, and handling costs by value, weight, or quantity. Use the resulting unit cost when reviewing margins.',
    category: 'operate',
    icon: Coins,
    modules: ['inventory', 'purchasing'],
    stage: 'ga',
    sections: [
      {
        title: 'Additional costs',
        description: 'Record charges against the shipment.',
        bullets: [
          'Freight & duty entry',
          'Insurance & handling fees',
          'Multiple charges per shipment',
        ],
      },
      {
        title: 'Allocation rules',
        description: 'Choose how to divide charges among the items received.',
        bullets: ['By-value distribution', 'By-weight distribution', 'By-quantity distribution'],
      },
    ],
  },
  {
    slug: 'rfq-vendor-quoting',
    title: 'Supplier quotes',
    summary: 'Request quotes from multiple suppliers and compare them side by side.',
    body: 'Send a request for quotation (RFQ) for the same items to several suppliers. Review their prices and terms, then convert the selected quote into a purchase order.',
    category: 'operate',
    icon: Handshake,
    modules: ['purchasing'],
    stage: 'ga',
    sections: [
      {
        title: 'Requests for quotes',
        description: 'Ask multiple suppliers to quote the same items.',
        bullets: ['Multi-vendor RFQs', 'Item & quantity lines', 'Response deadlines'],
      },
      {
        title: 'Purchase orders',
        description: 'Create a purchase order from the selected quote.',
        bullets: ['Side-by-side compare', 'Quote-to-PO conversion', 'Vendor term capture'],
      },
    ],
  },
  {
    slug: 'goods-receipt-matching',
    title: 'Goods receipt matching',
    summary: 'Match deliveries to purchase orders before updating inventory.',
    body: 'Check quantities against each purchase order line. Record shortages, extra items, and damage, then add the accepted quantities to inventory.',
    category: 'operate',
    icon: Container,
    modules: ['purchasing', 'inventory'],
    stage: 'ga',
    sections: [
      {
        title: 'Receipt matching',
        description: 'Check each item against its purchase order line.',
        bullets: ['PO-line matching', 'Short & over flagging', 'Partial receipts'],
      },
      {
        title: 'Delivery issues',
        description: 'Flag discrepancies for review when a delivery arrives.',
        bullets: ['Damage capture', 'Discrepancy notes', 'Hold-for-review'],
      },
    ],
  },
  {
    slug: 'double-entry-general-ledger',
    title: 'Double-entry general ledger',
    summary: 'Review debits and credits by account.',
    body: 'View journal entries from sales, purchases, expenses, and manual adjustments in one ledger. Open an account to see the transactions behind its balance.',
    category: 'finance',
    icon: BookOpen,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Chart of accounts',
        description: 'Organize your books with a chart of accounts that mirrors your business.',
        bullets: [
          'Hierarchical chart of accounts',
          'Manual & automated journals',
          'Account-level drill-down',
        ],
      },
      {
        title: 'Audit trail',
        description: 'Trace any balance back to the transactions that created it.',
        bullets: ['Source-linked entries', 'Balanced debit/credit posting', 'Full journal history'],
      },
    ],
  },
  {
    slug: 'bank-reconciliation',
    title: 'Bank reconciliation',
    summary: 'Compare bank statements with ledger entries before closing a period.',
    body: 'Match deposits and payments to recorded transactions. Review unmatched items and resolve differences before closing the books.',
    category: 'finance',
    icon: Banknote,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Statement matching',
        description: 'Match bank transactions with entries in the ledger.',
        bullets: ['Statement matching', 'Unreconciled item flags', 'Cleared-balance tracking'],
      },
      {
        title: 'Period close',
        description: 'Check unreconciled items and confirm the cash balance.',
        bullets: ['Reconciliation status', 'Adjusting entries', 'Balance confirmation'],
      },
    ],
  },
  {
    slug: 'financial-statements',
    title: 'Financial statements',
    summary: 'Generate financial statements from the general ledger.',
    body: 'Review the profit and loss statement (P&L), balance sheet, trial balance, and cash flow statement for a reporting period.',
    category: 'finance',
    icon: BarChart3,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Financial reports',
        description: 'Use the same ledger for each statement.',
        bullets: ['Profit & loss', 'Balance sheet', 'Cash flow statement'],
      },
      {
        title: 'Verification',
        description: 'Check the trial balance before reporting.',
        bullets: ['Trial balance', 'Period comparisons', 'Account-level detail'],
      },
    ],
  },
  {
    slug: 'invoice-payment-allocation',
    title: 'Invoice payment allocation',
    summary: 'Apply a payment to one invoice or divide it across several.',
    body: 'Match incoming receipts and outgoing payments to open invoices. After a partial payment, check how much remains outstanding.',
    category: 'finance',
    icon: Receipt,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Invoice matching',
        description: 'Select which invoices a payment covers.',
        bullets: ['Partial payment support', 'One-to-many allocation', 'Open-balance tracking'],
      },
      {
        title: 'Receipts and payments',
        description: 'Link each payment to the corresponding invoice.',
        bullets: ['Receipt recording', 'Payment application', 'Credit handling'],
      },
    ],
  },
  {
    slug: 'fiscal-period-close',
    title: 'Fiscal period close',
    summary: 'Close a reporting period to prevent further postings to those dates.',
    body: 'Define the start and end dates of each fiscal period. After reviewing the results, lock the period to protect the reported balances.',
    category: 'finance',
    icon: CalendarCheck,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Period dates',
        description: 'Set the dates covered by each reporting period.',
        bullets: ['Fiscal calendar setup', 'Period locking', 'Back-dating prevention'],
      },
      {
        title: 'Closed periods',
        description: 'Prevent changes to transactions in a closed period.',
        bullets: ['Frozen balances', 'Post-close adjustments', 'Reopen controls'],
      },
    ],
  },
  {
    slug: 'budget-vs-actual',
    title: 'Budget vs. actual spending',
    summary: 'Compare planned spending with posted transactions.',
    body: 'Set a budget by account and cost center. Review the difference between the budget and actual spending for each line.',
    category: 'finance',
    icon: ClipboardList,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Budget setup',
        description: 'Plan spending at the level you manage it.',
        bullets: ['Account-level budgets', 'Cost center budgets', 'Period allocations'],
      },
      {
        title: 'Spending differences',
        description: 'See which accounts are over or under budget.',
        bullets: ['Budget-vs-actual view', 'Variance highlighting', 'Committed spend visibility'],
      },
    ],
  },
  {
    slug: 'cash-flow-forecasting',
    title: 'Cash flow forecasting',
    summary: 'Estimate future cash balances from expected receipts and payments.',
    body: 'Combine overdue customer invoices, amounts due to suppliers, and budgeted activity to identify weeks when cash may run short.',
    category: 'finance',
    icon: CircleDollarSign,
    modules: ['finance'],
    stage: 'beta',
    sections: [
      {
        title: 'Projected balances',
        description: 'Model cash position weeks and months ahead.',
        bullets: ['Receivables inflows', 'Payables outflows', 'Budget-driven projections'],
      },
      {
        title: 'Potential shortfalls',
        description: 'Identify periods when payments may exceed available cash.',
        bullets: ['Tight-week flags', 'Scenario adjustments', 'Rolling forecasts'],
      },
    ],
  },
  {
    slug: 'cost-center-accounting',
    title: 'Cost center accounting',
    summary: 'Track revenue and expenses by department, location, or team.',
    body: 'Assign a cost center to each transaction, then compare income, expenses, and profit across business units.',
    category: 'finance',
    icon: Layers,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Cost center assignments',
        description: 'Link journal entries to cost centers.',
        bullets: ['Cost center tags', 'Departmental coding', 'Site-level tracking'],
      },
      {
        title: 'Reports by cost center',
        description: 'Review the transactions assigned to each unit.',
        bullets: ['Per-center P&L', 'Spend attribution', 'Cross-center comparison'],
      },
    ],
  },
  {
    slug: 'ar-ap-aging',
    title: 'Receivables and payables aging',
    summary: 'See how long customer and supplier invoices have been outstanding.',
    body: 'Group open invoices by age. Review overdue accounts receivable (AR) and accounts payable (AP) to plan customer follow-ups and supplier payments.',
    category: 'finance',
    icon: CalendarClock,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Receivables aging',
        description: 'Know who owes you and for how long.',
        bullets: ['Aging buckets', 'Overdue flags', 'Customer balances'],
      },
      {
        title: 'Payables aging',
        description: 'Review supplier balances and due dates.',
        bullets: ['Due-date tracking', 'Vendor balances', 'Payment prioritization'],
      },
    ],
  },
  {
    slug: 'fixed-asset-depreciation',
    title: 'Fixed asset depreciation',
    summary: 'Schedule depreciation entries for fixed assets.',
    body: 'Register each asset and assign a depreciation schedule. Review periodic entries in the general ledger and check the remaining book value.',
    category: 'finance',
    icon: Building2,
    modules: ['assets', 'finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Asset register',
        description: 'Keep a complete record of what you own.',
        bullets: ['Asset capitalization', 'Acquisition details', 'Current book value'],
      },
      {
        title: 'Depreciation schedules',
        description: 'Post depreciation for each accounting period.',
        bullets: ['Depreciation schedules', 'Automatic GL entries', 'Period-by-period tracking'],
      },
    ],
  },
  {
    slug: 'leave-management',
    title: 'Leave requests and balances',
    summary: 'Request time off and check available leave by type.',
    body: 'Employees can check their balance before submitting a leave request. Managers review requests, and employees can see how much leave they have earned and used.',
    category: 'people',
    icon: CalendarCheck,
    modules: ['hr', 'scheduling'],
    stage: 'ga',
    sections: [
      {
        title: 'Leave types and balances',
        description: 'Configure distinct leave types with their own accrual and balance rules.',
        bullets: [
          'Per-type balance tracking',
          'Accrual & carryover rules',
          'Real-time remaining days',
        ],
      },
      {
        title: 'Requests and approvals',
        description: 'Route each request to the employee’s manager.',
        bullets: ['Self-service requests', 'Reporting-line approvals', 'Calendar visibility'],
      },
    ],
  },
  {
    slug: 'onboarding-checklists',
    title: 'Employee onboarding',
    summary: 'Track documents and tasks for each new employee.',
    body: 'Assign checklists by role and department. HR staff and managers can see which documents and tasks each new hire still needs to complete.',
    category: 'people',
    icon: ClipboardList,
    modules: ['hr', 'recruitment'],
    stage: 'ga',
    sections: [
      {
        title: 'Task tracking',
        description: 'Break onboarding into ordered steps with clear ownership.',
        bullets: ['Role-based checklists', 'Document collection', 'Progress status per hire'],
      },
      {
        title: 'Recruitment and HR',
        description: 'Assign onboarding tasks after a candidate accepts an offer.',
        bullets: ['Recruitment-to-HR handoff', 'Assigned task owners', 'Completion reporting'],
      },
    ],
  },
  {
    slug: 'org-hierarchy',
    title: 'Organization chart',
    summary: 'Set up departments, managers, and reporting lines.',
    body: 'Use the organization chart to route approvals, set access, and group reports. Update reporting lines when employees move to new teams.',
    category: 'people',
    icon: Network,
    modules: ['hr'],
    stage: 'ga',
    sections: [
      {
        title: 'Departments and managers',
        description: 'Record which department and manager each employee reports to.',
        bullets: ['Department definitions', 'Manager reporting lines', 'User hierarchy mapping'],
      },
      {
        title: 'Approvals and access',
        description: 'Use reporting lines to route requests and set access.',
        bullets: ['Approval routing', 'Visibility scoping', 'Reporting roll-ups'],
      },
    ],
  },
  {
    slug: 'performance-reviews',
    title: 'Performance reviews and training',
    summary: 'Track employee goals, reviews, and required training.',
    body: 'Managers can review progress against individual goals. HR staff can assign courses and check enrollment and completion records.',
    category: 'people',
    icon: BadgeCheck,
    modules: ['hr'],
    stage: 'ga',
    sections: [
      {
        title: 'Goals and reviews',
        description: 'Give every employee measurable goals and a review record.',
        bullets: [
          'Per-employee performance goals',
          'Review cycles & ratings',
          'Manager-owned feedback',
        ],
      },
      {
        title: 'Training requirements',
        description: 'Check which employees have completed required courses.',
        bullets: ['Course enrollments', 'Completion tracking', 'Compliance status'],
      },
    ],
  },
  {
    slug: 'payroll-runs',
    title: 'Payroll runs',
    summary: 'Calculate pay and generate payslips for each pay period.',
    body: 'Review salary, allowances, commissions, and deductions for each employee. Compare payroll totals with the corresponding accounting records.',
    category: 'people',
    icon: Banknote,
    modules: ['payroll'],
    stage: 'ga',
    sections: [
      {
        title: 'Pay periods',
        description: 'Review employee pay for the selected period.',
        bullets: ['Period-based runs', 'Component assembly', 'Run-level review'],
      },
      {
        title: 'Payslips and accounting',
        description: 'Check each payslip and compare the totals with finance records.',
        bullets: ['Per-employee payslips', 'Gross-to-net breakdown', 'Finance reconciliation'],
      },
    ],
  },
  {
    slug: 'salary-components',
    title: 'Salary components',
    summary: 'Define base pay, allowances, and deductions.',
    body: 'Choose the components that apply to each employee. Changes to a shared component appear on the affected payslips in the next payroll run.',
    category: 'people',
    icon: Coins,
    modules: ['payroll'],
    stage: 'ga',
    sections: [
      {
        title: 'Pay structure',
        description: 'Combine earnings and deductions for each employee.',
        bullets: ['Earnings components', 'Deduction components', 'Per-employee assignment'],
      },
      {
        title: 'Component updates',
        description: 'Apply shared changes to affected payslips.',
        bullets: ['Reusable definitions', 'Bulk application', 'Change propagation'],
      },
    ],
  },
  {
    slug: 'commission-payouts',
    title: 'Commission payouts',
    summary: 'Include sales commissions in payroll.',
    body: 'Review the transactions behind each salesperson’s commission and include the amount in the relevant pay period.',
    category: 'people',
    icon: BadgeDollarSign,
    modules: ['payroll', 'hr'],
    stage: 'ga',
    sections: [
      {
        title: 'Calculation',
        description: 'Derive commission owed from recorded sales activity.',
        bullets: ['Sales-linked commissions', 'Per-rep attribution', 'Traceable to transactions'],
      },
      {
        title: 'Payout',
        description: 'Route earned commission into the pay cycle.',
        bullets: ['Payroll component feed', 'Included in payslips', 'Period alignment'],
      },
    ],
  },
  {
    slug: 'applicant-tracking',
    title: 'Applicant tracking',
    summary: 'Review candidates at each stage of the hiring process.',
    body: 'Move an application to the next stage, put it on hold, or record a rejection. Hiring managers can review the status and history of each application.',
    category: 'people',
    icon: UserSearch,
    modules: ['recruitment'],
    stage: 'ga',
    sections: [
      {
        title: 'Hiring stages',
        description: 'Track applicants through defined hiring stages.',
        bullets: ['Application intake', 'Stage progression', 'Status per candidate'],
      },
      {
        title: 'Application history',
        description: 'Review status changes and previous decisions.',
        bullets: ['Shared candidate list', 'Decision history', 'Posting-level rollups'],
      },
    ],
  },
  {
    slug: 'interview-scheduling',
    title: 'Interview scheduling',
    summary: "Schedule and track interviews tied to each candidate's application.",
    body: 'Choose interview times, assign interviewers, and attach evaluations to the application. Review feedback before deciding on the next hiring stage.',
    category: 'people',
    icon: CalendarClock,
    modules: ['recruitment', 'scheduling'],
    stage: 'ga',
    sections: [
      {
        title: 'Scheduling',
        description: 'Record the interview time and participants.',
        bullets: ['Slot booking', 'Panel assignment', 'Candidate-linked records'],
      },
      {
        title: 'Outcomes',
        description: 'Record feedback and choose the next step.',
        bullets: ['Evaluation capture', 'Stage advancement', 'History retention'],
      },
    ],
  },
  {
    slug: 'timesheet-capture',
    title: 'Timesheets and approvals',
    summary: 'Review employee hours before sending them to payroll.',
    body: 'Employees record time against shifts and appointments. Managers can check discrepancies before approving the hours for payroll.',
    category: 'people',
    icon: CalendarCheck,
    modules: ['scheduling', 'payroll'],
    stage: 'beta',
    sections: [
      {
        title: 'Time entries',
        description: 'Record time by shift or appointment.',
        bullets: ['Shift-linked entries', 'Appointment time capture', 'Per-employee logs'],
      },
      {
        title: 'Approval and payroll',
        description: 'Turn approved time into payroll input.',
        bullets: ['Manager approvals', 'Payroll-ready export', 'Pre-close discrepancy checks'],
      },
    ],
  },
  {
    slug: 'sla-ticket-timers',
    title: 'Support response deadlines',
    summary: 'Track ticket deadlines by priority.',
    body: 'Each ticket gets a deadline based on its priority and service level agreement (SLA). Agents can check which tickets are nearing the deadline and escalate them.',
    category: 'service',
    icon: LifeBuoy,
    modules: ['support'],
    stage: 'ga',
    sections: [
      {
        title: 'Priority and deadlines',
        description: 'Each case carries an SLA due time based on its assigned priority.',
        bullets: [
          'Set due times by priority',
          'Start the timer on open',
          'Surface at-risk cases early',
        ],
      },
      {
        title: 'Escalation',
        description: 'Review tickets approaching their deadline.',
        bullets: [
          'Highlight near-breach cases',
          'Escalate to senior agents',
          'Track SLA attainment',
        ],
      },
    ],
  },
  {
    slug: 'case-comment-threads',
    title: 'Ticket conversations',
    summary: 'Keep customer replies and internal notes with each support ticket.',
    body: 'Review the conversation and previous decisions before replying or handing a ticket to another agent.',
    category: 'service',
    icon: Headphones,
    modules: ['support'],
    stage: 'ga',
    sections: [
      {
        title: 'Replies and notes',
        description: 'Post a customer reply or leave a private note for the team.',
        bullets: ['Post public replies', 'Add private internal notes', 'Keep full handoff history'],
      },
      {
        title: 'Ticket handoffs',
        description: 'A new agent gets context without asking the customer to repeat themselves.',
        bullets: [
          'Reassign without losing history',
          'Read prior agent notes',
          'Continue mid-thread',
        ],
      },
    ],
  },
  {
    slug: 'order-linked-support',
    title: 'Orders and support tickets',
    summary: 'Check orders, returns, and stock while reviewing a ticket.',
    body: 'Link a ticket to the customer’s order. Agents can review items and delivery details when answering questions about refunds or shipments.',
    category: 'service',
    icon: Receipt,
    modules: ['support'],
    stage: 'ga',
    sections: [
      {
        title: 'Order details',
        description: 'Open the original order from the ticket.',
        bullets: [
          'Link cases to orders',
          'View purchase history inline',
          'Check stock and returns',
        ],
      },
      {
        title: 'Returns and stock',
        description: 'Check return history and current stock before replying.',
        bullets: [
          'Reference the linked order',
          'Confirm delivery details',
          'Handle returns from the case',
        ],
      },
    ],
  },
  {
    slug: 'help-desk-articles',
    title: 'Help articles',
    summary: 'Publish answers to common support questions.',
    body: 'Organize articles by topic so customers and agents can search them. Turn a resolved case into a guide for future requests.',
    category: 'service',
    icon: BookOpen,
    modules: ['knowledge', 'support'],
    stage: 'ga',
    sections: [
      {
        title: 'Customer help',
        description: 'Let customers search for answers before opening a ticket.',
        bullets: [
          'Categorize by topic',
          'Search the full text',
          'Publish customer-facing articles',
        ],
      },
      {
        title: 'Support replies',
        description: 'Attach relevant articles to support tickets.',
        bullets: ['Attach articles to cases', 'Reuse approved answers', 'Update articles in place'],
      },
    ],
  },
  {
    slug: 'api-documentation-hub',
    title: 'API documentation',
    summary: 'Give developers versioned API references and integration guides.',
    body: 'Publish endpoint details, examples, and integration guides in the knowledge base. Update the reference when an API changes.',
    category: 'service',
    icon: FileText,
    modules: ['knowledge'],
    stage: 'ga',
    sections: [
      {
        title: 'Developer guides',
        description: 'Organize reference material by topic.',
        bullets: ['Publish endpoint references', 'Add integration guides', 'Organize by topic'],
      },
      {
        title: 'Documentation updates',
        description: 'Update an existing article and republish it at the same location.',
        bullets: ['Edit and republish fast', 'Search across all docs', 'Link docs into cases'],
      },
    ],
  },
  {
    slug: 'capacity-aware-bookings',
    title: 'Booking availability',
    summary: 'Check available times and capacity before confirming a booking.',
    body: 'Set service capacity and table layouts so the booking calendar can show which tables, rooms, and time slots are available.',
    category: 'service',
    icon: CalendarCheck,
    modules: ['bookings'],
    stage: 'ga',
    sections: [
      {
        title: 'Available times',
        description: 'Use service capacity to calculate available slots.',
        bullets: ['Model service capacities', 'Map table layouts', 'Block slots when full'],
      },
      {
        title: 'Booking calendar',
        description: 'Review reservations and appointments for potential conflicts.',
        bullets: [
          'Prevent double-bookings',
          'Set service durations',
          'Manage the reservation calendar',
        ],
      },
    ],
  },
  {
    slug: 'bookable-services-catalog',
    title: 'Bookable services',
    summary: 'Define the services customers can reserve, each with its own duration and resources.',
    body: 'Add each service to the booking catalog. Set how long it takes and which people, rooms, or equipment it requires.',
    category: 'service',
    icon: CalendarClock,
    modules: ['bookings'],
    stage: 'ga',
    sections: [
      {
        title: 'Service settings',
        description: 'Set the duration for each service.',
        bullets: [
          'Define bookable services',
          'Set a duration per service',
          'Tie services to resources',
        ],
      },
      {
        title: 'Time slots',
        description: 'Check whether the resources a service requires are available.',
        bullets: [
          'Reserve the right capacity',
          'Match services to layouts',
          'Adjust offerings quickly',
        ],
      },
    ],
  },
  {
    slug: 'event-ticketing',
    title: 'Events and ticketing',
    summary: 'Manage events, ticket sales, and admission.',
    body: 'Create sessions, set prices for each ticket type, and track tickets from sale through check-in.',
    category: 'service',
    icon: Ticket,
    modules: ['bookings'],
    stage: 'ga',
    sections: [
      {
        title: 'Sessions and ticket types',
        description: 'Build events with the sessions and ticket tiers you sell.',
        bullets: ['Create events and sessions', 'Configure ticket types', 'Set per-tier pricing'],
      },
      {
        title: 'Admissions',
        description: 'Check issued tickets at the door.',
        bullets: [
          'Issue tickets on sale',
          'Track admissions at the door',
          'Reconcile issued tickets',
        ],
      },
    ],
  },
  {
    slug: 'configurable-dashboards',
    title: 'Custom dashboards',
    summary: 'Choose which metrics each team or location sees.',
    body: 'Combine sales, inventory, finance, and HR data in charts and lists. Save a view for each role so store managers and finance teams can open different dashboards.',
    category: 'platform',
    icon: BarChart3,
    modules: ['analytics'],
    stage: 'ga',
    sections: [
      {
        title: 'Widget library',
        description: 'Drag charts, lists, and metrics into place.',
        bullets: ['Drag-and-drop tiles', 'Live-refreshing charts', 'Drill-down on every metric'],
      },
      {
        title: 'Role-based views',
        description: 'Give each team its own default screen.',
        bullets: ['Saved per-role layouts', 'Per-location scoping', 'Shareable dashboard links'],
      },
    ],
  },
  {
    slug: 'pivot-analytics-reports',
    title: 'Pivot tables and transaction reports',
    summary: 'Group and filter transactions, then export or schedule reports.',
    body: 'Compare sales, inventory movements, and ledger entries by location or period. Save the report settings to reuse them at the next month-end close.',
    category: 'platform',
    icon: FileText,
    modules: ['analytics'],
    stage: 'ga',
    sections: [
      {
        title: 'Grouping and filtering',
        description: 'Change rows, columns, and filters to compare transactions.',
        bullets: ['Multi-dimension pivots', 'On-the-fly regrouping', 'Saved report definitions'],
      },
      {
        title: 'Export and sharing',
        description: 'Export a report or schedule it for delivery.',
        bullets: [
          'Bulk spreadsheet export',
          'Scheduled report sends',
          'Filtered transaction drill-down',
        ],
      },
    ],
  },
  {
    slug: 'ai-inventory-intelligence',
    title: 'Inventory forecasts and stock alerts',
    summary: 'Identify slow-moving items and excess inventory.',
    body: 'Compare stock movements across locations and review items flagged for unusual activity or long storage times. These alerts use rules. AI-assisted detection is planned.',
    category: 'platform',
    icon: Sparkles,
    modules: ['analytics'],
    stage: 'beta',
    sections: [
      {
        title: 'Stock alerts',
        description: 'Review items flagged by the current stock rules.',
        bullets: ['Aging-stock flags', 'Off-pattern movement alerts', 'Ranked attention list'],
      },
      {
        title: 'Cash impact',
        description: 'Estimate the value tied up in slow-moving stock.',
        bullets: [
          'Overstock value estimates',
          'Dead-stock identification',
          'Cross-location comparison',
        ],
      },
    ],
  },
  {
    slug: 'demand-forecasting',
    title: 'Demand forecasting',
    summary: 'Use sales history to plan purchases and staffing.',
    body: 'Estimate demand by location using past sales and seasonal patterns. Review suggested order quantities and staffing needs as new sales data comes in.',
    category: 'platform',
    icon: BarChart3,
    modules: ['analytics'],
    stage: 'beta',
    sections: [
      {
        title: 'Forecast inputs',
        description: 'Use past transactions and seasonal patterns for each location.',
        bullets: ['Seasonality modeling', 'Per-location demand', 'Continuous retraining'],
      },
      {
        title: 'Planning outputs',
        description: 'Plan orders and shifts based on estimated demand.',
        bullets: ['Suggested order quantities', 'Labor planning inputs', 'Per-SKU demand curves'],
      },
    ],
  },
  {
    slug: 'visual-workflow-canvas',
    title: 'Visual workflow editor',
    summary: 'Connect triggers, conditions, and actions on a canvas.',
    body: 'Start with an event in one module, then add steps in another. Set conditions to decide when each path runs.',
    category: 'platform',
    icon: Workflow,
    modules: ['workflow'],
    stage: 'ga',
    sections: [
      {
        title: 'Workflow steps',
        description: 'Connect the steps in the order they should run.',
        bullets: ['Drag-and-drop nodes', 'Cross-module triggers', 'Conditional branching'],
      },
      {
        title: 'Logic editor',
        description: 'Set conditions for different branches of the workflow.',
        bullets: ['Expression conditions', 'Variable mapping', 'Reusable sub-flows'],
      },
    ],
  },
  {
    slug: 'automation-templates',
    title: 'Workflow templates',
    summary: 'Start with a template for a recurring task.',
    body: 'Choose a template for a stock reminder or invoice follow-up. Make a copy, select the records it should use, and adjust the steps for your team.',
    category: 'platform',
    icon: Layers,
    modules: ['workflow'],
    stage: 'ga',
    sections: [
      {
        title: 'Template library',
        description: 'Choose an existing workflow as a starting point.',
        bullets: [
          'Restock and reorder flows',
          'Invoice follow-up chains',
          'Alert-and-notify patterns',
        ],
      },
      {
        title: 'Template settings',
        description: 'Edit triggers, conditions, and actions.',
        bullets: ['One-click clone', 'Editable step logic', 'Save as new template'],
      },
    ],
  },
  {
    slug: 'approval-routing',
    title: 'Approval routing',
    summary: 'Route requests by amount, role, or location.',
    body: 'Set the required approvers for each stage. Review who approved a request and when it moved to the next stage.',
    category: 'platform',
    icon: BadgeCheck,
    modules: ['workflow'],
    stage: 'ga',
    sections: [
      {
        title: 'Routing rules',
        description: 'Send each request to the right approver automatically.',
        bullets: ['Amount-threshold tiers', 'Role-based routing', 'Location-scoped chains'],
      },
      {
        title: 'Approval history',
        description: 'Check decisions at each stage.',
        bullets: [
          'Multi-stage sequencing',
          'Notification-driven approvals',
          'Full decision history',
        ],
      },
    ],
  },
  {
    slug: 'execution-history',
    title: 'Workflow run history',
    summary: 'Review inputs, results, and errors for each workflow run.',
    body: 'Open a run to see what triggered it and which records it used. If it failed, check the result of each step to find where it stopped.',
    category: 'platform',
    icon: ClipboardList,
    modules: ['workflow'],
    stage: 'ga',
    sections: [
      {
        title: 'Run details',
        description: 'Review the trigger and results for each run.',
        bullets: [
          'Per-run step outputs',
          'Trigger and input capture',
          'Success and failure status',
        ],
      },
      {
        title: 'Failed steps',
        description: 'Check the last completed step and review the error.',
        bullets: ['Failure-point isolation', 'Workflow logs', 'Failure notifications'],
      },
    ],
  },
  {
    slug: 'webhooks-events',
    title: 'Webhooks and events',
    summary: 'Notify external services when ERP records change.',
    body: 'Choose the events a service should receive and configure its webhook. Review delivery status and retry attempts for each notification.',
    category: 'platform',
    icon: Zap,
    modules: ['integrations', 'workflow'],
    stage: 'ga',
    sections: [
      {
        title: 'Event delivery',
        description: 'Send notifications for selected events.',
        bullets: ['Event subscriptions', 'Real-time outbound push', 'Delivery retries'],
      },
      {
        title: 'Delivery history',
        description: 'Check failed deliveries and retry attempts.',
        bullets: [
          'Delivery status tracking',
          'Configurable event filters',
          'Failure notifications',
        ],
      },
    ],
  },
  {
    slug: 'rest-api-hub',
    title: 'REST API',
    summary: 'Use documented endpoints and API keys to connect external applications.',
    body: 'Check the expected request and response for each endpoint. Set permissions for each API key according to the records its application needs.',
    category: 'platform',
    icon: Plug,
    modules: ['integrations'],
    stage: 'ga',
    sections: [
      {
        title: 'Endpoint documentation',
        description: 'Review request and response schemas.',
        bullets: [
          'Endpoint reference with schemas',
          'Request and response shapes',
          'Bulk import and export',
        ],
      },
      {
        title: 'API key permissions',
        description: 'Choose which resources an application can access.',
        bullets: ['Scoped API keys', 'Row-level tenant isolation', 'Per-key permissions'],
      },
    ],
  },
  {
    slug: 'edge-functions',
    title: 'Edge functions',
    summary: 'Run custom server-side code in Linear ERP.',
    body: 'Deploy functions to transform data, apply business rules, or call external services. Linear ERP runs the functions within your workspace.',
    category: 'platform',
    icon: Cpu,
    modules: ['integrations'],
    stage: 'beta',
    sections: [
      {
        title: 'Custom logic',
        description: 'Apply rules specific to your business.',
        bullets: ['Server-side functions', 'Data transformation hooks', 'External service bridges'],
      },
      {
        title: 'Managed runtime',
        description: 'Run functions without maintaining a separate server.',
        bullets: ['In-platform execution', 'Tenant-isolated runtime', 'Managed storage access'],
      },
    ],
  },
];

const MODULE_SCREENS: Record<string, PublicScreenKey> = Object.fromEntries(
  PUBLIC_MODULES.map((m) => [m.id, m.screen]),
);

for (const feature of PUBLIC_FEATURES) {
  feature.screen ??= MODULE_SCREENS[feature.modules[0] ?? ''] ?? 'dashboard';
}

export function getFeatureBySlug(slug: string): PublicFeatureDefinition | undefined {
  return findBySlug(PUBLIC_FEATURES, slug);
}

export function getRelatedFeatures(slug: string, limit = 4): PublicFeatureDefinition[] {
  const feature = getFeatureBySlug(slug);
  if (!feature) return [];

  if (feature.relatedSlugs?.length) {
    return feature.relatedSlugs
      .map((s) => getFeatureBySlug(s))
      .filter((f): f is PublicFeatureDefinition => f != null)
      .slice(0, limit);
  }

  return PUBLIC_FEATURES.filter(
    (f) => f.slug !== slug && f.modules.some((m) => feature.modules.includes(m)),
  ).slice(0, limit);
}

export function getAdjacentFeatures(slug: string): {
  prev: PublicFeatureDefinition | null;
  next: PublicFeatureDefinition | null;
} {
  const index = PUBLIC_FEATURES.findIndex(
    (f) => normalizeSlugForLookup(f.slug) === normalizeSlugForLookup(slug),
  );
  if (index < 0) return { prev: null, next: null };
  return {
    prev: index > 0 ? (PUBLIC_FEATURES[index - 1] ?? null) : null,
    next: index < PUBLIC_FEATURES.length - 1 ? (PUBLIC_FEATURES[index + 1] ?? null) : null,
  };
}
