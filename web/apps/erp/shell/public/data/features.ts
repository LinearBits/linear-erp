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
    title: 'Split & partial payments',
    summary: 'Let customers pay one sale across cash, card, and gift card with no workaround.',
    body: 'Cashiers can split a single ticket across multiple tenders and take partial payment on the balance. Every tender line posts to finance, so reconciliation and reporting stay exact at close.',
    category: 'sell',
    icon: CreditCard,
    modules: ['pos', 'sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Tender Handling',
        description: 'Accept any mix of payment methods on one transaction.',
        bullets: ['Multi-tender tickets', 'Partial balance capture', 'Change & rounding rules'],
      },
      {
        title: 'Clean Reconciliation',
        description: 'Each tender ties back to the drawer and the ledger.',
        bullets: ['Per-tender posting', 'Drawer attribution', 'Payment audit trail'],
      },
    ],
  },
  {
    slug: 'returns-and-rma',
    title: 'Returns & RMA',
    summary:
      'Process returns and authorized RMAs that restock, refund, and post to finance in one flow.',
    body: 'Handle counter returns and formal return authorizations against the original order and payment. Refunds, restocking, and credit notes are generated together so nothing drifts between the floor and the books.',
    category: 'sell',
    icon: ReceiptText,
    modules: ['pos', 'sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Return Processing',
        description: 'Reverse a sale against its original transaction.',
        bullets: ['Receipt-linked returns', 'RMA authorization', 'Restock on receipt'],
      },
      {
        title: 'Refund Integrity',
        description: 'Money and stock move together, every time.',
        bullets: ['Original-tender refunds', 'Credit note issuance', 'Finance posting'],
      },
    ],
  },
  {
    slug: 'quotation-to-order',
    title: 'Quote-to-order conversion',
    summary: 'Convert an approved quotation into a live sales order in one click, no re-entry.',
    body: 'Draft quotations with line items, pricing, and terms, then promote a won quote straight into a sales order. The order inherits every line so invoicing works from the same record.',
    category: 'sell',
    icon: FileText,
    modules: ['sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Quotation Builder',
        description: 'Assemble priced quotes ready for customer approval.',
        bullets: ['Line-item drafting', 'Terms & validity dates', 'Revision tracking'],
      },
      {
        title: 'Order Handoff',
        description: 'A won quote becomes an order without retyping.',
        bullets: ['One-click promotion', 'Inherited pricing', 'Invoice linkage'],
      },
    ],
  },
  {
    slug: 'customer-price-lists',
    title: 'Customer price lists',
    summary: 'Charge each account its agreed price automatically across every order channel.',
    body: 'Assign price lists and volume tiers to customers and groups so the right rate applies at POS, in sales orders, and in the B2B portal. Reps stop hand-editing prices and margins stay protected.',
    category: 'sell',
    icon: BadgeDollarSign,
    modules: ['sales', 'b2b'],
    stage: 'ga',
    sections: [
      {
        title: 'Price Assignment',
        description: 'Bind pricing to who is buying, not who is typing.',
        bullets: ['Per-customer lists', 'Group-level pricing', 'Volume tiers'],
      },
      {
        title: 'Applied Everywhere',
        description: 'The same agreed rate follows the customer across channels.',
        bullets: ['POS enforcement', 'Portal pricing', 'Order-line defaults'],
      },
    ],
  },
  {
    slug: 'promotions-and-coupons',
    title: 'Promotions & coupons',
    summary: 'Run time-boxed discounts and coupon codes that apply cleanly at checkout.',
    body: 'Define promotions and coupon codes with their own rules and validity windows, then let them apply automatically or on entry at the register and online. Every redemption is recorded so you can see what each offer returned.',
    category: 'sell',
    icon: Percent,
    modules: ['pos', 'sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Offer Setup',
        description: 'Configure discounts with guardrails and expiry.',
        bullets: ['Coupon code rules', 'Validity windows', 'Discount thresholds'],
      },
      {
        title: 'Redemption Tracking',
        description: 'Tie every redemption back to its offer.',
        bullets: ['Auto & manual apply', 'Redemption tracking', 'Usage limits'],
      },
    ],
  },
  {
    slug: 'loyalty-points-ledger',
    title: 'Loyalty points ledger',
    summary: 'Track every point earned and spent against the sale that moved it.',
    body: 'Each customer carries an auditable points balance that accrues and redeems by your rules. Because entries link to the originating order, you can trace any balance and reconcile the program with confidence.',
    category: 'sell',
    icon: Coins,
    modules: ['loyalty', 'pos'],
    stage: 'ga',
    sections: [
      {
        title: 'Accrual Rules',
        description: 'Earn points on the terms you set.',
        bullets: ['Spend-based accrual', 'Rule configuration', 'Cross-channel earning'],
      },
      {
        title: 'Auditable Balances',
        description: 'Every movement traces to a transaction.',
        bullets: ['Ledger entries', 'Order-linked history', 'Redemption at checkout'],
      },
    ],
  },
  {
    slug: 'membership-tiers',
    title: 'Membership tiers',
    summary: 'Reward top customers with tiers that unlock better pricing and perks.',
    body: 'Segment loyalty members into tiers that carry their own benefits and earning rates. Customers move up on qualifying activity, and their tier follows them across POS and the online store.',
    category: 'sell',
    icon: BadgeCheck,
    modules: ['loyalty'],
    stage: 'ga',
    sections: [
      {
        title: 'Tier Structure',
        description: 'Define levels and what each one earns.',
        bullets: ['Tier thresholds', 'Per-tier benefits', 'Qualifying activity'],
      },
      {
        title: 'Applied Perks',
        description: 'Status travels with the customer everywhere.',
        bullets: ['Tier-based pricing', 'Bonus earning rates', 'Channel-wide recognition'],
      },
    ],
  },
  {
    slug: 'gift-card-management',
    title: 'Gift card management',
    summary: 'Issue stored-value cards redeemable at every register off one balance.',
    body: 'Sell and activate gift cards, then honor them at every location with a single tracked balance. Every load and redemption posts to the ledger, so outstanding liability is always clear.',
    category: 'sell',
    icon: Gift,
    modules: ['loyalty', 'pos'],
    stage: 'ga',
    sections: [
      {
        title: 'Issuance',
        description: 'Sell and activate cards at any touchpoint.',
        bullets: ['Card activation', 'Reloadable balances', 'Bulk issuance'],
      },
      {
        title: 'Redemption',
        description: 'One balance works at every location.',
        bullets: ['Redemption at any register', 'Partial spend', 'Liability tracking'],
      },
    ],
  },
  {
    slug: 'customer-segments',
    title: 'Customer segments',
    summary: 'Group customers by behavior and reuse those segments across sales and marketing.',
    body: 'Build dynamic segments and customer groups from real order and profile data, then target them in promotions, pricing, and loyalty. One definition drives who gets which offer, price, and message.',
    category: 'sell',
    icon: Users,
    modules: ['sales', 'loyalty'],
    stage: 'ga',
    sections: [
      {
        title: 'Segment Building',
        description: 'Define groups from live customer data.',
        bullets: ['Dynamic segments', 'Customer groups', 'Attribute filters'],
      },
      {
        title: 'Reusable Targeting',
        description: 'One segment feeds many decisions.',
        bullets: ['Promotion targeting', 'Group pricing', 'Loyalty targeting'],
      },
    ],
  },
  {
    slug: 'b2b-contracts',
    title: 'B2B contracts & tiers',
    summary:
      'Give wholesale accounts contracted terms and tier pricing that sales applies automatically.',
    body: "Record each wholesale account's contract and pricing tier; sales orders and invoices for that customer pick up the tier discount without manual overrides. Contracts carry their value, dates, and status from draft to active to terminated.",
    category: 'sell',
    icon: Building2,
    modules: ['b2b', 'sales'],
    stage: 'ga',
    sections: [
      {
        title: 'Contract Terms',
        description: 'Serve each account its negotiated deal.',
        bullets: ['Contract price tiers', 'Minimum order amounts', 'Contract value and dates'],
      },
      {
        title: 'Automatic pricing',
        description: 'No one has to remember the deal.',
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
    summary: 'Invoice subscription customers on a schedule without manual re-entry.',
    body: 'Set up subscriptions that issue renewal invoices monthly, quarterly, or annually. Overdue invoices past the grace period hold renewal until they are paid, so recurring revenue and receivables stay in step.',
    category: 'sell',
    icon: CalendarClock,
    modules: ['b2b', 'sales'],
    stage: 'beta',
    sections: [
      {
        title: 'Recurring Setup',
        description: 'Define the cadence and the plan bills itself.',
        bullets: [
          'Monthly, quarterly, or annual cycles',
          'Plan pricing',
          'Automatic renewal invoices',
        ],
      },
      {
        title: 'Lifecycle Control',
        description: 'Manage subscriptions without breaking the books.',
        bullets: ['Pause & resume', 'Renewal invoicing', 'Cancellation handling'],
      },
    ],
  },
  {
    slug: 'cycle-counting',
    title: 'Cycle Counting',
    summary: 'Count a slice of stock daily so full shutdowns and year-end surprises disappear.',
    body: 'Schedule recurring counts by zone, category, or velocity and reconcile discrepancies without freezing the whole warehouse. Every variance is logged with who counted, when, and the adjustment made, so shrinkage patterns surface early.',
    category: 'operate',
    icon: ClipboardList,
    modules: ['inventory'],
    stage: 'ga',
    sections: [
      {
        title: 'Rolling Counts',
        description: 'Break inventory verification into small, continuous batches.',
        bullets: ['Zone-based count queues', 'Velocity-driven scheduling', 'Blind-count option'],
      },
      {
        title: 'Variance Resolution',
        description: 'Turn count gaps into tracked, approved adjustments.',
        bullets: ['Discrepancy flagging', 'Adjustment approval', 'Full audit trail'],
      },
    ],
  },
  {
    slug: 'serial-batch-traceability',
    title: 'Serial & Batch Traceability',
    summary: 'Trace any unit or lot from goods receipt to final delivery in seconds.',
    body: 'Assign serial numbers and batch lots at receipt and carry them through every movement and sale. When a recall or warranty claim hits, you pull the full genealogy of where a unit came from and where it went.',
    category: 'operate',
    icon: GitBranch,
    modules: ['inventory'],
    stage: 'ga',
    sections: [
      {
        title: 'Lifecycle Trace',
        description: 'Follow identifiers across the entire chain of custody.',
        bullets: ['Serial capture at receipt', 'Batch/lot assignment', 'Forward & backward trace'],
      },
      {
        title: 'Recall Readiness',
        description: 'Isolate affected units fast when something goes wrong.',
        bullets: ['Lot-level lookups', 'Affected-unit reports', 'Recall tracing'],
      },
    ],
  },
  {
    slug: 'landed-cost-allocation',
    title: 'Landed Cost Allocation',
    summary: 'Fold freight, duty, and handling into true per-unit cost, not just invoice price.',
    body: 'Distribute shipping, customs, insurance, and handling charges across received items by value, weight, or quantity. Margins reflect what goods actually cost to get on the shelf, so pricing and profitability stay honest.',
    category: 'operate',
    icon: Coins,
    modules: ['inventory', 'purchasing'],
    stage: 'ga',
    sections: [
      {
        title: 'Cost Capture',
        description: 'Attach every incidental charge to the goods it belongs to.',
        bullets: ['Freight & duty entry', 'Insurance & handling fees', 'Multi-cost stacking'],
      },
      {
        title: 'Allocation Rules',
        description: 'Spread costs across lines by the method that fits.',
        bullets: ['By-value distribution', 'By-weight distribution', 'By-quantity distribution'],
      },
    ],
  },
  {
    slug: 'rfq-vendor-quoting',
    title: 'RFQ & Vendor Quoting',
    summary: 'Request quotes from multiple suppliers and compare them side by side.',
    body: 'Send a request for quotation to several vendors for the same items, collect their pricing and terms, and compare on one screen. Award the winning quote and convert it straight into a purchase order.',
    category: 'operate',
    icon: Handshake,
    modules: ['purchasing'],
    stage: 'ga',
    sections: [
      {
        title: 'Quote Requests',
        description: 'Solicit competitive pricing from your supplier base.',
        bullets: ['Multi-vendor RFQs', 'Item & quantity lines', 'Response deadlines'],
      },
      {
        title: 'Award & Convert',
        description: 'Pick a winner and turn it into a live order.',
        bullets: ['Side-by-side compare', 'Quote-to-PO conversion', 'Vendor term capture'],
      },
    ],
  },
  {
    slug: 'goods-receipt-matching',
    title: 'Goods Receipt Matching',
    summary: 'Reconcile what arrived against what you ordered before it counts as stock.',
    body: 'Receive against open purchase orders, flag short, over, or damaged deliveries, and only post matched quantities to inventory. Discrepancies surface at the dock instead of on the invoice weeks later.',
    category: 'operate',
    icon: Container,
    modules: ['purchasing', 'inventory'],
    stage: 'ga',
    sections: [
      {
        title: 'Receipt Matching',
        description: 'Compare delivery against the originating order line by line.',
        bullets: ['PO-line matching', 'Short & over flagging', 'Partial receipts'],
      },
      {
        title: 'Exception Handling',
        description: 'Route problem deliveries before they hit the books.',
        bullets: ['Damage capture', 'Discrepancy notes', 'Hold-for-review'],
      },
    ],
  },
  {
    slug: 'double-entry-general-ledger',
    title: 'Double-Entry General Ledger',
    summary:
      'Every transaction posts to a balanced, auditable ledger tied to your chart of accounts.',
    body: 'The general ledger sits at the center of Linear ERP, recording each journal entry against a structured chart of accounts. Postings from sales, purchases, expenses, and manual journals all land in one balanced book you can drill into by account.',
    category: 'finance',
    icon: BookOpen,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Structured Accounts',
        description: 'Organize your books with a chart of accounts that mirrors your business.',
        bullets: [
          'Hierarchical chart of accounts',
          'Manual & automated journals',
          'Account-level drill-down',
        ],
      },
      {
        title: 'Audit Trail',
        description: 'Trace any balance back to the transactions that created it.',
        bullets: ['Source-linked entries', 'Balanced debit/credit posting', 'Full journal history'],
      },
    ],
  },
  {
    slug: 'bank-reconciliation',
    title: 'Bank Reconciliation',
    summary: 'Match ledger entries to bank activity and clear discrepancies before you close.',
    body: 'Reconcile your recorded cash movements against bank statements to confirm the ledger reflects reality. Unmatched items surface immediately so nothing slips through into a closed period.',
    category: 'finance',
    icon: Banknote,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Match & Clear',
        description: 'Line up book entries against bank activity with confidence.',
        bullets: ['Statement matching', 'Unreconciled item flags', 'Cleared-balance tracking'],
      },
      {
        title: 'Close Readiness',
        description: 'Enter period-end knowing cash is verified.',
        bullets: ['Reconciliation status', 'Adjusting entries', 'Balance confirmation'],
      },
    ],
  },
  {
    slug: 'financial-statements',
    title: 'P&L, Balance Sheet & Cash Flow',
    summary: 'Generate core financial statements straight from the ledger, any time you need them.',
    body: 'Produce a profit and loss statement, balance sheet, trial balance, and cash flow report directly from live ledger data. Because they draw from the same source, statements reconcile to each other without manual stitching.',
    category: 'finance',
    icon: BarChart3,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Core Reports',
        description: 'Every statement finance needs, built from one ledger.',
        bullets: ['Profit & loss', 'Balance sheet', 'Cash flow statement'],
      },
      {
        title: 'Verification',
        description: 'Prove the books balance before you report.',
        bullets: ['Trial balance', 'Period comparisons', 'Account-level detail'],
      },
    ],
  },
  {
    slug: 'invoice-payment-allocation',
    title: 'Invoice Payment Allocation',
    summary: 'Apply receipts and payments to the right invoices, including partials and multiples.',
    body: 'Match incoming receipts and outgoing payments against open invoices with precise allocation. Handle a single payment spread across several invoices, or partial settlements, so balances stay accurate.',
    category: 'finance',
    icon: Receipt,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Precise Matching',
        description: 'Settle invoices exactly as payments arrive.',
        bullets: ['Partial payment support', 'One-to-many allocation', 'Open-balance tracking'],
      },
      {
        title: 'Receipts & Payments',
        description: 'Record money in and out against the right documents.',
        bullets: ['Receipt recording', 'Payment application', 'Credit handling'],
      },
    ],
  },
  {
    slug: 'fiscal-period-close',
    title: 'Fiscal Period Close',
    summary: 'Lock periods to freeze reported numbers and prevent back-dated changes.',
    body: 'Define fiscal periods and close them once results are final, blocking further postings to protected dates. This keeps your reported figures stable and your audit trail intact.',
    category: 'finance',
    icon: CalendarCheck,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Period Control',
        description: 'Draw firm boundaries around each reporting window.',
        bullets: ['Fiscal calendar setup', 'Period locking', 'Back-dating prevention'],
      },
      {
        title: 'Stable Reporting',
        description: 'Keep closed numbers from shifting under you.',
        bullets: ['Frozen balances', 'Post-close adjustments', 'Reopen controls'],
      },
    ],
  },
  {
    slug: 'budget-vs-actual',
    title: 'Budget vs. Actual',
    summary: 'Set budgets and watch spending track against them as transactions post.',
    body: 'Build budgets by account and cost center, then compare them to actuals as the ledger fills in. Variances surface early so you can act before a line item runs over.',
    category: 'finance',
    icon: ClipboardList,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Budget Setup',
        description: 'Plan spending at the level you manage it.',
        bullets: ['Account-level budgets', 'Cost center budgets', 'Period allocations'],
      },
      {
        title: 'Variance Tracking',
        description: 'See over- and under-spend as it happens.',
        bullets: ['Budget-vs-actual view', 'Variance highlighting', 'Committed spend visibility'],
      },
    ],
  },
  {
    slug: 'cash-flow-forecasting',
    title: 'Cash Flow Forecasting',
    summary: 'Project future cash position from receivables, payables, and budgets.',
    body: 'Forecast where cash is heading by combining AR aging, AP obligations, and budgeted activity. Spot tight weeks in advance instead of reacting when the account runs low.',
    category: 'finance',
    icon: CircleDollarSign,
    modules: ['finance'],
    stage: 'beta',
    sections: [
      {
        title: 'Forward View',
        description: 'Model cash position weeks and months ahead.',
        bullets: ['Receivables inflows', 'Payables outflows', 'Budget-driven projections'],
      },
      {
        title: 'Early Warning',
        description: 'Catch shortfalls before they bite.',
        bullets: ['Tight-week flags', 'Scenario adjustments', 'Rolling forecasts'],
      },
    ],
  },
  {
    slug: 'cost-center-accounting',
    title: 'Cost Center Accounting',
    summary: 'Attribute revenue and spend to departments, sites, or teams for true unit economics.',
    body: 'Tag transactions to cost centers so you can see profitability by department, location, or line of business. Reports slice the same ledger by the dimensions you run the business on.',
    category: 'finance',
    icon: Layers,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Dimensional Coding',
        description: 'Tag every entry with the context that matters.',
        bullets: ['Cost center tags', 'Departmental coding', 'Site-level tracking'],
      },
      {
        title: 'Segmented Reporting',
        description: 'Read the ledger by the units you manage.',
        bullets: ['Per-center P&L', 'Spend attribution', 'Cross-center comparison'],
      },
    ],
  },
  {
    slug: 'ar-ap-aging',
    title: 'AR & AP Aging',
    summary: "See exactly what's overdue, and to whom, across receivables and payables.",
    body: "Aging reports bucket open receivables and payables by how long they've been outstanding. Chase the right customers and prioritize the right vendor payments with the numbers in front of you.",
    category: 'finance',
    icon: CalendarClock,
    modules: ['finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Receivables Aging',
        description: 'Know who owes you and for how long.',
        bullets: ['Aging buckets', 'Overdue flags', 'Customer balances'],
      },
      {
        title: 'Payables Aging',
        description: 'Time vendor payments deliberately.',
        bullets: ['Due-date tracking', 'Vendor balances', 'Payment prioritization'],
      },
    ],
  },
  {
    slug: 'fixed-asset-depreciation',
    title: 'Fixed Asset Depreciation',
    summary: 'Register assets and post depreciation to the ledger on a schedule, automatically.',
    body: 'Capitalize fixed assets, assign a depreciation schedule, and let the system post the periodic entries into the general ledger. Book value stays accurate without anyone recalculating it by hand.',
    category: 'finance',
    icon: Building2,
    modules: ['assets', 'finance'],
    stage: 'ga',
    sections: [
      {
        title: 'Asset Register',
        description: 'Keep a complete record of what you own.',
        bullets: ['Asset capitalization', 'Acquisition details', 'Current book value'],
      },
      {
        title: 'Depreciation Runs',
        description: 'Expense assets over their life without manual journals.',
        bullets: ['Depreciation schedules', 'Automatic GL entries', 'Period-by-period tracking'],
      },
    ],
  },
  {
    slug: 'leave-management',
    title: 'Leave & Absence',
    summary: 'Request, approve, and track time off against live balances by leave type.',
    body: 'Employees file leave against defined types and see remaining balances before they submit. Approvals route up the reporting line, and every accrual and deduction stays reconciled so nobody double-books a vacation day.',
    category: 'people',
    icon: CalendarCheck,
    modules: ['hr', 'scheduling'],
    stage: 'ga',
    sections: [
      {
        title: 'Balances & types',
        description: 'Configure distinct leave types with their own accrual and balance rules.',
        bullets: [
          'Per-type balance tracking',
          'Accrual & carryover rules',
          'Real-time remaining days',
        ],
      },
      {
        title: 'Request flow',
        description: 'Move a request from submission to decision without email threads.',
        bullets: ['Self-service requests', 'Reporting-line approvals', 'Calendar visibility'],
      },
    ],
  },
  {
    slug: 'onboarding-checklists',
    title: 'Employee Onboarding',
    summary: 'Guide new hires through role-based documents and tasks with tracked completion.',
    body: 'Each new employee gets a checklist of tasks and documents tied to their role and department. Progress is visible to HR and managers, so nothing stalls between offer and first productive day.',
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
        title: 'Handoff',
        description: 'Carry accepted candidates from recruitment into structured onboarding.',
        bullets: ['Recruitment-to-HR handoff', 'Assigned task owners', 'Completion reporting'],
      },
    ],
  },
  {
    slug: 'org-hierarchy',
    title: 'Org & Reporting Structure',
    summary: 'Model departments and reporting lines that drive approvals everywhere.',
    body: 'Define the org chart once and the platform uses it to route approvals, scope visibility, and roll up reporting. Restructures update reporting lines without touching individual permissions by hand.',
    category: 'people',
    icon: Network,
    modules: ['hr'],
    stage: 'ga',
    sections: [
      {
        title: 'Structure',
        description: 'Lay out departments and manager relationships as living data.',
        bullets: ['Department definitions', 'Manager reporting lines', 'User hierarchy mapping'],
      },
      {
        title: 'Downstream effects',
        description: 'Let the hierarchy power routing and scope automatically.',
        bullets: ['Approval routing', 'Visibility scoping', 'Reporting roll-ups'],
      },
    ],
  },
  {
    slug: 'performance-reviews',
    title: 'Performance & Training',
    summary: 'Set goals, run reviews, and track training courses and compliance.',
    body: 'Managers set goals per employee and run review cycles against them, while HR assigns training courses and tracks enrollments through to completion. Compliance requirements stay visible so no certification lapses unnoticed.',
    category: 'people',
    icon: BadgeCheck,
    modules: ['hr'],
    stage: 'ga',
    sections: [
      {
        title: 'Goals & reviews',
        description: 'Give every employee measurable goals and a review record.',
        bullets: [
          'Per-employee performance goals',
          'Review cycles & ratings',
          'Manager-owned feedback',
        ],
      },
      {
        title: 'Training & compliance',
        description: 'Assign learning and prove requirements are met.',
        bullets: ['Course enrollments', 'Completion tracking', 'Compliance status'],
      },
    ],
  },
  {
    slug: 'payroll-runs',
    title: 'Payroll Runs',
    summary: 'Process a full pay cycle from components to payslips in one pass.',
    body: "Kick off a payroll run and the system assembles each employee's gross-to-net from their salary components, commissions, and deductions. Every run produces auditable payslips that reconcile against finance.",
    category: 'people',
    icon: Banknote,
    modules: ['payroll'],
    stage: 'ga',
    sections: [
      {
        title: 'Run control',
        description: 'Execute a pay period as a single controlled cycle.',
        bullets: ['Period-based runs', 'Component assembly', 'Run-level review'],
      },
      {
        title: 'Outputs',
        description: 'Produce the records employees and finance both need.',
        bullets: ['Per-employee payslips', 'Gross-to-net breakdown', 'Finance reconciliation'],
      },
    ],
  },
  {
    slug: 'salary-components',
    title: 'Salary Components',
    summary: 'Build pay structures from reusable earnings and deduction parts.',
    body: "Compose each employee's compensation from configurable components like base, allowances, and deductions. Change a component definition and it applies consistently across every affected payslip in the next run.",
    category: 'people',
    icon: Coins,
    modules: ['payroll'],
    stage: 'ga',
    sections: [
      {
        title: 'Composition',
        description: 'Assemble pay from named, reusable building blocks.',
        bullets: ['Earnings components', 'Deduction components', 'Per-employee assignment'],
      },
      {
        title: 'Consistency',
        description: 'Keep structures aligned across the workforce.',
        bullets: ['Reusable definitions', 'Bulk application', 'Change propagation'],
      },
    ],
  },
  {
    slug: 'commission-payouts',
    title: 'Commission Payouts',
    summary: 'Turn sales performance into pay that lands in the right run.',
    body: 'Commissions earned on sales flow directly into payroll as a component, so reps get paid what they closed without a manual export. Payouts stay traceable back to the underlying transactions.',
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
    title: 'Applicant Tracking',
    summary: 'Move candidates through a structured hiring pipeline in one place.',
    body: 'Every application lands in a shared pipeline with clear stages and status. Hiring managers advance, reject, or hold candidates without losing history or chasing updates across inboxes.',
    category: 'people',
    icon: UserSearch,
    modules: ['recruitment'],
    stage: 'ga',
    sections: [
      {
        title: 'Pipeline',
        description: 'Track applicants through defined hiring stages.',
        bullets: ['Application intake', 'Stage progression', 'Status per candidate'],
      },
      {
        title: 'Visibility',
        description: 'Give managers a live view without side channels.',
        bullets: ['Shared candidate list', 'Decision history', 'Posting-level rollups'],
      },
    ],
  },
  {
    slug: 'interview-scheduling',
    title: 'Interview Coordination',
    summary: "Schedule and track interviews tied to each candidate's application.",
    body: 'Book interview slots against candidates and keep evaluations attached to the application record. The panel sees when and with whom, and outcomes drive the next pipeline stage.',
    category: 'people',
    icon: CalendarClock,
    modules: ['recruitment', 'scheduling'],
    stage: 'ga',
    sections: [
      {
        title: 'Scheduling',
        description: 'Set up interviews without back-and-forth.',
        bullets: ['Slot booking', 'Panel assignment', 'Candidate-linked records'],
      },
      {
        title: 'Outcomes',
        description: 'Capture results and advance the pipeline.',
        bullets: ['Evaluation capture', 'Stage advancement', 'History retention'],
      },
    ],
  },
  {
    slug: 'timesheet-capture',
    title: 'Timesheets & Approvals',
    summary: 'Capture worked hours and approve them straight into payroll.',
    body: 'Employees log time against shifts and appointments, managers approve, and the approved hours flow into the pay run without re-keying. Discrepancies surface before payroll closes, not after.',
    category: 'people',
    icon: CalendarCheck,
    modules: ['scheduling', 'payroll'],
    stage: 'beta',
    sections: [
      {
        title: 'Capture',
        description: 'Record hours against real scheduled work.',
        bullets: ['Shift-linked entries', 'Appointment time capture', 'Per-employee logs'],
      },
      {
        title: 'Approve & pay',
        description: 'Turn approved time into payroll input.',
        bullets: ['Manager approvals', 'Payroll-ready export', 'Pre-close discrepancy checks'],
      },
    ],
  },
  {
    slug: 'sla-ticket-timers',
    title: 'SLA Ticket Timers',
    summary:
      'Priority-based due times per case that flag tickets nearing breach before customers complain.',
    body: 'Every support case gets a due time set by its priority, and the timer starts the moment the ticket opens. Agents and managers see which cases are approaching breach, so escalation happens ahead of the complaint.',
    category: 'service',
    icon: LifeBuoy,
    modules: ['support'],
    stage: 'ga',
    sections: [
      {
        title: 'Priority Clocks',
        description: 'Each case carries an SLA due time based on its assigned priority.',
        bullets: [
          'Set due times by priority',
          'Start the timer on open',
          'Surface at-risk cases early',
        ],
      },
      {
        title: 'Breach Prevention',
        description: 'Managers catch slipping cases before the SLA window closes.',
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
    title: 'Threaded Case Comments',
    summary:
      'Every reply, note, and handoff stays on one case record instead of scattered across inboxes.',
    body: 'Each support case holds a full comment thread mixing customer-facing replies and internal notes. Any agent picking up the ticket sees the whole conversation and the reasoning behind prior decisions.',
    category: 'service',
    icon: Headphones,
    modules: ['support'],
    stage: 'ga',
    sections: [
      {
        title: 'One Conversation',
        description: 'All communication for an issue lives on the case, not in email.',
        bullets: ['Post public replies', 'Add private internal notes', 'Keep full handoff history'],
      },
      {
        title: 'Faster Handoffs',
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
    title: 'Order-Linked Support',
    summary: "Open each ticket against the customer's real orders, returns, and stock in one view.",
    body: 'Because support runs inside the same ERP as sales and inventory, a case links directly to the order it concerns. Agents settle refund, delivery, and stock questions without switching systems or guessing.',
    category: 'service',
    icon: Receipt,
    modules: ['support'],
    stage: 'ga',
    sections: [
      {
        title: 'Full Context',
        description: 'The order behind a complaint is one click from the ticket.',
        bullets: [
          'Link cases to orders',
          'View purchase history inline',
          'Check stock and returns',
        ],
      },
      {
        title: 'Faster Resolution',
        description: 'Agents act on real records instead of copied screenshots.',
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
    title: 'Help-Desk Articles',
    summary:
      'Publish searchable articles that deflect repeat questions and shorten agent handle time.',
    body: 'Write and categorize help-desk articles in a library that customers and agents both search. Turning a solved case into an article means the next identical question answers itself.',
    category: 'service',
    icon: BookOpen,
    modules: ['knowledge', 'support'],
    stage: 'ga',
    sections: [
      {
        title: 'Self-Service',
        description: 'Customers find an answer before they open a ticket.',
        bullets: [
          'Categorize by topic',
          'Search the full text',
          'Publish customer-facing articles',
        ],
      },
      {
        title: 'Agent Assist',
        description: 'Agents reply faster by linking vetted articles into cases.',
        bullets: ['Attach articles to cases', 'Reuse approved answers', 'Update articles in place'],
      },
    ],
  },
  {
    slug: 'api-documentation-hub',
    title: 'API Documentation Hub',
    summary:
      'Give developers versioned API references and integration guides in your knowledge base.',
    body: 'Publish API references and integration guides in the same knowledge base as your help content. Developers self-serve the endpoints and examples they need without a support round-trip.',
    category: 'service',
    icon: FileText,
    modules: ['knowledge'],
    stage: 'ga',
    sections: [
      {
        title: 'Developer Docs',
        description: 'Reference material lives beside the help content it complements.',
        bullets: ['Publish endpoint references', 'Add integration guides', 'Organize by topic'],
      },
      {
        title: 'Kept Current',
        description: 'Docs edit and republish in place so integrators trust them.',
        bullets: ['Edit and republish fast', 'Search across all docs', 'Link docs into cases'],
      },
    ],
  },
  {
    slug: 'capacity-aware-bookings',
    title: 'Capacity-Aware Bookings',
    summary: 'Book appointments and reservations against real capacity so nothing overbooks.',
    body: 'Every booking checks service capacities and table layouts before it confirms. Tables, rooms, and slots fill to their true limit without the double-bookings a paper diary invites.',
    category: 'service',
    icon: CalendarCheck,
    modules: ['bookings'],
    stage: 'ga',
    sections: [
      {
        title: 'Live Availability',
        description: 'Availability reflects real capacity, not guesswork.',
        bullets: ['Model service capacities', 'Map table layouts', 'Block slots when full'],
      },
      {
        title: 'Clean Scheduling',
        description: 'Reservations and appointments stay conflict-free.',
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
    title: 'Bookable Services',
    summary: 'Define the services customers can reserve, each with its own duration and resources.',
    body: 'Set up a catalog of bookable services so customers reserve exactly what you offer. Each service maps to the duration and resources it consumes, keeping the schedule accurate as demand shifts.',
    category: 'service',
    icon: CalendarClock,
    modules: ['bookings'],
    stage: 'ga',
    sections: [
      {
        title: 'Service Setup',
        description: 'Model what can be booked and how long it runs.',
        bullets: [
          'Define bookable services',
          'Set a duration per service',
          'Tie services to resources',
        ],
      },
      {
        title: 'Accurate Slots',
        description: 'Availability reflects what each booking actually consumes.',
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
    title: 'Events & Ticketing',
    summary: 'Run events with sessions, typed tickets, and issued admissions tracked end to end.',
    body: 'Create events and event sessions, configure ticket types with their own pricing, and track every issued ticket. Admissions stay reconciled from sale through door check-in.',
    category: 'service',
    icon: Ticket,
    modules: ['bookings'],
    stage: 'ga',
    sections: [
      {
        title: 'Event Structure',
        description: 'Build events with the sessions and ticket tiers you sell.',
        bullets: ['Create events and sessions', 'Configure ticket types', 'Set per-tier pricing'],
      },
      {
        title: 'Admissions',
        description: 'Every issued ticket is tracked through to the door.',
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
    title: 'Configurable Dashboards',
    summary:
      'Assemble live operational dashboards from a widget library, tailored per role and location.',
    body: 'Drag KPI tiles, charts, and lists onto a canvas and pin the view each team should open on. Widgets pull live from POS, inventory, finance, and HR, and every metric drills down to the underlying transactions. Save distinct layouts per role so a store manager and a CFO each land on what matters to them.',
    category: 'platform',
    icon: BarChart3,
    modules: ['analytics'],
    stage: 'ga',
    sections: [
      {
        title: 'Widget library',
        description: 'Compose the view without touching a report builder.',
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
    title: 'Pivot & Transaction Reports',
    summary: 'Slice any transaction dataset across dimensions and export the exact cut you need.',
    body: 'Group, filter, and pivot sales, inventory movements, and ledger entries without writing SQL. Reorder dimensions on the fly to answer new questions, then export the result or feed it into a scheduled send. Saved report definitions keep month-end consistent across the team.',
    category: 'platform',
    icon: FileText,
    modules: ['analytics'],
    stage: 'ga',
    sections: [
      {
        title: 'Flexible slicing',
        description: 'Reshape the data until it answers the question.',
        bullets: ['Multi-dimension pivots', 'On-the-fly regrouping', 'Saved report definitions'],
      },
      {
        title: 'Export & share',
        description: 'Get the cut out of the system cleanly.',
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
    title: 'Inventory Forecasting Tools',
    summary: 'Surface overstock and dead stock signals before they tie up cash.',
    body: 'Stock movement reports across locations flag SKUs that are aging or moving off-pattern, so you get a ranked list of what needs attention and why. AI-assisted anomaly detection is on the roadmap; today this turns inventory reporting into a daily signal without waiting on a monthly reconciliation.',
    category: 'platform',
    icon: Sparkles,
    modules: ['analytics'],
    stage: 'beta',
    sections: [
      {
        title: 'Anomaly detection (roadmap)',
        description: 'Rules-based flags today; model-assisted detection is coming.',
        bullets: ['Aging-stock flags', 'Off-pattern movement alerts', 'Ranked attention list'],
      },
      {
        title: 'Cash impact',
        description: 'Tie every flag back to money.',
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
    title: 'Demand Forecasting',
    summary: 'Project future demand from your own sales history to plan buys and staffing.',
    body: 'Forecasts learn from your transaction history, seasonality, and location mix to project what will sell and when. Buyers size purchase orders from the numbers; managers plan labor against them. The model updates as fresh sales land, so the forecast stays honest.',
    category: 'platform',
    icon: BarChart3,
    modules: ['analytics'],
    stage: 'beta',
    sections: [
      {
        title: 'Forecast inputs',
        description: 'Grounded in your actual history, not generic curves.',
        bullets: ['Seasonality modeling', 'Per-location demand', 'Continuous retraining'],
      },
      {
        title: 'Planning outputs',
        description: 'Turn projections into decisions.',
        bullets: ['Suggested order quantities', 'Labor planning inputs', 'Per-SKU demand curves'],
      },
    ],
  },
  {
    slug: 'visual-workflow-canvas',
    title: 'Visual Workflow Canvas',
    summary: 'Wire triggers, conditions, and actions across modules on a no-code canvas.',
    body: 'Lay out multi-step automations visually, connecting a trigger in one module to actions in another. The flow reads clearly enough that non-developers can review and adjust it, while a logic editor handles conditional branches. What used to need a script now takes an afternoon.',
    category: 'platform',
    icon: Workflow,
    modules: ['workflow'],
    stage: 'ga',
    sections: [
      {
        title: 'Compose visually',
        description: 'Design the flow as a diagram anyone can follow.',
        bullets: ['Drag-and-drop nodes', 'Cross-module triggers', 'Conditional branching'],
      },
      {
        title: 'Logic editor',
        description: 'Handle the tricky cases without code.',
        bullets: ['Expression conditions', 'Variable mapping', 'Reusable sub-flows'],
      },
    ],
  },
  {
    slug: 'automation-templates',
    title: 'Automation Templates',
    summary: 'Start from prebuilt automation recipes for common retail and finance flows.',
    body: 'A template library covers the automations most operators want first, from restock reminders to invoice follow-ups. Clone one, point it at your data, and adjust the steps rather than building from a blank canvas. New teams get value on day one instead of week three.',
    category: 'platform',
    icon: Layers,
    modules: ['workflow'],
    stage: 'ga',
    sections: [
      {
        title: 'Prebuilt recipes',
        description: 'Skip the blank-canvas problem.',
        bullets: [
          'Restock and reorder flows',
          'Invoice follow-up chains',
          'Alert-and-notify patterns',
        ],
      },
      {
        title: 'Customize fast',
        description: 'Make the template yours.',
        bullets: ['One-click clone', 'Editable step logic', 'Save as new template'],
      },
    ],
  },
  {
    slug: 'approval-routing',
    title: 'Approval Routing',
    summary:
      'Route requests through multi-stage sign-off with rules on amount, role, and location.',
    body: 'Define who approves what by value threshold, requesting role, or location, and let the workflow engine route each request to the right desk. Approvers act from notifications, and nothing advances until the required stages clear. The chain is fully logged for audit.',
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
        title: 'Sign-off & audit',
        description: 'Keep control and a paper trail.',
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
    title: 'Execution History',
    summary: 'See every automation run, its inputs, outputs, and failures in one traceable log.',
    body: 'Each workflow execution is recorded with its trigger, the data it touched, and its result. When something misfires you can open the exact run, read the step outputs, and see where it stopped. Debugging automations becomes reading a log, not guessing.',
    category: 'platform',
    icon: ClipboardList,
    modules: ['workflow'],
    stage: 'ga',
    sections: [
      {
        title: 'Run visibility',
        description: 'Every execution is on the record.',
        bullets: [
          'Per-run step outputs',
          'Trigger and input capture',
          'Success and failure status',
        ],
      },
      {
        title: 'Fast debugging',
        description: 'Find the broken step in seconds.',
        bullets: ['Failure-point isolation', 'Full observability log', 'Failure notifications'],
      },
    ],
  },
  {
    slug: 'webhooks-events',
    title: 'Webhooks & Events',
    summary: 'Push real-time events to any external system the moment they happen.',
    body: 'Subscribe external services to the events you care about and Linear ERP fires an outbound webhook as they occur, keeping downstream systems in sync without polling. Delivery status and retries make the pipe reliable enough to build on. It is the fastest way to react to what happens inside the platform.',
    category: 'platform',
    icon: Zap,
    modules: ['integrations', 'workflow'],
    stage: 'ga',
    sections: [
      {
        title: 'Event delivery',
        description: 'React the instant something changes.',
        bullets: ['Event subscriptions', 'Real-time outbound push', 'Delivery retries'],
      },
      {
        title: 'Reliability',
        description: 'Build on it with confidence.',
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
    title: 'REST API Hub',
    summary: 'Build against a documented, schema-backed API surface with scoped keys.',
    body: "The API documentation lists every endpoint with its schema, so developers know exactly what to send and what they will get back. Scoped API keys grant precise access, and multi-tenant row-level-security keeps each workspace's data walled off. It is a clean surface for internal tools and partner integrations alike.",
    category: 'platform',
    icon: Plug,
    modules: ['integrations'],
    stage: 'ga',
    sections: [
      {
        title: 'Documented surface',
        description: 'Know the contract before you write a line.',
        bullets: [
          'Endpoint reference with schemas',
          'Request and response shapes',
          'Bulk import and export',
        ],
      },
      {
        title: 'Secure access',
        description: 'Grant exactly what each caller needs.',
        bullets: ['Scoped API keys', 'Row-level tenant isolation', 'Per-key permissions'],
      },
    ],
  },
  {
    slug: 'edge-functions',
    title: 'Edge Functions',
    summary: 'Run custom server-side logic on your data without standing up infrastructure.',
    body: 'Deploy lightweight functions that run inside the platform to transform data, enforce custom rules, or bridge to external services. They execute close to your data with tenant isolation intact, so you extend Linear ERP without hosting a separate backend. Ship custom behavior in hours, not a sprint.',
    category: 'platform',
    icon: Cpu,
    modules: ['integrations'],
    stage: 'beta',
    sections: [
      {
        title: 'Custom logic',
        description: "Extend the platform where your rules don't fit a toggle.",
        bullets: ['Server-side functions', 'Data transformation hooks', 'External service bridges'],
      },
      {
        title: 'No infrastructure',
        description: 'Skip the ops overhead.',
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
