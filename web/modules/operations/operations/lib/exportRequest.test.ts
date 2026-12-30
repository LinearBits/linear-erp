import { describe, expect, it } from 'vitest';
import type { ErpEntityField } from '@erp/kit/entity';
import { exportRequest, isExportable } from './exportRequest';

const form: Parameters<typeof exportRequest>[0] = {
  entity: 'Product',
  customEntity: '',
  format: 'csv',
  columns: [],
  filters: '',
};

describe('export request', () => {
  it('sends the picked entity and format, with no columns or filter when blank', () => {
    expect(exportRequest(form)).toEqual({ request: { entity_name: 'Product', format: 'csv' } });
  });

  it('prefers a custom entity and sends the ticked columns of a CSV only', () => {
    const custom = { ...form, customEntity: '  LoyaltyAccount ', columns: ['name', 'sku'] };
    expect(exportRequest(custom)).toEqual({
      request: { entity_name: 'LoyaltyAccount', format: 'csv', columns: ['name', 'sku'] },
    });
    expect(exportRequest({ ...custom, format: 'json' })).toEqual({
      request: { entity_name: 'LoyaltyAccount', format: 'json' },
    });
  });

  it('sends an object filter and drops a falsy one', () => {
    expect(exportRequest({ ...form, filters: '{"status": "active"}' })).toEqual({
      request: { entity_name: 'Product', format: 'csv', filters: { status: 'active' } },
    });
    for (const filters of ['null', '0', 'false', '""', '   ']) {
      expect(exportRequest({ ...form, filters })).toEqual({
        request: { entity_name: 'Product', format: 'csv' },
      });
    }
  });

  it('refuses a filter that is not a JSON object', () => {
    expect(exportRequest({ ...form, filters: '{status' })).toEqual({
      filterError: 'The filter is not written correctly. Use the form {"status": "active"}.',
    });
    for (const filters of ['[1]', '"x"', '12']) {
      expect(exportRequest({ ...form, filters })).toHaveProperty('filterError');
    }
  });

  it('compiles structured filter rules with typed values and range operators', () => {
    const fields: ErpEntityField[] = [
      { key: 'status', label: 'Status', type: 'enum', options: [{ value: 'sent', label: 'Sent' }] },
      { key: 'total', label: 'Total', type: 'money' },
      { key: 'is_active', label: 'Active', type: 'boolean' },
    ];
    expect(
      exportRequest({
        ...form,
        fields,
        filterRules: [
          { id: '1', field: 'status', operator: 'eq', value: 'sent' },
          { id: '2', field: 'total', operator: 'gte', value: '100' },
          { id: '3', field: 'total', operator: 'lte', value: '500' },
          { id: '4', field: 'is_active', operator: 'ne', value: 'false' },
        ],
      }),
    ).toEqual({
      request: {
        entity_name: 'Product',
        format: 'csv',
        filters: {
          status: 'sent',
          total: { $gte: 100, $lte: 500 },
          is_active: { $ne: false },
        },
      },
    });
  });

  it('refuses an incomplete or invalid structured filter rule', () => {
    const fields: ErpEntityField[] = [{ key: 'total', label: 'Total', type: 'money' }];
    expect(
      exportRequest({
        ...form,
        fields,
        filterRules: [{ id: '1', field: 'total', operator: 'gte', value: 'abc' }],
      }),
    ).toHaveProperty('filterError');
  });

  it('rejects rules that overwrite another condition or refer to a removed field', () => {
    const fields: ErpEntityField[] = [{ key: 'total', label: 'Total', type: 'money' }];
    const first = { id: '1', field: 'total', operator: 'gte', value: '2' } as const;
    for (const operator of ['gte', 'eq'] as const) {
      const second = { ...first, id: '2', operator, value: '5' };
      expect(exportRequest({ ...form, fields, filterRules: [first, second] })).toHaveProperty(
        'filterError',
      );
    }
    expect(
      exportRequest({ ...form, fields, filterRules: [{ ...first, field: 'missing' }] }),
    ).toHaveProperty('filterError');
  });

  it('knows the exportable entities', () => {
    expect(isExportable('Invoice')).toBe(true);
    expect(isExportable('Nope')).toBe(false);
  });
});
