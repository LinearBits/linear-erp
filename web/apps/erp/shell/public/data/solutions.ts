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
    description:
      'Keep every register, stock count, cash drawer, and accounting entry aligned across your stores.',
    highlights: ['Point of sale and inventory', 'Stock by location', 'Shift and cash reports'],
    moduleIds: ['pos', 'inventory', 'finance'],
    screen: 'pos',
    sections: [
      {
        title: 'Offline-ready till checkout',
        body: 'Accept cash, card, and split payments even if internet drops, with cashier discount caps enforced automatically.',
      },
      {
        title: 'Live stock across stores',
        body: 'Every checkout deducts branch inventory immediately, and staff can transfer stock between stores with full lot tracking.',
      },
      {
        title: 'Shift close & ledger sync',
        body: 'Compare opening and closing cash drawer counts by cashier while sales and COGS post directly to the ledger.',
      },
    ],
  },
  {
    slug: 'wholesale',
    pageName: 'PublicSolutionWholesale',
    title: 'Wholesale & distribution',
    subtitle: 'B2B orders, warehouses, and fulfillment',
    description:
      'Follow bulk orders from supplier quotes through warehouse receipts, transfers, and customer invoicing.',
    highlights: ['Warehouse transfers', 'Bulk purchasing', 'Wholesale orders'],
    moduleIds: ['inventory', 'purchasing', 'finance'],
    screen: 'purchasing',
    sections: [
      {
        title: 'Quotes to purchase orders',
        body: 'Request quotes from multiple suppliers, compare pricing side by side, and route high-value orders for approval.',
      },
      {
        title: 'Three-way receipt matching',
        body: 'Verify incoming deliveries against purchase order lines, record shortages or damage, and allocate landed freight costs.',
      },
      {
        title: 'B2B price lists & receivables',
        body: 'Apply customer-specific price tiers automatically on orders and monitor aging invoices in one finance view.',
      },
    ],
  },
  {
    slug: 'multi-location',
    pageName: 'PublicSolutionMultiLocation',
    title: 'Multi-location businesses',
    subtitle: 'Stock transfers and reporting across sites',
    description:
      'Manage stores, warehouses, and offices in one workspace with branch-scoped roles and side-by-side company reports.',
    highlights: ['Company access', 'Stock transfers', 'Combined company reports'],
    moduleIds: ['inventory', 'analytics', 'hr'],
    screen: 'stock',
    sections: [
      {
        title: 'Branch-scoped permissions',
        body: 'Restrict roles to assigned warehouses or stores while giving executives unified visibility across companies.',
      },
      {
        title: 'Tracked inter-site transfers',
        body: 'Move serialized or batch-tracked stock between sites with clear audit logs and zero double-counting.',
      },
      {
        title: 'Consolidated & site P&L',
        body: 'Compare revenue, shrinkage, and margin by cost center or view companies side by side without manual spreadsheets.',
      },
    ],
  },
  {
    slug: 'services',
    pageName: 'PublicSolutionServices',
    title: 'Service businesses',
    subtitle: 'Staff, invoices, and approvals',
    description:
      'Coordinate team schedules, send customer quotes and invoices, and enforce approval rules on expenses.',
    highlights: ['Team permissions', 'Invoices and payments', 'Expense approvals'],
    moduleIds: ['hr', 'finance', 'analytics'],
    screen: 'scheduling',
    sections: [
      {
        title: 'Quotes & online acceptance',
        body: 'Send customers a direct link to review and accept quotes without requiring an account, then invoice in one click.',
      },
      {
        title: 'Time, staffing & payroll',
        body: 'Plan team shifts, review approved timesheets, and carry hours and commissions directly into payroll runs.',
      },
      {
        title: 'Controlled expense approvals',
        body: 'Put multi-stage approval rules in front of vendor bills and keep separated duties between requestors and payers.',
      },
    ],
  },
];

export function getSolutionBySlug(slug: string): PublicSolutionDefinition | undefined {
  return findBySlug(PUBLIC_SOLUTIONS, slug);
}
