import type { TemplateDefinition } from '@linearbits/shared/templates';
import {
  DEFAULT_WIDGET_SPEC,
  defaultDateField,
  type WidgetDraft,
  type WidgetSpec,
} from './widgetSpec';

/** A filled-in widget builder form. It carries no dashboard: that is the person's choice. */
export interface WidgetPresetPayload {
  readonly widgetType: string;
  readonly title: string;
  readonly spec: Partial<WidgetSpec> & Pick<WidgetSpec, 'entity'>;
  readonly drillDownPage: string;
  readonly defaultSize: string;
}

export type WidgetPreset = TemplateDefinition<WidgetPresetPayload>;

export const WIDGET_PRESET_CATEGORIES = [
  { id: 'sales', label: 'Sales' },
  { id: 'customers', label: 'Customers' },
  { id: 'stock', label: 'Stock and buying' },
  { id: 'money', label: 'Money' },
] as const;

type CategoryId = (typeof WIDGET_PRESET_CATEGORIES)[number]['id'];

/** An invoice is a customer's bill or a supplier's; these two never belong in one figure. */
const CUSTOMER_INVOICES = { onlyField: 'invoice_type', onlyValue: 'sales' } as const;
const SUPPLIER_BILLS = { onlyField: 'invoice_type', onlyValue: 'purchase' } as const;

const preset = (
  id: string,
  category: CategoryId,
  title: string,
  description: string,
  payload: Omit<WidgetPresetPayload, 'title'>,
): WidgetPreset => ({ id, category, title, description, payload: { title, ...payload } });

export const WIDGET_PRESETS: readonly WidgetPreset[] = [
  preset(
    'sales-by-cashier',
    'sales',
    'Sales by cashier, 7 days',
    'How much each cashier rang up in the last 7 days, biggest first.',
    {
      widgetType: 'pivot-chart',
      spec: { entity: 'Sale', field: 'total', agg: 'sum', groupBy: 'cashier_name', period: '7d' },
      drillDownPage: 'Reports',
      defaultSize: 'md',
    },
  ),
  preset(
    'voided-and-refunded',
    'sales',
    'Voided and refunded sales',
    'Sales somebody cancelled or paid back, so you can ask why.',
    {
      widgetType: 'alert-list',
      spec: {
        entity: 'Sale',
        titleField: 'sale_number',
        statusField: 'status',
        alertValues: 'voided,refunded,partially_refunded',
      },
      drillDownPage: 'Reports',
      defaultSize: 'md',
    },
  ),
  preset(
    'discounts-given',
    'sales',
    'Discounts given, 30 days',
    'The total taken off at the till in the last 30 days.',
    {
      widgetType: 'kpi-metric',
      spec: { entity: 'Sale', field: 'discount', agg: 'sum', period: '30d' },
      drillDownPage: 'Reports',
      defaultSize: 'sm',
    },
  ),
  preset(
    'units-sold',
    'sales',
    'Units sold, 7 days',
    'How many items left with customers in the last 7 days.',
    {
      widgetType: 'kpi-metric',
      spec: { entity: 'SaleItem', field: 'quantity', agg: 'sum', period: '7d' },
      drillDownPage: 'Inventory',
      defaultSize: 'sm',
    },
  ),
  preset(
    'newest-products',
    'sales',
    'Newest products',
    'The last ten products added, with code and price, to catch a wrong price early.',
    {
      widgetType: 'entity-list',
      spec: { entity: 'Product', columns: 'name,sku,price' },
      drillDownPage: 'Inventory',
      defaultSize: 'md',
    },
  ),
  preset(
    'new-customers-per-day',
    'customers',
    'New customers per day',
    'A 30-day line of how many customers were added each day.',
    {
      widgetType: 'chart-timeseries',
      spec: { entity: 'Customer', agg: 'count', dateField: 'created_at', period: '30d' },
      drillDownPage: 'Customers',
      defaultSize: 'lg',
    },
  ),
  preset(
    'newest-customers',
    'customers',
    'Newest customers',
    'The last ten people added, with phone and what they have bought so far.',
    {
      widgetType: 'entity-list',
      spec: { entity: 'Customer', columns: 'full_name,phone,total_purchases' },
      drillDownPage: 'Customers',
      defaultSize: 'md',
    },
  ),
  preset(
    'new-customers-by-type',
    'customers',
    'New customers by type, 90 days',
    'People against businesses among the customers added in the last 90 days.',
    {
      widgetType: 'pivot-chart',
      spec: { entity: 'Customer', agg: 'count', groupBy: 'customer_type', period: '90d' },
      drillDownPage: 'Customers',
      defaultSize: 'sm',
    },
  ),
  preset(
    'blocked-customers',
    'customers',
    'Blocked customers',
    'Accounts set to blocked, so nobody promises them credit.',
    {
      widgetType: 'alert-list',
      spec: {
        entity: 'Customer',
        titleField: 'full_name',
        statusField: 'status',
        alertValues: 'blocked',
      },
      drillDownPage: 'Customers',
      defaultSize: 'sm',
    },
  ),
  preset(
    'purchase-orders-to-approve',
    'stock',
    'Purchase orders to approve',
    'Orders sent for approval that nobody has answered yet.',
    {
      widgetType: 'alert-list',
      spec: {
        entity: 'PurchaseOrder',
        titleField: 'order_number',
        statusField: 'status',
        alertValues: 'submitted',
      },
      drillDownPage: 'Advisors',
      defaultSize: 'sm',
    },
  ),
  preset(
    'goods-on-the-way',
    'stock',
    'Goods on the way',
    'Orders sent to suppliers that have not fully arrived.',
    {
      widgetType: 'alert-list',
      spec: {
        entity: 'PurchaseOrder',
        titleField: 'order_number',
        statusField: 'status',
        alertValues: 'sent,partially_received',
      },
      drillDownPage: 'Inventory',
      defaultSize: 'md',
    },
  ),
  preset(
    'purchase-orders-by-stage',
    'stock',
    'Purchase orders by stage, 90 days',
    'The value of your orders at each step, from draft to received.',
    {
      widgetType: 'pivot-chart',
      spec: {
        entity: 'PurchaseOrder',
        field: 'total',
        agg: 'sum',
        groupBy: 'status',
        period: '90d',
      },
      drillDownPage: 'Reports',
      defaultSize: 'md',
    },
  ),
  preset(
    'suppliers-to-check',
    'stock',
    'Suppliers to check',
    'Suppliers still in draft or pending. Finish their details before you order.',
    {
      widgetType: 'alert-list',
      spec: {
        entity: 'Vendor',
        titleField: 'name',
        statusField: 'status',
        alertValues: 'draft,pending',
      },
      drillDownPage: 'Advisors',
      defaultSize: 'sm',
    },
  ),
  preset(
    'overdue-invoices',
    'money',
    'Overdue customer invoices',
    'Invoices past their due date, ready to follow up.',
    {
      widgetType: 'alert-list',
      spec: {
        entity: 'Invoice',
        titleField: 'invoice_number',
        statusField: 'status',
        alertValues: 'overdue',
        ...CUSTOMER_INVOICES,
      },
      drillDownPage: 'Invoices',
      defaultSize: 'md',
    },
  ),
  preset(
    'invoices-by-stage',
    'money',
    'Customer invoices by stage, 90 days',
    'The value of invoices that are sent, part paid, paid or late.',
    {
      widgetType: 'pivot-chart',
      spec: {
        entity: 'Invoice',
        field: 'total',
        agg: 'sum',
        groupBy: 'status',
        period: '90d',
        ...CUSTOMER_INVOICES,
      },
      drillDownPage: 'Invoices',
      defaultSize: 'md',
    },
  ),
  preset(
    'bills-to-pay',
    'money',
    'Supplier bills to pay',
    'Supplier bills that are open, part paid or late.',
    {
      widgetType: 'alert-list',
      spec: {
        entity: 'Invoice',
        titleField: 'invoice_number',
        statusField: 'status',
        alertValues: 'sent,partially_paid,overdue',
        ...SUPPLIER_BILLS,
      },
      drillDownPage: 'Finance',
      defaultSize: 'md',
    },
  ),
  preset(
    'journals-not-posted',
    'money',
    'Journal entries not posted',
    'Entries still in draft or waiting. Post or remove them before you close the month.',
    {
      widgetType: 'alert-list',
      spec: {
        entity: 'JournalEntry',
        titleField: 'journal_number',
        statusField: 'status',
        alertValues: 'draft,pending',
      },
      drillDownPage: 'Finance',
      defaultSize: 'md',
    },
  ),
  preset(
    'tax-on-sales',
    'money',
    'Tax on till sales, 90 days',
    'Tax charged at the till in the last 90 days. The tax report has the figure to file.',
    {
      widgetType: 'kpi-metric',
      spec: { entity: 'Sale', field: 'tax', agg: 'sum', period: '90d' },
      drillDownPage: 'Finance',
      defaultSize: 'sm',
    },
  ),
];

export function widgetPreset(id: string): WidgetPreset | undefined {
  return WIDGET_PRESETS.find((item) => item.id === id);
}

/** The builder's form filled from a ready widget; the dashboard and who sees it stay as picked. */
export function draftFromPreset(payload: WidgetPresetPayload, base: WidgetDraft): WidgetDraft {
  return {
    ...base,
    widgetType: payload.widgetType,
    title: payload.title,
    spec: {
      ...DEFAULT_WIDGET_SPEC,
      dateField: defaultDateField(payload.spec.entity),
      ...payload.spec,
    },
    drillDownPage: payload.drillDownPage,
    defaultSize: payload.defaultSize,
  };
}

export function presetFromDraft(draft: WidgetDraft, title: string): WidgetPresetPayload {
  const { widgetType, spec, drillDownPage, defaultSize } = draft;
  return { widgetType, title, spec, drillDownPage, defaultSize };
}
