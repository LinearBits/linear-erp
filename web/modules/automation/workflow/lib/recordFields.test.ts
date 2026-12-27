import { describe, expect, it } from 'vitest';
import {
  answerText,
  aRecord,
  fieldText,
  findField,
  parseRecordFields,
  writableFields,
} from './recordFields';

describe('recordFields', () => {
  it('names a field in words, and one the company made itself by its own name alone', () => {
    expect(fieldText('customer_id')).toBe('Customer');
    expect(fieldText('customer.tier')).toBe('Customer, tier');
    expect(fieldText('custom_fields.delivery_area')).toBe('Delivery area');
    expect(answerText('record.custom_fields.region')).toBe('Region');
    expect(fieldText('customer.custom_fields.region')).toBe('Customer, region');
    expect(fieldText('custom_fields')).toBe('Custom fields');
  });

  it('lists the fields the company made itself one by one, not all of them in one', () => {
    const fields = parseRecordFields({
      fields: [
        { name: 'total', label: 'Total', kind: 'number' },
        { name: 'due_date', kind: 'date' },
        { name: 'custom_fields', label: 'Custom fields', kind: 'data' },
        { name: 'custom_fields.region', label: 'Region', kind: 'text', options: ['Cairo'] },
        { name: '' },
      ],
    });
    expect(fields.map(({ name, label }) => [name, label])).toEqual([
      ['total', 'Total'],
      ['due_date', 'Due date'],
      ['custom_fields.region', 'Region'],
    ]);
    expect(findField(fields, 'custom_fields.region')?.options).toEqual(['Cairo']);
    expect(findField(fields, 'total')).toEqual({ name: 'total', label: 'Total', kind: 'number' });
    expect(findField(fields, 'region')).toBeUndefined();
  });

  it('offers a step that writes a record only what the ERP does not fill in itself', () => {
    const fields = parseRecordFields({
      fields: [{ name: 'id' }, { name: 'note' }, { name: 'updated_at' }, { name: 'total' }],
    });
    expect(writableFields(fields).map(({ name }) => name)).toEqual(['note', 'total']);
  });

  it('names a kind of record inside a sentence', () => {
    expect(aRecord('SalesOrder')).toBe('a sales order');
    expect(aRecord('Invoice')).toBe('an invoice');
    expect(aRecord('User')).toBe('a user');
    expect(aRecord('')).toBe('a record');
  });
});
