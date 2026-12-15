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
});
