import { describe, expect, it } from 'vitest';
import { monthLabel } from '@erp/kit/format';
import { entryMonth, fieldText, isMonth, runOutcome, runSummary } from './format';

describe('asset formatting helpers', () => {
  it('reads text fields only', () => {
    expect(fieldText({ id: 'a', name: 'Van' }, 'name')).toBe('Van');
    expect(fieldText({ id: 'a', cost: 12 }, 'cost')).toBe('');
    expect(fieldText(undefined, 'name')).toBe('');
  });

  it('takes the period label, then the entry date month', () => {
    expect(entryMonth({ id: 'e', period_label: '2026-03', entry_date: '2026-04-01' })).toBe(
      '2026-03',
    );
    expect(entryMonth({ id: 'e', entry_date: '2026-04-30' })).toBe('2026-04');
    expect(entryMonth(undefined)).toBe('');
  });

  it('recognises a YYYY-MM month', () => {
    expect(isMonth('2026-03')).toBe(true);
    expect(isMonth('2026-3')).toBe(false);
    expect(isMonth('')).toBe(false);
  });

  it('warns when the run left schedules unposted instead of claiming success', () => {
    expect(runOutcome(1, 0)).toEqual({
      message: 'Posted 1 month of depreciation',
      tone: 'success',
    });
    expect(runOutcome(0, 0).tone).toBe('success');
    expect(runOutcome(3, 1)).toEqual({
      message: 'Posted 3 months of depreciation; 1 schedule could not post',
      tone: 'warn',
    });
    expect(runOutcome(0, 2)).toEqual({
      message: 'Depreciation did not post: 2 schedules could not post',
      tone: 'error',
    });
  });

  it('words what the run panel knows, leaving out what is still unknown', () => {
    expect(runSummary(2, '2026-03')).toBe(
      `2 active schedules · last posted ${monthLabel('2026-03')}.`,
    );
    expect(runSummary(1, '')).toBe('1 active schedule · nothing posted yet.');
    expect(runSummary(1, null)).toBe('1 active schedule.');
    expect(runSummary(null, '')).toBe('Nothing posted yet.');
    expect(runSummary(null, '2026-03')).toBe(`Last posted ${monthLabel('2026-03')}.`);
    expect(runSummary(null, null)).toBe('');
    expect(runSummary(null, 'Q1 2026')).toBe('Last posted Q1 2026.');
  });
});
