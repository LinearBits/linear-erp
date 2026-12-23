import type { ErpEntityField } from '@erp/kit/entity';
import { expenseCategoryLabel } from '../paymentOptions';

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

function bookedTo(line: Readonly<Record<string, unknown>>): string {
  if (line['landed_cost'] === true) return 'Landed cost';
  if (line['fixed_asset'] === true) return 'Fixed assets';
  const category = text(line['expense_category']);
  return text(line['account_name']) || (category ? expenseCategoryLabel(category) : '');
}

/** A supplier bill's or credit note's lines in its detail, and where each one is booked. */
export const billItemsField: ErpEntityField = {
  key: 'items',
  label: 'Lines',
  type: 'json',
  column: false,
  form: false,
  readOnly: true,
  rows: {
    noun: 'line',
    fields: [
      { key: 'name', label: 'Description', type: 'text' },
      { key: 'quantity', label: 'Qty', type: 'number' },
      { key: 'net', label: 'Before tax', type: 'money' },
      { key: 'tax', label: 'Tax', type: 'money' },
      { key: 'booked', label: 'Booked to', type: 'text' },
    ],
    toRow: (item) => {
      const line = (item && typeof item === 'object' ? item : {}) as Record<string, unknown>;
      return {
        name: text(line['description']) || text(line['product_name']),
        quantity: line['quantity'],
        net: line['subtotal'],
        tax: line['tax_amount'],
        booked: bookedTo(line),
      };
    },
  },
};
