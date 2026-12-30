import type { ErpEntityField } from '@erp/kit/entity';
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

export type ExportFilterOperator = 'eq' | 'ne' | 'gte' | 'lte' | 'gt' | 'lt';

export interface ExportFilterRule {
  readonly id: string;
  readonly field: string;
  readonly operator: ExportFilterOperator;
  readonly value: string;
}

export interface OperatorChoice {
  readonly value: ExportFilterOperator;
  readonly label: string;
}

const ORDERED_OPERATORS: readonly OperatorChoice[] = [
  { value: 'eq', label: 'equals' },
  { value: 'ne', label: 'is not' },
  { value: 'gte', label: 'at least' },
  { value: 'lte', label: 'at most' },
  { value: 'gt', label: 'greater than' },
  { value: 'lt', label: 'less than' },
];

const DATE_OPERATORS: readonly OperatorChoice[] = [
  { value: 'eq', label: 'on date' },
  { value: 'ne', label: 'not on date' },
  { value: 'gte', label: 'on or after' },
  { value: 'lte', label: 'on or before' },
];

const EXACT_OPERATORS: readonly OperatorChoice[] = [
  { value: 'eq', label: 'is' },
  { value: 'ne', label: 'is not' },
];

const NUMERIC_TYPES = new Set(['number', 'money', 'integer']);
const DATE_TYPES = new Set(['date', 'datetime']);

export function filterOperatorsForField(
  field?: Pick<ErpEntityField, 'type' | 'options'>,
): readonly OperatorChoice[] {
  if (!field) return EXACT_OPERATORS;
  if (
    field.type === 'boolean' ||
    field.type === 'enum' ||
    field.type === 'ref' ||
    field.options?.length
  ) {
    return EXACT_OPERATORS;
  }
  if (DATE_TYPES.has(field.type)) return DATE_OPERATORS;
  if (NUMERIC_TYPES.has(field.type)) return ORDERED_OPERATORS;
  return EXACT_OPERATORS;
}

export function defaultOperatorValue(field?: ErpEntityField): string {
  if (!field) return '';
  if (field.type === 'boolean') return 'true';
  if (field.options?.length) return field.options[0]!.value;
  return '';
}

function parseRuleValue(
  raw: string,
  field: ErpEntityField | undefined,
  rowNum: number,
): { readonly value: unknown } | { readonly error: string } {
  const trimmed = raw.trim();
  if (!trimmed) {
    const label = field?.label ?? 'that filter row';
    return { error: `Enter a value for ${label} (filter row ${rowNum}).` };
  }
  if (field?.type === 'boolean') {
    if (trimmed === 'true') return { value: true };
    if (trimmed === 'false') return { value: false };
    return { error: `Choose Yes or No for ${field.label} (filter row ${rowNum}).` };
  }
  if (field && NUMERIC_TYPES.has(field.type)) {
    const parsed = Number(trimmed);
    if (!Number.isFinite(parsed)) {
      return { error: `Enter a valid number for ${field.label} (filter row ${rowNum}).` };
    }
    return { value: parsed };
  }
  return { value: trimmed };
}

export function compileExportFilterRules(
  rules: readonly ExportFilterRule[],
  fields: readonly ErpEntityField[],
): { readonly filters: Record<string, unknown> | null } | { readonly filterError: string } {
  const byKey = new Map(fields.map((f) => [f.key, f]));
  const out: Record<string, unknown> = Object.create(null);
  for (let i = 0; i < rules.length; i++) {
    const rule = rules[i]!;
    const fieldKey = rule.field.trim();
    const rawValue = rule.value;
    if (!fieldKey && !rawValue.trim()) continue;
    if (!fieldKey) {
      return { filterError: `Choose a field for filter row ${i + 1}, or remove it.` };
    }
    const field = byKey.get(fieldKey);
    if (fields.length && !field) {
      return { filterError: `Choose an available field for filter row ${i + 1}.` };
    }
    const parsed = parseRuleValue(rawValue, field, i + 1);
    if ('error' in parsed) return { filterError: parsed.error };
    const existing = out[fieldKey];
    const opKey = `$${rule.operator}`;
    if (
      existing !== undefined &&
      (rule.operator === 'eq' ||
        existing === null ||
        typeof existing !== 'object' ||
        Object.hasOwn(existing, opKey))
    ) {
      return {
        filterError: `Filter row ${i + 1} would replace a condition on ${field?.label ?? fieldKey}. Change it or remove the earlier rule.`,
      };
    }
    if (rule.operator === 'eq') {
      out[fieldKey] = parsed.value;
      continue;
    }
    const existingObj =
      existing && typeof existing === 'object' && !Array.isArray(existing)
        ? (existing as Record<string, unknown>)
        : {};
    out[fieldKey] = { ...existingObj, [opKey]: parsed.value };
  }
  return { filters: Object.keys(out).length > 0 ? out : null };
}

/** What the export form holds, as typed. */
interface ExportForm {
  readonly entity: ExportableEntity;
  readonly customEntity: string;
  readonly format: ExportFormat;
  readonly columns: readonly string[];
  readonly filters: string;
  readonly filterRules?: readonly ExportFilterRule[];
  readonly fields?: readonly ErpEntityField[];
  readonly useRawFilters?: boolean;
}

/**
 * The export request for the form: a custom entity name wins over the picked
 * one, no columns or filter send none (a JSON file always has every column), and
 * structured filter rules compile into API filters (with optional raw JSON mode).
 */
export function exportRequest(
  form: ExportForm,
): { readonly request: ErpExportRequest } | { readonly filterError: string } {
  let filters: Record<string, unknown> | null = null;
  const rawMode = form.useRawFilters ?? form.filterRules === undefined;
  if (!rawMode && form.filterRules) {
    const compiled = compileExportFilterRules(form.filterRules, form.fields ?? []);
    if ('filterError' in compiled) return compiled;
    filters = compiled.filters;
  } else if (form.filters.trim()) {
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
