import { describe, expect, it } from 'vitest';
import { dayRangeLabel } from '@erp/kit/days';
import { formatDate } from '@erp/kit/format';
import { dayLabel, firstDay, periodLabel } from './labels';

describe('payroll labels', () => {
  it('finds the first value that holds a day', () => {
    expect(firstDay(null, '2026-03-31T23:30:00Z', '2026-04-02')).toBe('2026-03-31');
    expect(firstDay(undefined, 'soon', 7)).toBeNull();
  });

  it('labels the first value that holds a day', () => {
    expect(dayLabel(null, '2026-03-31T10:00:00Z')).toBe(formatDate('2026-03-31'));
    expect(dayLabel(undefined, 'soon')).toBe('—');
  });

  it('labels a period only when both ends are days', () => {
    expect(periodLabel({ period_start: '2026-03-01', period_end: '2026-03-31' })).toBe(
      dayRangeLabel('2026-03-01', '2026-03-31'),
    );
    expect(periodLabel({ period_start: '2026-03-01' })).toBe('—');
  });
});
