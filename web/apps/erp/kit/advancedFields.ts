import type { ErpEntityField } from './entity';

/**
 * Fields the longest forms fold under "Advanced options", by entity: ones most
 * records leave blank or at their default. A required field is never folded.
 */
const ADVANCED: Readonly<Record<string, readonly string[]>> = {
  Employee: [
    'probation_end_date',
    'personal_email',
    'nationality',
    'gender',
    'address',
    'emergency_contact_name',
    'emergency_contact_phone',
    'emergency_contact_relationship',
    'termination_date',
    'overtime_pay',
    'tax_id',
    'social_security_number',
  ],
  RecurringInvoice: ['currency', 'warehouse_id', 'sales_rep_id', 'reference', 'terms'],
  SalaryComponent: [
    'statutory_code',
    'starts_on',
    'ends_on',
    'max_base',
    'deduct_before_tax',
    'counts_for_leaving',
  ],
  VendorItem: ['valid_from', 'valid_to', 'lead_time_days', 'notes'],
};

/** Splits a form's fields into the ones always shown and the ones folded away. */
export function splitAdvanced(
  entity: string,
  fields: readonly ErpEntityField[],
): { readonly shown: readonly ErpEntityField[]; readonly advanced: readonly ErpEntityField[] } {
  const keys = ADVANCED[entity] ?? [];
  const folds = (field: ErpEntityField) => !field.required && keys.includes(field.key);
  const advanced = fields.filter(folds);
  if (advanced.length < 2) return { shown: fields, advanced: [] };
  return { shown: fields.filter((field) => !folds(field)), advanced };
}
