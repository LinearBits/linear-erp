import type { TemplateDefinition } from '@linearbits/shared/templates';
import { DASHBOARD_PERIODS, type DashboardPeriod } from './dashboardData';
import {
  DEFAULT_DASHBOARD_LAYOUT,
  parseDashboardLayout,
  visibleWidgets,
  widgetSpan,
  type DashboardLayout,
  type DashboardWidgetId,
  type WidgetSpan,
} from './dashboardLayout';

export interface DashboardTemplateWidget {
  readonly id: DashboardWidgetId;
  readonly span: WidgetSpan;
}

/** A whole dashboard: its widgets in reading order. What it leaves out stays as the person has it. */
export interface DashboardTemplatePayload {
  readonly widgets: readonly DashboardTemplateWidget[];
  readonly period?: DashboardPeriod | undefined;
  readonly charts?: boolean | undefined;
  readonly comparisons?: boolean | undefined;
  /** Ready widgets (`widgetPresets.ts`) that go with it. Each is shared with the whole company. */
  readonly companyWidgets?: readonly string[] | undefined;
}

export type DashboardTemplate = TemplateDefinition<DashboardTemplatePayload>;

export const DASHBOARD_TEMPLATE_CATEGORIES = [
  { id: 'lead', label: 'Running the business' },
  { id: 'sell', label: 'Selling' },
  { id: 'stock', label: 'Stock and buying' },
  { id: 'office', label: 'Money and people' },
] as const;

type CategoryId = (typeof DASHBOARD_TEMPLATE_CATEGORIES)[number]['id'];

const full = (id: DashboardWidgetId): DashboardTemplateWidget => ({ id, span: 'full' });
const wide = (id: DashboardWidgetId): DashboardTemplateWidget => ({ id, span: 'wide' });
const narrow = (id: DashboardWidgetId): DashboardTemplateWidget => ({ id, span: 'narrow' });

const template = (
  id: string,
  category: CategoryId,
  title: string,
  when: string,
  description: string,
  payload: DashboardTemplatePayload,
  tags: readonly string[],
): DashboardTemplate => ({ id, category, title, when, description, payload, tags });

export const DASHBOARD_TEMPLATES: readonly DashboardTemplate[] = [
  template(
    'owner',
    'lead',
    'Owner',
    'See how the business is doing in one look.',
    'The month so far: what came in, what is owed to you, what sells, and what needs a decision.',
    {
      widgets: [
        full('kpis'),
        wide('revenue'),
        narrow('attention'),
        narrow('receivables'),
        narrow('best-sellers'),
        narrow('low-stock'),
      ],
      period: '30d',
      charts: true,
      comparisons: true,
      companyWidgets: ['overdue-invoices', 'new-customers-per-day', 'discounts-given'],
    },
    ['manager', 'director', 'overview'],
  ),
  template(
    'morning-check',
    'lead',
    'Morning check',
    'Two minutes before you open.',
    'What is waiting for you, what to reorder, and how today is going so far.',
    {
      widgets: [
        wide('attention'),
        narrow('low-stock'),
        full('kpis'),
        narrow('tenders'),
        wide('latest-sales'),
      ],
      period: 'today',
      charts: false,
      comparisons: true,
      companyWidgets: ['purchase-orders-to-approve', 'overdue-invoices'],
    },
    ['daily', 'opening', 'store manager'],
  ),
  template(
    'just-the-numbers',
    'lead',
    'Just the numbers',
    'A calm page with nothing to act on.',
    'The headline figures and one long revenue chart over 90 days. Good for a screen on the wall.',
    {
      widgets: [full('kpis'), full('revenue')],
      period: '90d',
      charts: true,
      comparisons: true,
    },
    ['simple', 'minimal', 'screen'],
  ),
  template(
    'sales',
    'sell',
    'Sales team',
    'Follow the week and who bought what.',
    'Sales per day, the newest sales, what sells best, and quick links to bill a customer.',
    {
      widgets: [
        full('kpis'),
        wide('sales-count'),
        narrow('best-sellers'),
        wide('latest-sales'),
        narrow('shortcuts'),
      ],
      period: '7d',
      charts: true,
      comparisons: true,
      companyWidgets: ['new-customers-per-day', 'invoices-by-stage', 'newest-customers'],
    },
    ['seller', 'account manager'],
  ),
  template(
    'cashier-supervisor',
    'sell',
    'Till supervisor',
    'Watch the tills during a shift.',
    'Today only: the newest receipts, cash against card, and what is selling right now.',
    {
      widgets: [
        full('kpis'),
        wide('latest-sales'),
        narrow('tenders'),
        wide('best-sellers'),
        narrow('shortcuts'),
      ],
      period: 'today',
      charts: false,
      comparisons: true,
      companyWidgets: ['sales-by-cashier', 'voided-and-refunded', 'discounts-given'],
    },
    ['cashier', 'pos', 'shift', 'store'],
  ),
  template(
    'products',
    'sell',
    'Products and prices',
    'Decide what to promote, reprice or drop.',
    'A full quarter of best sellers beside the revenue they make and what is running out.',
    {
      widgets: [wide('best-sellers'), narrow('low-stock'), full('revenue')],
      period: '90d',
      charts: true,
      comparisons: true,
      companyWidgets: ['units-sold', 'newest-products', 'discounts-given'],
    },
    ['catalog', 'marketing', 'merchandising'],
  ),
  template(
    'support',
    'sell',
    'Customer support',
    'Find the sale a customer is calling about.',
    'The week’s latest sales with their receipts, unpaid invoices, and links to customers and invoices.',
    {
      widgets: [
        wide('latest-sales'),
        narrow('shortcuts'),
        wide('receivables'),
        narrow('attention'),
      ],
      period: '7d',
      charts: false,
      comparisons: false,
      companyWidgets: ['newest-customers', 'voided-and-refunded', 'blocked-customers'],
    },
    ['help desk', 'service', 'refunds'],
  ),
  template(
    'warehouse',
    'stock',
    'Warehouse',
    'Know what to pick, count and refill.',
    'Everything at or below its reorder level first, then how busy each day was.',
    {
      widgets: [full('low-stock'), wide('sales-count'), narrow('shortcuts')],
      period: '7d',
      charts: true,
      comparisons: false,
      companyWidgets: ['goods-on-the-way', 'units-sold'],
    },
    ['stock', 'inventory', 'picking', 'storekeeper'],
  ),
  template(
    'purchasing',
    'stock',
    'Purchasing',
    'Plan the next order to your suppliers.',
    'What is running out next to what sells, with orders and supplier contracts that wait for someone.',
    {
      widgets: [wide('low-stock'), narrow('best-sellers'), wide('attention'), narrow('shortcuts')],
      period: '90d',
      charts: true,
      comparisons: false,
      companyWidgets: [
        'purchase-orders-to-approve',
        'purchase-orders-by-stage',
        'goods-on-the-way',
        'suppliers-to-check',
      ],
    },
    ['buyer', 'procurement', 'suppliers'],
  ),
  template(
    'finance',
    'office',
    'Finance',
    'Keep track of money coming in.',
    'What customers owe, revenue over the month, takings per payment method, and late items.',
    {
      widgets: [
        full('kpis'),
        wide('receivables'),
        narrow('attention'),
        wide('revenue'),
        narrow('tenders'),
      ],
      period: '30d',
      charts: true,
      comparisons: true,
      companyWidgets: ['overdue-invoices', 'bills-to-pay', 'journals-not-posted', 'tax-on-sales'],
    },
    ['accountant', 'bookkeeper', 'cash'],
  ),
  template(
    'month-end',
    'office',
    'Month-end close',
    'Clear what is still open before you close.',
    'Overdue and unapproved items first, then who still owes you and the month’s takings.',
    {
      widgets: [full('attention'), wide('receivables'), narrow('tenders'), full('revenue')],
      period: '30d',
      charts: true,
      comparisons: true,
      companyWidgets: ['journals-not-posted', 'invoices-by-stage', 'bills-to-pay'],
    },
    ['accountant', 'closing', 'period end'],
  ),
  template(
    'people',
    'office',
    'People',
    'See what staff are waiting for.',
    'Leave and timesheets waiting for approval and pay runs coming due, with your quick links.',
    {
      widgets: [wide('attention'), narrow('shortcuts')],
      period: '30d',
      charts: false,
      comparisons: false,
    },
    ['hr', 'payroll', 'leave', 'human resources'],
  ),
];

/** The arrangement a template makes: its widgets in order, everything else hidden. */
export function layoutFromTemplate(payload: DashboardTemplatePayload): DashboardLayout {
  const shown = payload.widgets.map((widget) => widget.id);
  const rest = DEFAULT_DASHBOARD_LAYOUT.order.filter((id) => !shown.includes(id));
  // Saved templates come back from storage, so they pass the same check as a saved layout.
  return parseDashboardLayout(
    JSON.stringify({
      order: [...shown, ...rest],
      hidden: rest,
      sizes: Object.fromEntries(payload.widgets.map((widget) => [widget.id, widget.span])),
    }),
  );
}

/** The widgets on a dashboard, as a template keeps them. */
export function templateWidgets(layout: DashboardLayout): readonly DashboardTemplateWidget[] {
  return visibleWidgets(layout).map((id) => ({ id, span: widgetSpan(layout, id) }));
}

/** The widgets of a template that this version of the dashboard still has. */
export function knownWidgets(
  payload: DashboardTemplatePayload,
): readonly DashboardTemplateWidget[] {
  return templateWidgets(layoutFromTemplate(payload));
}

/** The two dashboards show the same widgets, in the same order, at the same width. */
export function sameBoard(a: DashboardLayout, b: DashboardLayout): boolean {
  return JSON.stringify(templateWidgets(a)) === JSON.stringify(templateWidgets(b));
}

export function periodName(period: DashboardPeriod | undefined): string | null {
  return DASHBOARD_PERIODS.find((option) => option.value === period)?.label ?? null;
}
