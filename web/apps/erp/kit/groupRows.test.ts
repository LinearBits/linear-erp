import { describe, expect, it } from 'vitest';
import type { ErpEntityField, ErpEntitySurface } from '@erp/kit/entity';
import { formatGroupSubtotal, groupableFields, groupRecordsByField } from './groupRows';

const STATUS: ErpEntityField = {
  key: 'status',
  label: 'Status',
  type: 'enum',
  column: true,
  options: [
    { value: 'open', label: 'Open' },
    { value: 'paid', label: 'Paid' },
  ],
};
const TOTAL: ErpEntityField = { key: 'total', label: 'Total', type: 'money', column: true };
const NAME: ErpEntityField = { key: 'name', label: 'Name', type: 'text', column: true };

const SURFACE: ErpEntitySurface = {
  id: 'invoices',
  entity: 'Invoice',
  title: 'Invoices',
  noun: 'Invoice',
  resource: 'invoices',
  fields: [NAME, STATUS, TOTAL],
};

describe('groupRows', () => {
  it('picks enum/boolean/ref table columns and computes per-group money subtotals', () => {
    expect(groupableFields(SURFACE).map((f) => f.key)).toEqual(['status']);
    const groups = groupRecordsByField(
      [
        { id: '1', name: 'INV-1', status: 'open', total: 100, currency: 'USD' },
        { id: '2', name: 'INV-2', status: 'paid', total: 250, currency: 'USD' },
        { id: '3', name: 'INV-3', status: 'open', total: 50, currency: 'USD' },
      ],
      STATUS,
      (row) => (row['status'] === 'open' ? 'Open' : 'Paid'),
      [NAME, STATUS, TOTAL],
      'USD',
    );
    expect(groups.map((g) => `${g.label}:${g.rows.length}`)).toEqual(['Open:2', 'Paid:1']);
    expect(formatGroupSubtotal(groups[0]!.totals, TOTAL, 'USD')).toContain('150');
    expect(formatGroupSubtotal(groups[1]!.totals, TOTAL, 'USD')).toContain('250');
  });
});
