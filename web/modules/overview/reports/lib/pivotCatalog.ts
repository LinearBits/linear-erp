import type { PlatformCategory } from '@linearbits/sdk';
import { plural } from '@/lib/utils/plural';

/**
 * The pivot catalog: the record types a pivot can group, each with readable
 * dimensions (no raw ids), numeric measures, and a date field the list filter
 * accepts for the period. `pivot.test.ts` checks every field against the
 * backend's entity schemas.
 */

type PivotDimensionKind = 'text' | 'enum' | 'boolean' | 'month' | 'year';

export interface PivotDimension {
  /** Unique in its entity: the field, or `field:month` for a date bucket. */
  readonly id: string;
  readonly field: string;
  readonly label: string;
  readonly kind: PivotDimensionKind;
  /** How a row opens the record list: by status tab or by search. */
  readonly drill?: 'status' | 'q' | undefined;
}

interface PivotMeasureField {
  readonly field: string;
  readonly label: string;
  readonly money?: boolean | undefined;
}

export interface PivotEntity {
  readonly id: string;
  readonly entity: string;
  readonly label: string;
  /** Sidebar group, for the hue and the picker's grouping. */
  readonly group: PlatformCategory;
  readonly permission: string;
  /** Any one enabled is enough. */
  readonly backendModules: readonly string[];
  /** The date the period filters on (an indexed filter field of the entity). */
  readonly dateField: string;
  /** The date field holds a calendar day (a `date` column), not a moment. */
  readonly dateIsDay?: boolean | undefined;
  readonly dateLabel: string;
  readonly dimensions: readonly PivotDimension[];
  readonly measures: readonly PivotMeasureField[];
  /** The record list rows drill into. */
  readonly surface?: { readonly module: string; readonly id: string } | undefined;
  /**
   * The records a pivot counts unless it groups by `field`, as the ERP's own
   * reports count them (`runReport` datasets): voided, draft and cancelled
   * records are left out.
   */
  readonly counted?: PivotCounted | undefined;
  /** A field telling apart records whose amounts do not add up (money in and out). */
  readonly kind?: { readonly field: string; readonly label: string } | undefined;
  /** Each record's currency: amounts are in the record's own. */
  readonly currencyField?: string | undefined;
}

export interface PivotCounted {
  readonly field: string;
  readonly values: readonly string[];
  /** What is counted, for the note: "Completed sales only". */
  readonly note: string;
}

const dim = (
  field: string,
  label: string,
  kind: PivotDimensionKind = 'enum',
  drill?: 'status' | 'q',
): PivotDimension => ({
  id: kind === 'month' || kind === 'year' ? `${field}:${kind}` : field,
  field,
  label,
  kind,
  drill,
});

const status = dim('status', 'Status', 'enum', 'status');
const month = (field: string, label: string) => dim(field, `${label} (month)`, 'month');
const year = (field: string, label: string) => dim(field, `${label} (year)`, 'year');

export const PIVOT_ENTITIES: readonly PivotEntity[] = [
  {
    id: 'sales',
    entity: 'Sale',
    label: 'Till sales',
    group: 'Sales',
    permission: 'sales:view',
    backendModules: ['pos', 'sales'],
    dateField: 'sale_date',
    dateLabel: 'Sale date',
    surface: { module: 'pos', id: 'sales' },
    counted: {
      field: 'status',
      values: ['completed', 'partially_refunded'],
      note: 'Completed sales only: voided and fully refunded sales are left out.',
    },
    currencyField: 'currency',
    dimensions: [
      month('sale_date', 'Sale date'),
      status,
      dim('payment_method', 'Payment method'),
      dim('cashier_name', 'Cashier', 'text', 'q'),
      dim('customer_name', 'Customer', 'text', 'q'),
      year('sale_date', 'Sale date'),
      dim('currency', 'Currency', 'text'),
    ],
    measures: [
      { field: 'total', label: 'Sale value', money: true },
      { field: 'subtotal', label: 'Subtotal', money: true },
      { field: 'tax', label: 'Tax', money: true },
      { field: 'discount', label: 'Discount', money: true },
    ],
  },
  {
    id: 'invoices',
    entity: 'Invoice',
    label: 'Invoices',
    group: 'Sales',
    permission: 'invoices:view',
    backendModules: ['sales', 'accounting'],
    dateField: 'invoice_date',
    dateLabel: 'Invoice date',
    surface: { module: 'sales', id: 'invoices' },
    counted: {
      field: 'status',
      values: ['sent', 'partially_paid', 'paid', 'overdue'],
      note: 'Issued invoices only: drafts and cancelled invoices are left out.',
    },
    kind: { field: 'invoice_type', label: 'customer invoices, credit notes and supplier bills' },
    currencyField: 'currency',
    dimensions: [
      status,
      dim('customer_name', 'Customer', 'text', 'q'),
      dim('invoice_type', 'Type'),
      dim('payment_status', 'Payment status'),
      dim('currency', 'Currency', 'text'),
      month('invoice_date', 'Invoice date'),
      year('invoice_date', 'Invoice date'),
    ],
    measures: [
      { field: 'total', label: 'Invoiced amount', money: true },
      { field: 'balance_due', label: 'Balance due', money: true },
      { field: 'amount_paid', label: 'Paid', money: true },
      { field: 'tax', label: 'Tax', money: true },
    ],
  },
  {
    id: 'sales-orders',
    entity: 'SalesOrder',
    label: 'Sales orders',
    group: 'Sales',
    permission: 'sales_orders:view',
    backendModules: ['sales'],
    dateField: 'created_at',
    dateLabel: 'Created',
    surface: { module: 'sales', id: 'orders' },
    dimensions: [
      status,
      dim('customer_name', 'Customer', 'text', 'q'),
      dim('payment_status', 'Payment status'),
      dim('order_type', 'Order type'),
      month('created_at', 'Created'),
    ],
    measures: [
      { field: 'total', label: 'Order value', money: true },
      { field: 'subtotal', label: 'Subtotal', money: true },
      { field: 'discount_amount', label: 'Discount', money: true },
    ],
  },
  {
    id: 'quotations',
    entity: 'Quotation',
    label: 'Quotations',
    group: 'Sales',
    permission: 'quotations:view',
    backendModules: ['sales'],
    dateField: 'created_at',
    dateLabel: 'Created',
    surface: { module: 'sales', id: 'quotations' },
    dimensions: [
      status,
      dim('customer_name', 'Customer', 'text', 'q'),
      month('created_at', 'Created'),
    ],
    measures: [
      { field: 'total', label: 'Quoted value', money: true },
      { field: 'subtotal', label: 'Subtotal', money: true },
    ],
  },
  {
    id: 'returns',
    entity: 'Return',
    label: 'Returns',
    group: 'Sales',
    permission: 'returns:view',
    backendModules: ['returns', 'sales'],
    dateField: 'created_at',
    dateLabel: 'Created',
    surface: { module: 'returns', id: 'refunds' },
    dimensions: [
      dim('payment_method_refunded', 'Refunded to'),
      dim('cashier_name', 'Cashier', 'text'),
      dim('customer_name', 'Customer', 'text', 'q'),
      status,
      month('created_at', 'Created'),
    ],
    measures: [
      { field: 'total', label: 'Refunded', money: true },
      { field: 'restocking_fee', label: 'Restocking fees', money: true },
    ],
  },
  {
    id: 'customers',
    entity: 'Customer',
    label: 'Customers',
    group: 'Customers',
    permission: 'customers:view',
    backendModules: ['customers'],
    dateField: 'created_at',
    dateLabel: 'Joined',
    surface: { module: 'customers', id: 'directory' },
    dimensions: [
      status,
      dim('customer_type', 'Customer type'),
      dim('customer_category', 'Category'),
      dim('loyalty_tier', 'Loyalty tier'),
      dim('billing_city', 'City', 'text'),
      dim('country', 'Country', 'text'),
      month('created_at', 'Joined'),
    ],
    measures: [
      { field: 'total_purchases', label: 'Lifetime purchases', money: true },
      { field: 'account_balance', label: 'Account balance', money: true },
      { field: 'total_orders', label: 'Orders' },
      { field: 'loyalty_points', label: 'Loyalty points' },
    ],
  },
  {
    id: 'products',
    entity: 'Product',
    label: 'Products',
    group: 'Operations',
    permission: 'product:view',
    backendModules: ['catalog'],
    dateField: 'created_at',
    dateLabel: 'Added',
    surface: { module: 'catalog', id: 'products' },
    dimensions: [
      dim('product_type', 'Product type'),
      dim('unit_of_measure', 'Unit', 'text'),
      dim('tax_category', 'Tax category'),
      dim('is_active', 'Active', 'boolean'),
      dim('track_inventory', 'Tracks stock', 'boolean'),
      month('created_at', 'Added'),
    ],
    measures: [
      { field: 'price', label: 'Price', money: true },
      { field: 'cost_price', label: 'Cost', money: true },
    ],
  },
  {
    id: 'stock-movements',
    entity: 'StockMovement',
    label: 'Stock movements',
    group: 'Operations',
    permission: 'stock_movements:view',
    backendModules: ['inventory'],
    dateField: 'created_at',
    dateLabel: 'Moved',
    surface: { module: 'inventory', id: 'movements' },
    dimensions: [
      dim('movement_type', 'Movement'),
      dim('reason', 'Reason'),
      dim('warehouse_name', 'Warehouse', 'text', 'q'),
      dim('product_name', 'Product', 'text', 'q'),
      month('created_at', 'Moved'),
    ],
    measures: [
      { field: 'quantity', label: 'Quantity' },
      { field: 'total_value', label: 'Value', money: true },
    ],
  },
  {
    id: 'purchase-orders',
    entity: 'PurchaseOrder',
    label: 'Purchase orders',
    group: 'Operations',
    permission: 'purchaseorder:view',
    backendModules: ['purchasing'],
    dateField: 'created_at',
    dateLabel: 'Created',
    surface: { module: 'purchasing', id: 'orders' },
    counted: {
      field: 'status',
      values: ['approved', 'sent', 'partially_received', 'received', 'closed'],
      note: 'Placed orders only: drafts, orders waiting for approval, and rejected and cancelled ones are left out.',
    },
    currencyField: 'currency',
    dimensions: [
      status,
      dim('payment_terms', 'Payment terms'),
      dim('shipping_method', 'Shipping'),
      month('created_at', 'Created'),
      dim('currency', 'Currency', 'text'),
    ],
    measures: [
      { field: 'total', label: 'Order value', money: true },
      { field: 'subtotal', label: 'Subtotal', money: true },
      { field: 'tax_total', label: 'Tax', money: true },
    ],
  },
  {
    id: 'payments',
    entity: 'Payment',
    label: 'Payments',
    group: 'Finance',
    permission: 'payments:view',
    backendModules: ['accounting'],
    dateField: 'paid_at',
    dateLabel: 'Paid',
    counted: { field: 'status', values: ['completed'], note: 'Completed payments only.' },
    kind: { field: 'direction', label: 'money in and money out' },
    currencyField: 'currency',
    dimensions: [
      dim('payment_method', 'Method'),
      dim('direction', 'Direction'),
      dim('payment_type', 'Payment type'),
      dim('status', 'Status'),
      dim('currency', 'Currency', 'text'),
      month('paid_at', 'Paid'),
    ],
    measures: [{ field: 'amount', label: 'Amount', money: true }],
  },
  {
    id: 'expenses',
    entity: 'Expense',
    label: 'Expenses',
    group: 'Finance',
    permission: 'expenses:view',
    backendModules: ['accounting'],
    dateField: 'created_at',
    dateLabel: 'Recorded',
    counted: {
      field: 'status',
      values: ['approved', 'paid'],
      note: 'Approved and paid expenses only: drafts, expenses waiting for approval, and rejected and cancelled ones are left out.',
    },
    dimensions: [
      dim('category', 'Category'),
      dim('status', 'Status'),
      month('created_at', 'Recorded'),
    ],
    measures: [{ field: 'amount', label: 'Amount', money: true }],
  },
  {
    id: 'tickets',
    entity: 'Ticket',
    label: 'Support tickets',
    group: 'Customers',
    permission: 'tickets:view',
    backendModules: ['tickets', 'support'],
    dateField: 'created_at',
    dateLabel: 'Opened',
    surface: { module: 'support', id: 'tickets' },
    dimensions: [
      dim('status', 'Status'),
      dim('priority', 'Priority'),
      dim('channel', 'Channel'),
      month('created_at', 'Opened'),
    ],
    measures: [],
  },
  {
    id: 'employees',
    entity: 'Employee',
    label: 'Employees',
    group: 'People',
    permission: 'employees:view',
    backendModules: ['hr'],
    dateField: 'created_at',
    dateLabel: 'Added',
    surface: { module: 'hr', id: 'employees' },
    dimensions: [
      dim('employment_status', 'Employment status'),
      dim('employment_type', 'Employment type'),
      dim('job_title', 'Job title', 'text', 'q'),
      dim('work_location', 'Work location', 'text'),
      year('hire_date', 'Hired'),
    ],
    measures: [],
  },
  {
    id: 'leave',
    entity: 'LeaveRequest',
    label: 'Leave requests',
    group: 'People',
    permission: 'leave_requests:view',
    backendModules: ['hr'],
    dateField: 'start_date',
    dateIsDay: true,
    dateLabel: 'Starts',
    surface: { module: 'hr', id: 'leave-requests' },
    dimensions: [status, month('start_date', 'Starts')],
    measures: [{ field: 'days', label: 'Days' }],
  },
  {
    id: 'payroll-runs',
    entity: 'PayrollRun',
    label: 'Payroll runs',
    group: 'People',
    permission: 'payroll_runs:view',
    backendModules: ['payroll'],
    dateField: 'created_at',
    dateLabel: 'Created',
    surface: { module: 'payroll', id: 'runs' },
    dimensions: [status, month('period_start', 'Period'), year('period_start', 'Period')],
    measures: [
      { field: 'total_gross', label: 'Gross pay', money: true },
      { field: 'total_net', label: 'Net pay', money: true },
      { field: 'total_tax', label: 'Income tax', money: true },
      { field: 'employee_count', label: 'Employees paid' },
    ],
  },
];

export function pivotEntity(id: string | null | undefined): PivotEntity | undefined {
  return PIVOT_ENTITIES.find((e) => e.id === id);
}

/** Every field a pivot of `entity` reads. */
export function pivotFields(entity: PivotEntity): string[] {
  const fields = new Set<string>(['id', entity.dateField]);
  for (const d of entity.dimensions) fields.add(d.field);
  for (const m of entity.measures) fields.add(m.field);
  for (const extra of [entity.counted?.field, entity.kind?.field, entity.currencyField]) {
    if (extra) fields.add(extra);
  }
  return [...fields];
}

/** The entity's records as a noun for `count` of them: "1 invoice", "2 invoices". */
export function recordNoun(entity: PivotEntity, count: number): string {
  const many = entity.label.toLowerCase();
  return plural(count, many.replace(/s$/, ''), many);
}
