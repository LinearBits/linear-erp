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
    tagline: 'Ring sales anywhere, even offline',
    description:
      'A register that keeps checking out customers when the connection drops, then reconciles drawers, tips, and shifts back to finance at close.',
    screen: 'pos',
    relatedModuleIds: ['sales', 'loyalty', 'b2b'],
    highlights: ['Offline checkout', 'Drawer reconciliation', 'Returns & RMA'],
    featured: true,
    sections: [
      {
        title: 'Checkout Floor',
        description:
          'Everything a cashier needs to move the line fast and take payment any way the customer wants.',
        bullets: ['Split & partial payments', 'Tip capture at close', 'Gift card redemption'],
      },
      {
        title: 'Shift & Cash Control',
        description:
          'Close every shift with counted cash, tips, and variances tied straight to the books.',
        bullets: ['Open & close drawer counts', 'Variance flagging', 'Per-cashier shift reports'],
      },
    ],
  },
  {
    id: 'sales',
    slug: 'sales',
    pageName: 'PublicSales',
    label: 'Sales & Orders',
    icon: Receipt,
    category: 'sell',
    tagline: 'Quote to cash, no re-keying',
    description:
      "Turn quotations into sales orders, apply each customer's price list, and hand invoicing the same record end to end.",
    screen: 'sales',
    relatedModuleIds: ['pos', 'loyalty', 'b2b'],
    highlights: ['Quotes to orders', 'Tiered price lists', 'Order invoicing'],
    sections: [
      {
        title: 'Quote & Order',
        description:
          'Build a quote, convert it in one click, and track the order through to invoice.',
        bullets: ['Quotation drafting', 'One-click order conversion', 'Order-to-invoice tracking'],
      },
      {
        title: 'Pricing Control',
        description: 'Charge each customer the agreed price without manual overrides.',
        bullets: ['Customer price lists', 'Volume & tier pricing', 'Approved discount rules'],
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
      'Give wholesale accounts contracted terms and tier pricing that sales applies automatically, and bill subscription customers on a monthly, quarterly, or annual cycle from the same catalog and ledger.',
    screen: 'b2b',
    relatedModuleIds: ['pos', 'sales', 'loyalty'],
    highlights: ['B2B contracts', 'Tier pricing', 'Subscription billing'],
    sections: [
      {
        title: 'B2B contracts',
        description: 'Serve each wholesale account its negotiated deal.',
        bullets: [
          'Contracts per customer',
          'Tier discounts applied in sales pricing',
          'Minimum order amounts',
        ],
      },
      {
        title: 'Subscriptions',
        description: 'Recurring revenue without manual re-entry.',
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
    tagline: 'Reward spend, lift return visits',
    description:
      'Run points ledgers, membership tiers, and gift cards that work at the register and online off one shared balance.',
    screen: 'loyalty',
    relatedModuleIds: ['pos', 'sales', 'b2b'],
    highlights: ['Points ledgers', 'Membership tiers', 'Gift card balances'],
    sections: [
      {
        title: 'Loyalty Program',
        description: 'Award and redeem points that follow the customer across every channel.',
        bullets: ['Point accrual rules', 'Tiered membership', 'Redemption at checkout'],
      },
      {
        title: 'Gift Cards',
        description: 'Issue and honor stored-value cards with a fully tracked balance.',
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
    tagline: 'Every unit, every location, live',
    description:
      'Track stock across every location and warehouse with barcode, serial, and batch precision so on-hand counts match reality. Landed cost and unit-of-measure conversions keep valuation honest from receipt to sale.',
    screen: 'products',
    relatedModuleIds: ['purchasing', 'sales', 'analytics'],
    highlights: ['Serial & batch tracking', 'Landed cost valuation', 'Transfers & adjustments'],
    featured: true,
    sections: [
      {
        title: 'Accurate Stock',
        description:
          'Keep on-hand quantities trustworthy across locations with structured counts and controlled movements.',
        bullets: [
          'Cycle and full stock counts',
          'Adjustments with audit trail',
          'Inter-location stock transfers',
        ],
      },
      {
        title: 'Traceable Units',
        description:
          'Follow individual units through their whole lifecycle with barcode, serial, and lot identifiers.',
        bullets: [
          'Barcode, serial & batch IDs',
          'Unit-of-measure conversions',
          'Landed-cost cost basis',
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
    tagline: 'Buy right, pay right',
    description:
      'Run the full source-to-receipt cycle: request quotes, compare vendors, raise purchase orders with approvals, and reconcile goods receipts against what was ordered. Vendor contracts and RFQs keep buying disciplined.',
    screen: 'purchasing',
    relatedModuleIds: ['inventory', 'finance', 'analytics'],
    highlights: ['RFQs & vendor quotes', 'Goods receipts', 'Vendor contracts'],
    sections: [
      {
        title: 'Smart Sourcing',
        description: 'Compare suppliers and lock terms before you commit spend.',
        bullets: [
          'RFQs to multiple vendors',
          'Side-by-side quote compare',
          'Vendor contract terms',
        ],
      },
      {
        title: 'Receipt Control',
        description: 'Match what arrives against what you ordered before it hits stock.',
        bullets: ['Goods receipt matching', 'Partial-receipt handling', 'Supplier record linkage'],
      },
    ],
  },
  {
    id: 'finance',
    slug: 'finance',
    pageName: 'PublicFinance',
    label: 'Accounting & Finance',
    icon: Wallet,
    category: 'finance',
    tagline: 'Close the books, not the door',
    description:
      'A double-entry accounting core with a live general ledger, chart of accounts, and journal entries that ties every transaction back to the trial balance. It produces P&L, balance sheet, and cash flow on demand so finance stops waiting on spreadsheets.',
    screen: 'finance',
    relatedModuleIds: ['tax', 'assets', 'analytics'],
    highlights: ['General ledger', 'Bank reconciliation', 'Financial statements'],
    featured: true,
    sections: [
      {
        title: 'Ledger & Close',
        description: 'Run a clean double-entry ledger and lock each period with confidence.',
        bullets: [
          'Chart of accounts & journals',
          'Fiscal period locking',
          'Trial balance on demand',
        ],
      },
      {
        title: 'Receivables & Payables',
        description: "Track what you owe and what you're owed with aging you can act on.",
        bullets: ['AR & AP aging buckets', 'Payment allocation', 'Bank reconciliation'],
      },
    ],
  },
  {
    id: 'tax',
    slug: 'tax',
    pageName: 'PublicTax',
    label: 'Tax Compliance',
    icon: Landmark,
    category: 'finance',
    tagline: 'Right tax, every jurisdiction',
    description:
      'Configure tax rates by zone and apply them automatically across sales, purchases, and invoices so the correct amount is captured at the point of transaction. Period-end reports reconcile collected against payable without manual recalculation.',
    screen: 'tax',
    relatedModuleIds: ['finance', 'assets', 'analytics'],
    highlights: ['Tax rates & zones', 'Automatic application', 'Filing-ready reports'],
    sections: [
      {
        title: 'Rates & Zones',
        description: 'Model your tax obligations by geography and transaction type.',
        bullets: ['Zone-based rate rules', 'Multiple tax rates', 'Inclusive & exclusive pricing'],
      },
      {
        title: 'Reporting & Filing',
        description: 'Reconcile and report tax without rebuilding it in a spreadsheet.',
        bullets: [
          'Collected-vs-payable reports',
          'Period tax summaries',
          'Compliance-ready exports',
        ],
      },
    ],
  },
  {
    id: 'assets',
    slug: 'assets',
    pageName: 'PublicAssets',
    label: 'Assets & Maintenance',
    icon: Building2,
    category: 'finance',
    tagline: 'Own the whole asset lifecycle',
    description:
      'Register fixed assets, run their depreciation schedules straight into the ledger, and post disposals with the gain or loss. Book value and asset history live in one place instead of a spreadsheet.',
    screen: 'assets',
    relatedModuleIds: ['finance', 'tax', 'analytics'],
    highlights: ['Fixed asset register', 'Depreciation schedules', 'Asset disposal'],
    sections: [
      {
        title: 'Asset Accounting',
        description: 'Track book value and post depreciation without manual journals.',
        bullets: [
          'Fixed asset register',
          'Depreciation schedules',
          'Automatic depreciation entries',
        ],
      },
      {
        title: 'Asset Lifecycle',
        description:
          'Follow every asset from acquisition to disposal with the gain or loss posted.',
        bullets: ['Asset acquisition', 'Asset categories', 'Disposal with gain/loss posting'],
      },
    ],
  },
  {
    id: 'hr',
    slug: 'hr',
    pageName: 'PublicHr',
    label: 'HR & Access',
    icon: Users,
    category: 'people',
    tagline: 'Every employee, one source of truth',
    description:
      'One authoritative record of every employee, department, and reporting line, tied to role-based permissions, attendance, and leave. It keeps who-reports-to-whom and who-can-see-what in sync across the entire ERP, plus performance reviews, training, and benefits enrollment.',
    screen: 'people',
    relatedModuleIds: ['payroll', 'recruitment', 'scheduling'],
    highlights: ['Org hierarchy', 'Leave & attendance', 'Reviews & training'],
    featured: true,
    sections: [
      {
        title: 'People records',
        description:
          'Maintain employees, departments, and reporting structure as one directory the whole platform reads from.',
        bullets: [
          'Employee & department master data',
          'Org and user hierarchy mapping',
          'Role templates & permission grants',
        ],
      },
      {
        title: 'Grow & retain',
        description:
          'Run reviews, training, and benefits enrollment alongside day-to-day time off and attendance.',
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
    tagline: 'Pay runs that reconcile themselves',
    description:
      'Build salary components, run payroll cycles, and issue payslips with commissions and benefit deductions already factored in. Every run ties back to attendance and finance so what you pay matches what you owe.',
    screen: 'payroll',
    relatedModuleIds: ['hr', 'recruitment', 'scheduling'],
    highlights: ['Payroll runs', 'Salary components', 'Payslip generation'],
    sections: [
      {
        title: 'Run the cycle',
        description:
          'Process a full payroll period from components to distributed payslips in one controlled flow.',
        bullets: [
          'Configurable salary components',
          'Scheduled payroll runs',
          'Per-employee payslips',
        ],
      },
      {
        title: 'Earnings & deductions',
        description:
          'Fold variable pay and benefits into gross-to-net without manual side calculations.',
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
    tagline: 'From job post to first day',
    description:
      'Publish openings, collect and track applications, and move candidates through interviews on a single pipeline that hands winners straight to onboarding. Hiring managers see status without chasing inboxes.',
    screen: 'recruitment',
    relatedModuleIds: ['hr', 'payroll', 'scheduling'],
    highlights: ['Job postings', 'Application tracking', 'Interview scheduling'],
    sections: [
      {
        title: 'Open & source',
        description:
          'Post roles and gather applicants into one structured pipeline instead of scattered threads.',
        bullets: [
          'Job posting management',
          'Application intake & status',
          'Candidate pipeline stages',
        ],
      },
      {
        title: 'Interview & convert',
        description:
          'Coordinate interviews and turn accepted candidates into onboarding employees.',
        bullets: ['Interview scheduling', 'Evaluation tracking', 'Handoff to onboarding'],
      },
    ],
  },
  {
    id: 'scheduling',
    slug: 'scheduling',
    pageName: 'PublicScheduling',
    label: 'Scheduling & Time',
    icon: CalendarClock,
    category: 'people',
    tagline: 'Right people, right shifts',
    description:
      'Build shift rosters, capture timesheets, and schedule staff against appointments so coverage matches demand. Approved hours flow into payroll without re-keying.',
    screen: 'scheduling',
    relatedModuleIds: ['hr', 'payroll', 'recruitment'],
    highlights: ['Shift rosters', 'Timesheets', 'Appointments'],
    sections: [
      {
        title: 'Plan coverage',
        description: 'Assign shifts so every slot and location is staffed correctly.',
        bullets: ['Shift roster building', 'Schedule publishing', 'Appointment scheduling'],
      },
      {
        title: 'Capture time',
        description: 'Record worked hours and feed them cleanly into pay.',
        bullets: ['Timesheet capture', 'Approval workflows', 'Payroll-ready hour export'],
      },
    ],
  },
  {
    id: 'support',
    slug: 'support',
    pageName: 'PublicSupport',
    label: 'Helpdesk & Support',
    icon: LifeBuoy,
    category: 'service',
    tagline: 'Resolve tickets before the clock runs out',
    description:
      'Track every customer issue as a support case with tickets, threaded comments, and SLA timers, so nothing dies in an inbox. Agents reply with the linked order and stock record open on the same screen.',
    screen: 'support',
    relatedModuleIds: ['knowledge', 'bookings'],
    highlights: ['Priority SLA timers', 'Threaded case comments', 'Order-linked tickets'],
    sections: [
      {
        title: 'Case Management',
        description:
          'Each request becomes a support case your team can assign, prioritize, and close on time.',
        bullets: [
          'Open and route support cases',
          'Set SLA due times by priority',
          'Add public replies and internal notes',
        ],
      },
      {
        title: 'Connected Context',
        description:
          "Cases carry the customer's real order and stock data, not a walled-off help desk.",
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
    tagline: 'Write the answer once, reuse it forever',
    description:
      'Publish help-desk articles and API docs in one searchable knowledge base so customers self-serve and agents stop retyping replies. Articles link into cases, turning a solved ticket into lasting documentation.',
    screen: 'knowledge',
    relatedModuleIds: ['support', 'bookings'],
    highlights: ['Help-desk articles', 'Versioned API docs', 'Full-text search'],
    sections: [
      {
        title: 'Article Library',
        description:
          'Author, categorize, and publish articles that customers and agents can actually find.',
        bullets: [
          'Write help-desk articles',
          'Organize by topic and category',
          'Search the full knowledge base',
        ],
      },
      {
        title: 'Docs For Builders',
        description:
          'Keep API references and integration guides in the same base as your help content.',
        bullets: [
          'Publish structured API docs',
          'Link articles into support cases',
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
    tagline: 'Fill every table, slot, and seat',
    description:
      'Take reservations, appointments, and event tickets against real service capacities and table layouts so a room or slot is never double-booked.',
    screen: 'bookings',
    relatedModuleIds: ['support', 'knowledge'],
    highlights: ['Reservation calendar', 'Capacity-aware slots', 'Event ticketing'],
    sections: [
      {
        title: 'Reservations & Appointments',
        description: 'Book services and tables against live capacity instead of a paper diary.',
        bullets: [
          'Schedule appointments and reservations',
          'Map table layouts and capacity',
          'Define bookable services and durations',
        ],
      },
      {
        title: 'Events & Tickets',
        description: 'Run event sessions with typed tickets and issued admissions.',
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
    label: 'Analytics & BI',
    icon: BarChart3,
    category: 'platform',
    tagline: 'The whole business on one screen',
    description:
      'Configurable dashboards, KPI tiles, and pivot and transaction reports turn operational data into decisions, while demand forecasting tools surface what to act on. It reads from POS, inventory, finance, and HR so leaders stop stitching exports together.',
    screen: 'analytics',
    relatedModuleIds: ['workflow', 'integrations'],
    highlights: ['Configurable dashboards', 'Pivot reporting', 'Demand forecasting'],
    featured: true,
    sections: [
      {
        title: 'Dashboards & KPIs',
        description:
          'Build role-specific views that surface the metrics each team actually runs on.',
        bullets: [
          'Drag-and-drop widget library',
          'Live KPI tiles with drill-down',
          'Saved views per role and location',
        ],
      },
      {
        title: 'Reporting & intelligence',
        description: 'Slice transactions any direction with pivot and transaction reports.',
        bullets: [
          'Pivot and transaction reports',
          'Demand and stock forecasting tools',
          'Configurable stock threshold alerts',
        ],
      },
    ],
  },
  {
    id: 'workflow',
    slug: 'workflow',
    pageName: 'PublicWorkflow',
    label: 'Workflow Automation',
    icon: Workflow,
    category: 'platform',
    tagline: 'Automate the busywork, keep control',
    description:
      'A visual canvas and logic editor wire triggers, conditions, and actions across any module without code, so approvals, alerts, and hand-offs run themselves. Templates ship automations fast and an execution log shows exactly what fired and when.',
    screen: 'workflow',
    relatedModuleIds: ['analytics', 'integrations'],
    highlights: ['Visual canvas', 'Approval routing', 'Execution history'],
    sections: [
      {
        title: 'Build without code',
        description: 'Compose multi-step logic on a canvas anyone on the team can read.',
        bullets: [
          'Drag-and-drop workflow canvas',
          'Conditional logic editor',
          'Prebuilt automation templates',
        ],
      },
      {
        title: 'Run & audit',
        description: 'Every automation is traceable, testable, and safe to change.',
        bullets: [
          'Multi-stage approval routing',
          'Full execution history log',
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
    tagline: 'Connect anything, extend everything',
    description:
      'A documented API, signed webhooks, and edge functions let Linear ERP talk to the rest of your stack and stay in sync. Scoped API keys and row-level tenant isolation give developers a clean, secure surface to build against.',
    screen: 'integrations',
    relatedModuleIds: ['analytics', 'workflow'],
    highlights: ['REST API', 'Webhooks', 'Edge functions'],
    sections: [
      {
        title: 'API & developer tools',
        description: 'A documented surface for building on top of your data.',
        bullets: [
          'Endpoint hub with schemas',
          'Scoped API key management',
          'Edge functions for custom logic',
        ],
      },
      {
        title: 'Events & automation',
        description: 'Keep external systems current as things happen.',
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
