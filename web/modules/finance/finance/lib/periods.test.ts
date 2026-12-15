import { describe, expect, it } from 'vitest';
import { monthLabel } from '@erp/kit/format';
import {
  addMonths,
  asOfPresetDay,
  comparisonDay,
  comparisonRange,
  companyDay,
  presetOf,
  presetRange,
  rangeProblem,
  rangeTitle,
  trendWindows,
  wholeMonths,
} from './periods';

const TODAY = '2026-11-28';

describe('finance report periods', () => {
  it('uses the company day near UTC midnight', () => {
    const now = new Date('2026-11-28T22:30:00Z');
    expect(companyDay('Africa/Cairo', now)).toBe('2026-11-29');
    expect(companyDay('America/New_York', now)).toBe('2026-11-28');
    expect(companyDay('Invalid/Zone', now)).toBe('2026-11-28');
  });
  it('resolves the presets as of a day', () => {
    expect(presetRange('this-month', TODAY)).toEqual({ from: '2026-11-01', to: TODAY });
    expect(presetRange('last-month', TODAY)).toEqual({ from: '2026-10-01', to: '2026-10-31' });
    expect(presetRange('this-quarter', TODAY)).toEqual({ from: '2026-10-01', to: TODAY });
    expect(presetRange('last-quarter', TODAY)).toEqual({ from: '2026-07-01', to: '2026-09-30' });
    expect(presetRange('ytd', TODAY)).toEqual({ from: '2026-01-01', to: TODAY });
    expect(presetRange('last-year', TODAY)).toEqual({ from: '2025-01-01', to: '2025-12-31' });
    expect(presetRange('last-quarter', '2026-02-10')).toEqual({
      from: '2025-10-01',
      to: '2025-12-31',
    });
  });

  it('recognises a preset range and reports custom ones as null', () => {
    expect(presetOf({ from: '2026-10-01', to: '2026-10-31' }, TODAY)).toBe('last-month');
    expect(presetOf({ from: '2026-10-02', to: '2026-10-31' }, TODAY)).toBeNull();
  });

  it('clamps month arithmetic to the end of shorter months', () => {
    expect(addMonths('2026-03-31', -1)).toBe('2026-02-28');
    expect(addMonths('2024-03-31', -1)).toBe('2024-02-29');
    expect(addMonths('2026-01-15', -2)).toBe('2025-11-15');
    expect(wholeMonths({ from: '2026-07-01', to: '2026-09-30' })).toBe(3);
    expect(wholeMonths({ from: '2026-07-02', to: '2026-09-30' })).toBeNull();
  });

  it('compares with the period before of the same shape', () => {
    expect(comparisonRange({ from: '2026-07-01', to: '2026-09-30' }, 'previous')).toEqual({
      from: '2026-04-01',
      to: '2026-06-30',
    });
    // Month to date: the same days of the month before.
    expect(comparisonRange({ from: '2026-11-01', to: TODAY }, 'previous')).toEqual({
      from: '2026-10-01',
      to: '2026-10-28',
    });
    // Quarter and year to date move back a quarter and a year.
    expect(comparisonRange({ from: '2026-10-01', to: TODAY }, 'previous')).toEqual({
      from: '2026-07-01',
      to: '2026-08-28',
    });
    expect(comparisonRange({ from: '2026-01-01', to: TODAY }, 'previous')).toEqual({
      from: '2025-01-01',
      to: '2025-11-28',
    });
    // Any other range: as many days just before.
    expect(comparisonRange({ from: '2026-11-10', to: '2026-11-19' }, 'previous')).toEqual({
      from: '2026-10-31',
      to: '2026-11-09',
    });
    expect(comparisonRange({ from: '2026-11-10', to: '2026-11-19' }, 'year')).toEqual({
      from: '2025-11-10',
      to: '2025-11-19',
    });
    expect(comparisonRange({ from: '2026-11-10', to: '2026-11-19' }, 'off')).toBeNull();
    expect(comparisonRange({ from: '2026-11-19', to: '2026-11-10' }, 'previous')).toBeNull();
  });

  it('dates balance sheet comparisons', () => {
    expect(asOfPresetDay('month-end', TODAY)).toBe('2026-10-31');
    expect(asOfPresetDay('quarter-end', TODAY)).toBe('2026-09-30');
    expect(asOfPresetDay('year-end', TODAY)).toBe('2025-12-31');
    expect(comparisonDay('2026-10-31', 'previous')).toBe('2026-09-30');
    expect(comparisonDay(TODAY, 'previous')).toBe('2026-10-28');
    expect(comparisonDay(TODAY, 'year')).toBe('2025-11-28');
    expect(comparisonDay(TODAY, 'off')).toBeNull();
  });

  it('flags ranges that cannot be reported', () => {
    expect(rangeProblem({ from: '2026-11-02', to: '2026-11-01' })).toMatch(/after/);
    expect(rangeProblem({ from: '', to: '2026-11-01' })).toMatch(/both/);
    expect(rangeProblem({ from: '2026-11-01', to: '2026-11-01' })).toBeNull();
  });

  it('titles a range with its year, and with both years when it crosses one', () => {
    expect(rangeTitle('2026-11-01', '2026-11-28')).toBe('Nov 1 – Nov 28, 2026');
    const crossing = rangeTitle('2026-12-15', '2027-01-14');
    expect(crossing).toContain('2026');
    expect(crossing).toContain('2027');
    expect(rangeTitle('', '2026-11-28')).toBe('');
  });

  it('builds trend windows ending with the current one, cut at today', () => {
    const months = trendWindows('6m', TODAY);
    expect(months).toHaveLength(6);
    expect(months[0]).toMatchObject({ from: '2026-06-01', to: '2026-06-30' });
    expect(months[5]).toMatchObject({ from: '2026-11-01', to: TODAY });
    const quarters = trendWindows('4q', TODAY);
    expect(quarters.map((q) => [q.from, q.to])).toEqual([
      ['2026-01-01', '2026-03-31'],
      ['2026-04-01', '2026-06-30'],
      ['2026-07-01', '2026-09-30'],
      ['2026-10-01', TODAY],
    ]);
    expect(quarters[3]?.label).toBe('Q4 ’26');
    expect(trendWindows('12m', TODAY)[0]?.from).toBe('2025-12-01');
  });

  it('labels month windows by month, with a two-digit year where the year starts or turns', () => {
    const labels = trendWindows('12m', TODAY).map((w) => w.label);
    expect(labels.slice(0, 3)).toEqual([
      monthLabel('2025-12', 'axisYear'),
      monthLabel('2026-01', 'axisYear'),
      monthLabel('2026-02', 'axis'),
    ]);
    expect(labels[0]).toMatch(/Dec.*25/);
    expect(labels[1]).toMatch(/Jan.*26/);
    expect(labels[2]).not.toMatch(/26/);
  });
});
