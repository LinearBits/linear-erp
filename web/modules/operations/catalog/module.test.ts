import { describe, expect, it } from 'vitest';
import { isRecordLocked } from '@erp/kit/entity';
import catalog from './module';

describe('catalog module', () => {
  it('offers no edit of a unit the platform ships: the server writes only a company’s own units', () => {
    const units = catalog.entities?.find((s) => s.id === 'units');
    expect(units).toBeDefined();
    expect(isRecordLocked(units!, { id: 'kg', name: 'Kilogram', is_system: true })).toBe(true);
    expect(isRecordLocked(units!, { id: 'crate', name: 'Crate', is_system: false })).toBe(false);
  });

  it('sets who a product is bought from, how it is reordered and how it is tracked', () => {
    const keys = (id: string) =>
      catalog.entities?.find((s) => s.id === id)?.fields.map((f) => f.key);
    expect(keys('products')).toEqual(
      expect.arrayContaining([
        'supplier_id',
        'lead_time_days',
        'reorder_quantity',
        'max_stock_level',
        'track_serial_numbers',
        'track_batches',
        'allow_negative_stock',
      ]),
    );
    expect(keys('variants')).toEqual(
      expect.arrayContaining(['reorder_quantity', 'track_serial_numbers', 'track_batches']),
    );
  });
});
