import { describe, expect, it } from 'vitest';
import { exportRequest, isExportable } from './exportRequest';

const form: Parameters<typeof exportRequest>[0] = {
  entity: 'Product',
  customEntity: '',
  format: 'csv',
  columns: '',
  filters: '',
};

describe('export request', () => {
  it('sends the picked entity and format, with no columns or filter when blank', () => {
    expect(exportRequest(form)).toEqual({ request: { entity_name: 'Product', format: 'csv' } });
  });

  it('prefers a custom entity and trims the column list', () => {
    expect(
      exportRequest({
        ...form,
        customEntity: '  LoyaltyAccount ',
        format: 'json',
        columns: ' id, name ,, sku ',
      }),
    ).toEqual({
      request: { entity_name: 'LoyaltyAccount', format: 'json', columns: ['id', 'name', 'sku'] },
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
      filterError: 'The filter is not valid JSON.',
    });
    for (const filters of ['[1]', '"x"', '12']) {
      expect(exportRequest({ ...form, filters })).toHaveProperty('filterError');
    }
  });

  it('knows the exportable entities', () => {
    expect(isExportable('Invoice')).toBe(true);
    expect(isExportable('Nope')).toBe(false);
  });
});
