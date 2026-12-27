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
  readonly columns: readonly string[];
  readonly filters: string;
}

/**
 * The export request for the form: a custom entity name wins over the picked
 * one, no columns or filter send none (a JSON file always has every column), and
 * a filter must be a JSON object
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
      return {
        filterError: 'The filter is not written correctly. Use the form {"status": "active"}.',
      };
    }
    if (value && (typeof value !== 'object' || Array.isArray(value))) {
      return {
        filterError: 'The filter must name a field and its value, like {"status": "active"}.',
      };
    }
    filters = value ? (value as Record<string, unknown>) : null;
  }
  return {
    request: {
      entity_name: form.customEntity.trim() || form.entity,
      format: form.format,
      ...(form.format === 'csv' && form.columns.length > 0 ? { columns: form.columns } : {}),
      ...(filters ? { filters } : {}),
    },
  };
}
