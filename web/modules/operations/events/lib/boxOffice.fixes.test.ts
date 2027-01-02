import { describe, expect, it } from 'vitest';
import { attendance } from './attendance';
import { salesWindowStatus, TYPE_FIELDS } from './boxOffice';

describe('boxOffice sales windows & inactive attendance', () => {
  it('includes sales_start in TYPE_FIELDS and classifies salesWindowStatus', () => {
    expect(TYPE_FIELDS).toContain('sales_start');
    const now = new Date('2026-12-01T12:00:00Z');
    expect(salesWindowStatus({ id: 't1' }, now)).toBe('open');
    expect(salesWindowStatus({ id: 't2', sales_start: '2026-12-01T13:00:00Z' }, now)).toBe(
      'not_started',
    );
    expect(salesWindowStatus({ id: 't3', sales_end: '2026-12-01T11:00:00Z' }, now)).toBe('ended');
    expect(
      salesWindowStatus(
        { id: 't4', sales_start: '2026-12-01T10:00:00Z', sales_end: '2026-12-01T14:00:00Z' },
        now,
      ),
    ).toBe('open');
  });

  it('sets left: 0 for inactive ticket types in attendance while preserving item keys', () => {
    const out = attendance(
      [{ id: 'k1', status: 'issued', ticket_type_id: 'tt-off' }],
      [{ id: 'tt-off', name: 'VIP Off-sale', quantity_available: 12, status: 'inactive' }],
      20,
    );
    expect(out.byType).toEqual([
      {
        id: 'tt-off',
        name: 'VIP Off-sale',
        sold: 1,
        checkedIn: 0,
        left: 0,
        places: 1,
      },
    ]);
  });
});
