import type { ErpExportRequest } from '@erp-platform/api/platformApi';

export const EXPORTABLE_ENTITIES = [
  'Product',
  'ProductVariant',
  'Customer',
  'Vendor',
  'Sale',
  'SalesOrder',
  'Quotation',
  'Invoice',
  'PurchaseOrder',
  'Payment',
  'Expense',
  'Employee',
  'StockLevel',
  'StockMovement',
  'JournalEntry',
  'AuditLog',
] as const;
export type ExportableEntity = (typeof EXPORTABLE_ENTITIES)[number];

export const EXPORT_LABELS: Readonly<Record<ExportableEntity, string>> = {
  Product: 'Products',
  ProductVariant: 'Product variants',
  Customer: 'Customers',
  Vendor: 'Suppliers',
  Sale: 'Sales',
  SalesOrder: 'Sales orders',
  Quotation: 'Quotations',
  Invoice: 'Invoices and bills',
  PurchaseOrder: 'Purchase orders',
  Payment: 'Payments',
  Expense: 'Expenses',
  Employee: 'Employees',
  StockLevel: 'Stock levels',
  StockMovement: 'Stock movements',
  JournalEntry: 'Journal entries',
  AuditLog: 'Audit log',
};
export type ExportFormat = ErpExportRequest['format'];

export const isExportable = (value: string): value is ExportableEntity =>
  (EXPORTABLE_ENTITIES as readonly string[]).includes(value);

/** What the export form holds, as typed. */
interface ExportForm {
  readonly entity: ExportableEntity;
  readonly customEntity: string;
  readonly format: ExportFormat;
  readonly columns: string;
  readonly filters: string;
}

/**
 * The export request for the form: a custom entity name wins over the picked
 * one, blank columns or filter send none, and a filter must be a JSON object
 * (`null`, `0`, `false` and `''` count as none).
 */
export function exportRequest(
  form: ExportForm,
): { readonly request: ErpExportRequest } | { readonly filterError: string } {
  let filters: Record<string, unknown> | null = null;
  if (form.filters.trim()) {
    let value: unknown;
    try {
      value = JSON.parse(form.filters);
    } catch {
      return { filterError: 'The filter is not valid JSON.' };
    }
    if (value && (typeof value !== 'object' || Array.isArray(value))) {
      return { filterError: 'The filter must be a JSON object, like {"status": "active"}.' };
    }
    filters = value ? (value as Record<string, unknown>) : null;
  }
  const columns = form.columns
    .split(',')
    .map((c) => c.trim())
    .filter(Boolean);
  return {
    request: {
      entity_name: form.customEntity.trim() || form.entity,
      format: form.format,
      ...(columns.length > 0 ? { columns } : {}),
      ...(filters ? { filters } : {}),
    },
  };
}
