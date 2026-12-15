import { findBySlug } from './slugUtils';
import type { PublicScreenKey } from './screens';

export interface PublicSolutionDefinition {
  slug: string;
  pageName: string;
  title: string;
  subtitle: string;
  description: string;
  highlights: string[];
  moduleIds: string[];
  screen: PublicScreenKey;
  sections: Array<{ title: string; body: string }>;
}

export const PUBLIC_SOLUTIONS: PublicSolutionDefinition[] = [
  {
    slug: 'retail',
    pageName: 'PublicSolutionRetail',
    title: 'Retail stores',
    subtitle: 'From single shop to multi-store chains',
    description:
      'Run checkout, inventory, and back-office finance for brick-and-mortar retail without juggling disconnected tools.',
    highlights: [
      'POS + inventory unified',
      'Multi-store stock visibility',
      'Shift and cash control',
    ],
    moduleIds: ['pos', 'inventory', 'finance'],
    screen: 'pos',
    sections: [
      {
        title: 'Floor-to-back-office',
        body: 'Sales at the terminal update stock and financial documents automatically — no end-of-day spreadsheet reconciliation.',
      },
      {
        title: 'Store managers',
        body: 'Dashboards show sales KPIs, low-stock items, and shift activity per location.',
      },
    ],
  },
  {
    slug: 'wholesale',
    pageName: 'PublicSolutionWholesale',
    title: 'Wholesale & distribution',
    subtitle: 'B2B orders, warehouses, and fulfillment',
    description:
      'Manage bulk orders, warehouse transfers, and supplier purchasing with visibility across the supply chain.',
    highlights: ['Warehouse transfers', 'Bulk purchasing', 'B2B order flows'],
    moduleIds: ['inventory', 'purchasing', 'finance'],
    screen: 'purchasing',
    sections: [
      {
        title: 'Warehouse operations',
        body: 'Track inventory by location, receive against POs, and fulfill sales orders with full movement history.',
      },
      {
        title: 'Supplier relationships',
        body: 'Centralize vendor catalogs, lead times, and purchase approvals before goods arrive.',
      },
    ],
  },
  {
    slug: 'multi-location',
    pageName: 'PublicSolutionMultiLocation',
    title: 'Multi-location operators',
    subtitle: 'One system, many sites',
    description:
      'Companies running stores, warehouses, and offices on one platform with company-scoped access and consolidated reporting.',
    highlights: ['Company scoping', 'Cross-location transfers', 'Consolidated analytics'],
    moduleIds: ['inventory', 'analytics', 'hr'],
    screen: 'stock',
    sections: [
      {
        title: 'Scoped workspaces',
        body: 'Users see only the companies and modules they are allowed to access — ideal for franchise and group structures.',
      },
      {
        title: 'Unified reporting',
        body: 'Roll up KPIs across locations or drill into a single site without exporting to BI tools.',
      },
    ],
  },
  {
    slug: 'services',
    pageName: 'PublicSolutionServices',
    title: 'Services & operations',
    subtitle: 'Projects, people, and billing',
    description:
      'Combine HR, finance, and workflow tooling for service businesses that need accountability without heavy inventory features.',
    highlights: ['Role-based teams', 'Invoicing & AR', 'Workflow approvals'],
    moduleIds: ['hr', 'finance', 'analytics'],
    screen: 'scheduling',
    sections: [
      {
        title: 'People and permissions',
        body: 'Assign roles by team, track activity, and gate sensitive finance data.',
      },
      {
        title: 'Billing workflow',
        body: 'Issue invoices, track payments, and automate approval steps for operational spend.',
      },
    ],
  },
];

export function getSolutionBySlug(slug: string): PublicSolutionDefinition | undefined {
  return findBySlug(PUBLIC_SOLUTIONS, slug);
}
