/**
 * The home dashboard's widget catalog and the viewer's arrangement of it
 * (linear-erp DashboardDesigner / WidgetCatalog). The ERP's server-side
 * widget instances are tenant-wide and need `settings:configure` to save, so
 * the arrangement here is personal: which widgets show, in what order, at
 * what width, kept per browser and per workspace.
 */

export type WidgetSpan = 'full' | 'wide' | 'narrow';

export const WIDGET_SPANS: readonly { readonly value: WidgetSpan; readonly label: string }[] = [
  { value: 'narrow', label: 'S' },
  { value: 'wide', label: 'M' },
  { value: 'full', label: 'L' },
];

const SPAN_NAMES: Readonly<Record<WidgetSpan, string>> = {
  narrow: 'one column',
  wide: 'two columns',
  full: 'full width',
};

export function spanName(span: WidgetSpan): string {
  return SPAN_NAMES[span];
}

function isWidgetSpan(value: unknown): value is WidgetSpan {
  return value === 'full' || value === 'wide' || value === 'narrow';
}

export interface DashboardWidgetMeta {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  /** Default grid width on large screens: all three columns, two, or one. */
  readonly span: WidgetSpan;
  /** The figures row is always full width; every other widget may be resized. */
  readonly fixedSpan?: boolean | undefined;
  /** Where the catalog files it. */
  readonly group: 'Sales' | 'Attention' | 'Money' | 'Shortcuts';
}

export const DASHBOARD_WIDGETS = [
  {
    id: 'kpis',
    title: 'Headline figures',
    description: 'Net revenue, sales, average sale, customers, open orders and low stock.',
    span: 'full',
    fixedSpan: true,
    group: 'Sales',
  },
  {
    id: 'revenue',
    title: 'Net revenue trend',
    description: 'Net revenue per day over the period, with the peak and the change.',
    span: 'wide',
    group: 'Sales',
  },
  {
    id: 'best-sellers',
    title: 'Best sellers',
    description: 'The products that brought in the most in the period.',
    span: 'narrow',
    group: 'Sales',
  },
  {
    id: 'sales-count',
    title: 'Sales per day',
    description: 'How many sales were rung up each day, with the busiest day.',
    span: 'wide',
    group: 'Sales',
  },
  {
    id: 'attention',
    title: 'Needs attention',
    description: 'The advisors’ top findings: overdue invoices, payroll, contracts, approvals.',
    span: 'narrow',
    group: 'Attention',
  },
  {
    id: 'tenders',
    title: 'Payment methods',
    description: 'The payment mix: takings per payment method, net of refunds.',
    span: 'narrow',
    group: 'Sales',
  },
  {
    id: 'latest-sales',
    title: 'Latest sales',
    description: 'The most recent sales, each opening its receipt.',
    span: 'narrow',
    group: 'Sales',
  },
  {
    id: 'low-stock',
    title: 'Stock to reorder',
    description: 'Products at or below their reorder level.',
    span: 'narrow',
    group: 'Attention',
  },
  {
    id: 'receivables',
    title: 'Money owed to you',
    description: 'Unpaid and overdue invoices, and how much of what you bill is collected.',
    span: 'narrow',
    group: 'Money',
  },
  {
    id: 'shortcuts',
    title: 'Shortcuts',
    description: 'One click to the till, a new invoice, products and reports.',
    span: 'narrow',
    group: 'Shortcuts',
  },
] as const satisfies readonly DashboardWidgetMeta[];

export type DashboardWidgetId = (typeof DASHBOARD_WIDGETS)[number]['id'];

const WIDGET_IDS: readonly DashboardWidgetId[] = DASHBOARD_WIDGETS.map((w) => w.id);

function isDashboardWidgetId(value: unknown): value is DashboardWidgetId {
  return WIDGET_IDS.includes(value as DashboardWidgetId);
}

export function widgetMeta(id: DashboardWidgetId): DashboardWidgetMeta {
  return DASHBOARD_WIDGETS.find((w) => w.id === id) ?? DASHBOARD_WIDGETS[0];
}

type WidgetSizes = Readonly<Partial<Record<DashboardWidgetId, WidgetSpan>>>;

export interface DashboardLayout {
  /** Every widget, in the viewer's order. */
  readonly order: readonly DashboardWidgetId[];
  readonly hidden: readonly DashboardWidgetId[];
  /** Widths the viewer changed from each widget's default. */
  readonly sizes: WidgetSizes;
}

export const DEFAULT_DASHBOARD_LAYOUT: DashboardLayout = {
  order: WIDGET_IDS,
  hidden: [],
  sizes: {},
};

export const DASHBOARD_LAYOUT_PREFIX = 'erp.dashboard.layout.v1';

export function dashboardLayoutKey(tenantId: string): string {
  return `${DASHBOARD_LAYOUT_PREFIX}:${tenantId || '-'}`;
}

/**
 * A stored layout, trusted only as far as it names known widgets: unknown ids
 * drop, repeats keep their first place, and widgets added since it was saved
 * join at the end, shown.
 */
export function parseDashboardLayout(raw: string | null): DashboardLayout {
  if (!raw) return DEFAULT_DASHBOARD_LAYOUT;
  try {
    const value = JSON.parse(raw) as { order?: unknown; hidden?: unknown; sizes?: unknown };
    const order: DashboardWidgetId[] = [];
    for (const id of Array.isArray(value.order) ? value.order : []) {
      if (isDashboardWidgetId(id) && !order.includes(id)) order.push(id);
    }
    for (const id of WIDGET_IDS) if (!order.includes(id)) order.push(id);
    const hidden = (Array.isArray(value.hidden) ? value.hidden : []).filter(
      (id, i, all): id is DashboardWidgetId => isDashboardWidgetId(id) && all.indexOf(id) === i,
    );
    const sizes: Partial<Record<DashboardWidgetId, WidgetSpan>> = {};
    if (value.sizes && typeof value.sizes === 'object') {
      for (const [id, span] of Object.entries(value.sizes as Record<string, unknown>)) {
        if (
          isDashboardWidgetId(id) &&
          isWidgetSpan(span) &&
          canResize(id) &&
          span !== widgetMeta(id).span
        )
          sizes[id] = span;
      }
    }
    return { order, hidden, sizes };
  } catch {
    return DEFAULT_DASHBOARD_LAYOUT;
  }
}

export function serializeDashboardLayout(layout: DashboardLayout): string {
  return JSON.stringify({ order: layout.order, hidden: layout.hidden, sizes: layout.sizes });
}

export function isDefaultLayout(layout: DashboardLayout): boolean {
  return (
    layout.hidden.length === 0 &&
    Object.keys(layout.sizes).length === 0 &&
    layout.order.length === WIDGET_IDS.length &&
    layout.order.every((id, i) => id === WIDGET_IDS[i])
  );
}

/** The shown widgets, in order. */
export function visibleWidgets(layout: DashboardLayout): DashboardWidgetId[] {
  return layout.order.filter((id) => !layout.hidden.includes(id));
}

export function toggleWidget(layout: DashboardLayout, id: DashboardWidgetId): DashboardLayout {
  return {
    ...layout,
    hidden: layout.hidden.includes(id)
      ? layout.hidden.filter((h) => h !== id)
      : [...layout.hidden, id],
  };
}

/** Moves a widget `delta` places (−1 up, +1 down); out-of-range moves change nothing. */
export function moveWidget(
  layout: DashboardLayout,
  id: DashboardWidgetId,
  delta: number,
): DashboardLayout {
  const from = layout.order.indexOf(id);
  const to = from + delta;
  if (from < 0 || to < 0 || to >= layout.order.length || delta === 0) return layout;
  const order = [...layout.order];
  order.splice(from, 1);
  order.splice(to, 0, id);
  return { ...layout, order };
}

/**
 * Moves a widget to `index` in the full order (a drop before another
 * widget); out-of-range indexes clamp to the ends.
 */
export function placeWidget(
  layout: DashboardLayout,
  id: DashboardWidgetId,
  index: number,
): DashboardLayout {
  const from = layout.order.indexOf(id);
  if (from < 0) return layout;
  const order = layout.order.filter((w) => w !== id);
  const to = Math.max(0, Math.min(order.length, from < index ? index - 1 : index));
  if (to === from) return layout;
  order.splice(to, 0, id);
  return { ...layout, order };
}

export function canResize(id: DashboardWidgetId): boolean {
  return widgetMeta(id).fixedSpan !== true;
}

/** The width a widget is drawn at: the viewer's choice, else its default. */
export function widgetSpan(layout: DashboardLayout, id: DashboardWidgetId): WidgetSpan {
  return layout.sizes[id] ?? widgetMeta(id).span;
}

/** Sets a widget's width; its default width clears the override. */
export function resizeWidget(
  layout: DashboardLayout,
  id: DashboardWidgetId,
  span: WidgetSpan,
): DashboardLayout {
  if (!canResize(id) || widgetSpan(layout, id) === span) return layout;
  const sizes: Partial<Record<DashboardWidgetId, WidgetSpan>> = { ...layout.sizes };
  if (span === widgetMeta(id).span) delete sizes[id];
  else sizes[id] = span;
  return { ...layout, sizes };
}
