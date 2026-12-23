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
    subtitle: 'Checkout and stock control for one store or a chain',
    description: 'Track sales, stock levels, cash drawers, and accounting entries for each store.',
    highlights: ['Point of sale and inventory', 'Stock by location', 'Shift and cash reports'],
    moduleIds: ['pos', 'inventory', 'finance'],
    screen: 'pos',
    sections: [
      {
        title: 'Sales and stock',
        body: 'A sale at the register updates inventory and accounting records.',
      },
      {
        title: 'Store performance',
        body: 'Compare sales, low-stock items, and shift activity by location.',
      },
    ],
  },
  {
    slug: 'wholesale',
    pageName: 'PublicSolutionWholesale',
    title: 'Wholesale & distribution',
    subtitle: 'B2B orders, warehouses, and fulfillment',
    description:
      'Follow bulk orders from supplier purchases through warehouse transfers and delivery.',
    highlights: ['Warehouse transfers', 'Bulk purchasing', 'Wholesale orders'],
    moduleIds: ['inventory', 'purchasing', 'finance'],
    screen: 'purchasing',
    sections: [
      {
        title: 'Warehouse operations',
        body: 'Match deliveries to purchase orders, check stock by location, and track transfers and shipments.',
      },
      {
        title: 'Supplier relationships',
        body: 'Review supplier catalogs and lead times before approving purchases.',
      },
    ],
  },
  {
    slug: 'multi-location',
    pageName: 'PublicSolutionMultiLocation',
    title: 'Multi-location businesses',
    subtitle: 'Stock transfers and reporting across sites',
    description:
      'Manage stores, warehouses, and offices together. Control access by company and compare results across locations.',
    highlights: ['Company access', 'Stock transfers', 'Combined company reports'],
    moduleIds: ['inventory', 'analytics', 'hr'],
    screen: 'stock',
    sections: [
      {
        title: 'Company access',
        body: 'Choose which companies and modules each person can access.',
      },
      {
        title: 'Location reports',
        body: 'See profit by branch, or put several companies side by side with their totals. Amounts between your own companies are not taken out.',
      },
    ],
  },
  {
    slug: 'services',
    pageName: 'PublicSolutionServices',
    title: 'Service businesses',
    subtitle: 'Staff, invoices, and approvals',
    description: 'Manage team permissions, bill customers, and route expenses for approval.',
    highlights: ['Team permissions', 'Invoices and payments', 'Expense approvals'],
    moduleIds: ['hr', 'finance', 'analytics'],
    screen: 'scheduling',
    sections: [
      {
        title: 'People and permissions',
        body: 'Assign roles, review team activity, and control who can see financial records.',
      },
      {
        title: 'Billing and expenses',
        body: 'Send invoices, track incoming payments, and set up approval rules for expenses.',
      },
    ],
  },
];

export function getSolutionBySlug(slug: string): PublicSolutionDefinition | undefined {
  return findBySlug(PUBLIC_SOLUTIONS, slug);
}
