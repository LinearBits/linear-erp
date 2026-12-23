import {
  BanknoteIcon,
  BarChart3Icon,
  BookOpenIcon,
  CalendarCheckIcon,
  CalendarClockIcon,
  LifeBuoyIcon,
  PlugIcon,
  UserSearchIcon,
  UsersIcon,
  WorkflowIcon,
} from 'lucide-react';
import type { PublicModuleDefinition } from './moduleTypes';

export const ORG_PLATFORM_PUBLIC_MODULES: PublicModuleDefinition[] = [
  {
    id: 'hr',
    slug: 'hr',
    pageName: 'PublicHr',
    label: 'HR',
    icon: UsersIcon,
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
    icon: BanknoteIcon,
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
    icon: UserSearchIcon,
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
    icon: CalendarClockIcon,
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
    icon: LifeBuoyIcon,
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
    icon: BookOpenIcon,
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
    icon: CalendarCheckIcon,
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
    icon: BarChart3Icon,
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
    icon: WorkflowIcon,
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
    icon: PlugIcon,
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
