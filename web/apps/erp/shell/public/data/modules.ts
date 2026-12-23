import {
  Banknote,
  BarChart3,
  BookOpen,
  Building2,
  CalendarCheck,
  CalendarClock,
  Gift,
  Landmark,
  LifeBuoy,
  Package,
  Plug,
  Receipt,
  ShoppingBag,
  ShoppingCart,
  UserSearch,
  Users,
  Wallet,
  Workflow,
  type LucideIcon,
} from 'lucide-react';
import { findBySlug } from './slugUtils';
import { PUBLIC_CATEGORIES, type PublicCategoryKey } from './categories';
import type { PublicScreenKey } from './screens';

export interface PublicModuleDefinition {
  id: string;
  slug: string;
  pageName: string;
  label: string;
  icon: LucideIcon;
  category: PublicCategoryKey;
  tagline: string;
  description: string;
  /** Real screenshot shown on the app page. */
  screen: PublicScreenKey;
  relatedModuleIds: string[];
  highlights: string[];
  featured?: boolean;
  sections: Array<{
    title: string;
    description: string;
    bullets: string[];
  }>;
}

export const PUBLIC_MODULES: PublicModuleDefinition[] = [
  {
    id: 'pos',
    slug: 'pos',
    pageName: 'PublicPos',
    label: 'Point of Sale',
    icon: ShoppingCart,
    category: 'sell',
    tagline: 'Take payments and balance the till',
    description:
      'Check out customers even when the connection drops. At the end of the shift, compare cash counts, tips, and sales with the register totals.',
    screen: 'pos',
    relatedModuleIds: ['sales', 'loyalty', 'b2b'],
    highlights: ['Offline checkout', 'Drawer reconciliation', 'Returns and refunds'],
    featured: true,
    sections: [
      {
        title: 'Checkout and payments',
        description:
          'Split a sale across payment methods, accept partial payments, or redeem a gift card.',
        bullets: ['Split & partial payments', 'Tip capture at close', 'Gift card redemption'],
      },
      {
        title: 'Cash drawer and shift reports',
        description:
          'Count cash at the start and end of each shift and review differences by cashier.',
        bullets: ['Opening and closing counts', 'Variance flagging', 'Per-cashier shift reports'],
      },
    ],
  },
  {
    id: 'sales',
    slug: 'sales',
    pageName: 'PublicSales',
    label: 'Sales',
    icon: Receipt,
    category: 'sell',
    tagline: 'Turn quotes into orders and invoices',
    description:
      "Use the customer's price list to prepare a quote, then carry the agreed prices through to the invoice.",
    screen: 'sales',
    relatedModuleIds: ['pos', 'loyalty', 'b2b'],
    highlights: ['Quotes to orders', 'Tiered price lists', 'Links for customers'],
    sections: [
      {
        title: 'Quotes and orders',
        description: 'Convert an approved quote into an order and track its invoice.',
        bullets: ['Quotation drafting', 'One-click order conversion', 'Order-to-invoice tracking'],
      },
      {
        title: 'Customer pricing',
        description: 'Apply agreed prices, volume discounts, and approved pricing rules.',
        bullets: ['Customer price lists', 'Volume & tier pricing', 'Approved discount rules'],
      },
      {
        title: 'For your customers, without an account',
        description:
          'Email a document with a link that opens it. A customer page shows one customer their own invoices, orders, purchases, points, and support requests.',
        bullets: [
          'Quotations accepted or declined online',
          'Invoices that say how to pay you',
          'A customer page opened by a one-time link',
        ],
      },
    ],
  },
  {
    id: 'b2b',
    slug: 'b2b',
    pageName: 'PublicB2B',
    label: 'B2B & Subscriptions',
    icon: Building2,
    category: 'sell',
    tagline: 'Wholesale contracts and recurring billing',
    description:
      'Set prices and minimum orders for wholesale customers. For subscriptions, schedule monthly, quarterly, or annual invoices.',
    screen: 'b2b',
    relatedModuleIds: ['pos', 'sales', 'loyalty'],
    highlights: ['B2B contracts', 'Tier pricing', 'Subscription billing (beta)'],
    sections: [
      {
        title: 'B2B contracts',
        description: 'Set the terms for each wholesale account.',
        bullets: [
          'Contracts per customer',
          'Volume discounts on sales orders',
          'Minimum order amounts',
        ],
      },
      {
        title: 'Subscriptions (beta)',
        description: 'Set a billing schedule and track renewals and overdue payments.',
        bullets: [
          'Renewal invoices on schedule',
          'Grace period and overdue tracking',
          'Pause, resume, and cancel',
        ],
      },
    ],
  },
  {
    id: 'loyalty',
    slug: 'loyalty',
    pageName: 'PublicLoyalty',
    label: 'Loyalty & Gift Cards',
    icon: Gift,
    category: 'sell',
    tagline: 'Reward repeat purchases',
    description:
      'Track points and membership tiers for each customer. Issue gift cards and check the remaining balance at checkout.',
    screen: 'loyalty',
    relatedModuleIds: ['pos', 'sales', 'b2b'],
    highlights: ['Points balances', 'Membership tiers', 'Gift card balances'],
    sections: [
      {
        title: 'Loyalty program',
        description: 'Set rules for earning points and let customers redeem them at checkout.',
        bullets: ['Point accrual rules', 'Tiered membership', 'Redemption at checkout'],
      },
      {
        title: 'Gift cards',
        description: 'Track each card from issue through redemption.',
        bullets: ['Card issuance', 'Cross-channel redemption', 'Balance & ledger audit'],
      },
    ],
  },
  {
    id: 'inventory',
    slug: 'inventory',
    pageName: 'PublicInventory',
    label: 'Inventory',
    icon: Package,
    category: 'operate',
    tagline: 'Track stock across warehouses',
    description:
      'See how much stock each location holds. Record transfers, count inventory, and trace items by barcode, serial number, or batch.',
    screen: 'products',
    relatedModuleIds: ['purchasing', 'sales', 'analytics'],
    highlights: ['Serial and batch tracking', 'Landed cost valuation', 'Transfers & adjustments'],
    featured: true,
    sections: [
      {
        title: 'Stock counts and transfers',
        description:
          'Compare physical counts with recorded quantities and review stock adjustments.',
        bullets: [
          'Cycle and full stock counts',
          'Adjustments with audit trail',
          'Inter-location stock transfers',
        ],
      },
      {
        title: 'Item tracking and valuation',
        description:
          'Trace items from receipt to sale and include freight and other costs in their value.',
        bullets: [
          'Barcode, serial & batch IDs',
          'Unit-of-measure conversions',
          'Landed cost per unit',
        ],
      },
    ],
  },
  {
    id: 'purchasing',
    slug: 'purchasing',
    pageName: 'PublicPurchasing',
    label: 'Purchasing',
    icon: ShoppingBag,
    category: 'operate',
    tagline: 'Compare quotes and track deliveries',
    description:
      'Request supplier quotes, approve purchase orders, and check deliveries against the quantities ordered.',
    screen: 'purchasing',
    relatedModuleIds: ['inventory', 'finance', 'analytics'],
    highlights: ['Supplier quotes', 'Goods receipts', 'Vendor contracts'],
    sections: [
      {
        title: 'Supplier quotes',
        description: 'Compare prices and contract terms before placing an order.',
        bullets: [
          'Requests for quotes from multiple suppliers',
          'Side-by-side quote comparison',
          'Supplier contract terms',
        ],
      },
      {
        title: 'Goods receipts',
        description: 'Record full or partial deliveries against the original purchase order.',
        bullets: ['Goods receipt matching', 'Partial-receipt handling', 'Supplier records'],
      },
    ],
  },
  {
    id: 'finance',
    slug: 'finance',
    pageName: 'PublicFinance',
    label: 'Finance',
    icon: Wallet,
    category: 'finance',
    tagline: 'Reconcile accounts and close the books',
    description:
      'Post journal entries, match bank transactions, and review the trial balance. Generate income statements, balance sheets, and cash flow statements from the ledger.',
    screen: 'finance',
    relatedModuleIds: ['tax', 'assets', 'analytics'],
    highlights: ['General ledger', 'Bank reconciliation', 'Financial statements'],
    featured: true,
    sections: [
      {
        title: 'General ledger and period close',
        description: 'Check the trial balance and lock the period when the accounts are ready.',
        bullets: [
          'Chart of accounts & journals',
          'Fiscal period locking',
          'Trial balance on demand',
        ],
      },
      {
        title: 'Receivables and payables',
        description: 'See which customer and supplier invoices are overdue and by how long.',
        bullets: ['Aging reports', 'Payment allocation', 'Bank reconciliation'],
      },
    ],
  },
  {
    id: 'tax',
    slug: 'tax',
    pageName: 'PublicTax',
    label: 'Tax',
    icon: Landmark,
    category: 'finance',
    tagline: 'Set tax rates by location',
    description:
      'Configure rates for sales, purchases, and invoices. Compare the tax collected with the amount payable for each reporting period.',
    screen: 'tax',
    relatedModuleIds: ['finance', 'assets', 'analytics'],
    highlights: ['Tax rates & zones', 'Automatic application', 'Period reports'],
    sections: [
      {
        title: 'Tax rates and zones',
        description: 'Set rules by location and transaction type.',
        bullets: ['Zone-based rate rules', 'Multiple tax rates', 'Inclusive & exclusive pricing'],
      },
      {
        title: 'Tax reporting',
        description: 'Review period totals and export tax records for filing.',
        bullets: ['Tax collected and tax payable', 'Period tax summaries', 'Tax data exports'],
      },
    ],
  },
  {
    id: 'assets',
    slug: 'assets',
    pageName: 'PublicAssets',
    label: 'Fixed Assets',
    icon: Building2,
    category: 'finance',
    tagline: 'Track purchases, depreciation, and disposals',
    description:
      'Register assets, schedule depreciation, and review each asset’s book value and transaction history.',
    screen: 'assets',
    relatedModuleIds: ['finance', 'tax', 'analytics'],
    highlights: ['Fixed asset register', 'Depreciation schedules', 'Asset disposal'],
    sections: [
      {
        title: 'Asset accounting',
        description: 'Post scheduled depreciation to the ledger.',
        bullets: [
          'Fixed asset register',
          'Depreciation schedules',
          'Automatic depreciation entries',
        ],
      },
      {
        title: 'Asset disposal',
        description: 'Record a disposal and post the resulting gain or loss.',
        bullets: ['Asset acquisition', 'Asset categories', 'Disposal with gain/loss posting'],
      },
    ],
  },
  {
    id: 'hr',
    slug: 'hr',
    pageName: 'PublicHr',
    label: 'HR',
    icon: Users,
    category: 'people',
    tagline: 'Manage employee records and time off',
    description:
      'Organize employees by department and manager. Track leave, attendance, training, and benefits alongside each employee’s record.',
    screen: 'people',
    relatedModuleIds: ['payroll', 'recruitment', 'scheduling'],
    highlights: ['Org chart', 'Leave & attendance', 'Reviews & training'],
    featured: true,
    sections: [
      {
        title: 'Employee directory',
        description: 'Keep reporting lines and access permissions up to date as teams change.',
        bullets: ['Employee and department records', 'Organization chart', 'Roles and permissions'],
      },
      {
        title: 'Reviews, training, and benefits',
        description: 'Set review goals, check training progress, and manage benefits enrollment.',
        bullets: [
          'Performance goals & reviews',
          'Training courses & compliance',
          'Leave, attendance & benefits enrollment',
        ],
      },
    ],
  },
  {
    id: 'payroll',
    slug: 'payroll',
    pageName: 'PublicPayroll',
    label: 'Payroll',
    icon: Banknote,
    category: 'people',
    tagline: 'Calculate pay and issue payslips',
    description:
      'Set up earnings and deductions, review commissions and benefits, and prepare payslips for each pay period.',
    screen: 'payroll',
    relatedModuleIds: ['hr', 'recruitment', 'scheduling'],
    highlights: ['Payroll runs', 'Salary components', 'Payslip generation'],
    sections: [
      {
        title: 'Payroll runs',
        description: 'Review pay for each employee before issuing payslips.',
        bullets: [
          'Configurable salary components',
          'Scheduled payroll runs',
          'Per-employee payslips',
        ],
      },
      {
        title: 'Earnings and deductions',
        description: 'Include commissions and benefit deductions when calculating take-home pay.',
        bullets: ['Commission payouts', 'Benefit-plan deductions', 'Attendance-linked adjustments'],
      },
    ],
  },
  {
    id: 'recruitment',
    slug: 'recruitment',
    pageName: 'PublicRecruitment',
    label: 'Recruitment',
    icon: UserSearch,
    category: 'people',
    tagline: 'Track applicants from job posting to onboarding',
    description:
      'Publish openings, review applications, and schedule interviews. See where each candidate stands before making an offer.',
    screen: 'recruitment',
    relatedModuleIds: ['hr', 'payroll', 'scheduling'],
    highlights: ['Job postings', 'Application tracking', 'Interview scheduling'],
    sections: [
      {
        title: 'Job postings and applications',
        description: 'Collect applications and track their status for each open role.',
        bullets: [
          'Job posting management',
          'Application intake & status',
          'Candidate pipeline stages',
        ],
      },
      {
        title: 'Interviews and onboarding',
        description:
          'Coordinate interviews and begin onboarding when a candidate accepts an offer.',
        bullets: ['Interview scheduling', 'Evaluation tracking', 'Handoff to onboarding'],
      },
    ],
  },
  {
    id: 'scheduling',
    slug: 'scheduling',
    pageName: 'PublicScheduling',
    label: 'Staff Scheduling',
    icon: CalendarClock,
    category: 'people',
    tagline: 'Plan shifts and approve hours',
    description:
      'Build schedules around appointments and staffing needs. Review timesheets before sending approved hours to payroll.',
    screen: 'scheduling',
    relatedModuleIds: ['hr', 'payroll', 'recruitment'],
    highlights: ['Shift rosters', 'Timesheets (beta)', 'Appointments'],
    sections: [
      {
        title: 'Shift coverage',
        description: 'Assign people to locations and publish the shift schedule.',
        bullets: ['Shift roster building', 'Schedule publishing', 'Appointment scheduling'],
      },
      {
        title: 'Timesheets (beta)',
        description: 'Review recorded hours and export approved time for payroll.',
        bullets: ['Timesheet capture', 'Approval workflows', 'Payroll-ready hour export'],
      },
    ],
  },
  {
    id: 'support',
    slug: 'support',
    pageName: 'PublicSupport',
    label: 'Support',
    icon: LifeBuoy,
    category: 'service',
    tagline: 'Track customer requests and response deadlines',
    description:
      'Assign support tickets by priority, follow each conversation, and check related orders and returns while you reply.',
    screen: 'support',
    relatedModuleIds: ['knowledge', 'bookings'],
    highlights: ['Response deadlines', 'Threaded case comments', 'Order-linked tickets'],
    sections: [
      {
        title: 'Ticket management',
        description:
          'Set deadlines by priority and keep public replies and internal notes on the same ticket.',
        bullets: [
          'Open and route support cases',
          'Set SLA due times by priority',
          'Add public replies and internal notes',
        ],
      },
      {
        title: 'Order history',
        description: 'Review orders, returns, and available stock while helping a customer.',
        bullets: [
          'Link cases to orders and returns',
          'Read purchase history on the ticket',
          'Escalate to the right team',
        ],
      },
    ],
  },
  {
    id: 'knowledge',
    slug: 'knowledge',
    pageName: 'PublicKnowledge',
    label: 'Knowledge Base',
    icon: BookOpen,
    category: 'service',
    tagline: 'Publish searchable help articles',
    description:
      'Organize help articles and developer guides by topic. Link relevant answers to support tickets so agents can reuse them.',
    screen: 'knowledge',
    relatedModuleIds: ['support', 'bookings'],
    highlights: ['Help articles', 'Versioned API docs', 'Full-text search'],
    sections: [
      {
        title: 'Article library',
        description: 'Write, categorize, and publish answers to common questions.',
        bullets: [
          'Write help articles',
          'Organize by topic and category',
          'Search the full knowledge base',
        ],
      },
      {
        title: 'Developer documentation',
        description: 'Publish API references and integration guides alongside help articles.',
        bullets: [
          'Publish structured API docs',
          'Link articles to support tickets',
          'Edit and republish in place',
        ],
      },
    ],
  },
  {
    id: 'bookings',
    slug: 'bookings',
    pageName: 'PublicBookings',
    label: 'Bookings & Events',
    icon: CalendarCheck,
    category: 'service',
    tagline: 'Manage reservations, appointments, and tickets',
    description:
      'Check capacity before booking a service, reserving a table, or selling tickets for an event.',
    screen: 'bookings',
    relatedModuleIds: ['support', 'knowledge'],
    highlights: ['Reservation calendar', 'Available time slots', 'Event ticketing'],
    sections: [
      {
        title: 'Reservations and appointments',
        description: 'Set service durations, table layouts, and available time slots.',
        bullets: [
          'Schedule appointments and reservations',
          'Map table layouts and capacity',
          'Define bookable services and durations',
        ],
      },
      {
        title: 'Events and tickets',
        description: 'Schedule sessions, set ticket prices, and track admissions.',
        bullets: [
          'Create events and event sessions',
          'Configure ticket types and pricing',
          'Track issued tickets at the door',
        ],
      },
    ],
  },
  {
    id: 'analytics',
    slug: 'analytics',
    pageName: 'PublicAnalytics',
    label: 'Reports & Dashboards',
    icon: BarChart3,
    category: 'platform',
    tagline: 'Compare sales, stock, and financial results',
    description:
      'Build dashboards for each team or location, review transactions, and use sales history to forecast demand.',
    screen: 'analytics',
    relatedModuleIds: ['workflow', 'integrations'],
    highlights: ['Configurable dashboards', 'Pivot reporting', 'Demand forecasting (beta)'],
    featured: true,
    sections: [
      {
        title: 'Dashboards and key metrics',
        description: 'Choose the metrics each team needs and save views by role or location.',
        bullets: [
          'Drag-and-drop widget library',
          'Live KPI tiles with drill-down',
          'Saved views per role and location',
        ],
      },
      {
        title: 'Reports and forecasts',
        description: 'Group transactions in pivot tables and review stock and demand forecasts.',
        bullets: [
          'Pivot and transaction reports',
          'Demand and inventory forecasts (beta)',
          'Configurable stock threshold alerts',
        ],
      },
    ],
  },
  {
    id: 'workflow',
    slug: 'workflow',
    pageName: 'PublicWorkflow',
    label: 'Workflows',
    icon: Workflow,
    category: 'platform',
    tagline: 'Automate approvals and notifications',
    description:
      'Choose what starts a workflow, add conditions, and assign actions. Use the run history to see which steps succeeded or failed.',
    screen: 'workflow',
    relatedModuleIds: ['analytics', 'integrations'],
    highlights: ['Visual canvas', 'Approval routing', 'Execution history'],
    sections: [
      {
        title: 'Workflow editor',
        description: 'Start with a template or build a workflow by connecting steps on the canvas.',
        bullets: [
          'Drag-and-drop workflow canvas',
          'Conditional logic editor',
          'Prebuilt automation templates',
        ],
      },
      {
        title: 'Approvals and run history',
        description: 'Review approval steps and check when a workflow ran or failed.',
        bullets: [
          'Multi-stage approval routing',
          'Workflow run history',
          'Notifications on trigger and failure',
        ],
      },
    ],
  },
  {
    id: 'integrations',
    slug: 'integrations',
    pageName: 'PublicIntegrations',
    label: 'Integrations & API',
    icon: Plug,
    category: 'platform',
    tagline: 'Connect Linear ERP to other systems',
    description:
      'Use the REST API to exchange records and signed webhooks to notify other systems when data changes.',
    screen: 'integrations',
    relatedModuleIds: ['analytics', 'workflow'],
    highlights: ['REST API', 'Webhooks', 'Edge functions (beta)'],
    sections: [
      {
        title: 'API and developer tools',
        description: 'Review the API documentation and set permissions for each key.',
        bullets: [
          'API endpoints and schemas',
          'Scoped API key management',
          'Edge functions for custom logic (beta)',
        ],
      },
      {
        title: 'Events and automation',
        description: 'Send and receive signed events and review delivery attempts.',
        bullets: [
          'Signed outbound event webhooks',
          'Signed inbound workflow triggers',
          'Delivery retries and history',
        ],
      },
    ],
  },
];

export function getModuleBySlug(slug: string): PublicModuleDefinition | undefined {
  return findBySlug(PUBLIC_MODULES, slug);
}

export function getModuleById(id: string): PublicModuleDefinition | undefined {
  return PUBLIC_MODULES.find((m) => m.id === id);
}

export function getRelatedModules(moduleId: string): PublicModuleDefinition[] {
  const mod = getModuleById(moduleId);
  if (!mod) return [];
  return mod.relatedModuleIds
    .map((id) => getModuleById(id))
    .filter((m): m is PublicModuleDefinition => m != null);
}

function getModulesByCategory(category: PublicCategoryKey): PublicModuleDefinition[] {
  return PUBLIC_MODULES.filter((m) => m.category === category);
}

export interface PublicModuleCategoryGroup {
  key: PublicCategoryKey;
  label: string;
  blurb: string;
  modules: PublicModuleDefinition[];
}

export function getModulesGroupedByCategory(): PublicModuleCategoryGroup[] {
  return PUBLIC_CATEGORIES.map((c) => ({
    key: c.key,
    label: c.label,
    blurb: c.blurb,
    modules: getModulesByCategory(c.key),
  })).filter((g) => g.modules.length > 0);
}
