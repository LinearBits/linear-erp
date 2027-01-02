import { describe, expect, it } from 'vitest';
import { currencyMinorUnits } from '@erp/kit/format';
import {
  budgetLinesComplete,
  budgetYear,
  buildBudgetGrid,
  cellWrite,
  isCellEditable,
  monthsReached,
  parseCellAmount,
  planSeries,
  readBudgetLines,
  roundAmount,
  savedMonthsNotice,
  spreadEvenly,
  yearMonths,
} from './budgetGrid';

const LINES = readBudgetLines([
  {
    id: 'l1',
    budget_id: 'b',
    account_id: 'rent',
    amount: 1000,
    period_start: '2026-01-01',
    period_end: '2026-01-31',
    status: 'draft',
    updated_at: 't1',
  },
  {
    id: 'l2',
    budget_id: 'b',
    account_id: 'rent',
    amount: '1000',
    period_start: '2026-02-01T00:00:00Z',
    period_end: '2026-02-28',
    status: 'approved',
  },
  {
    id: 'l3',
    budget_id: 'b',
    account_id: 'ads',
    amount: 300,
    period_start: '2026-01-01',
    period_end: '2026-01-31',
    status: 'draft',
  },
  {
    id: 'l4',
    budget_id: 'b',
    account_id: 'ads',
    amount: 200,
    period_start: '2026-01-01',
    period_end: '2026-01-31',
    status: 'draft',
  },
  {
    id: 'l5',
    budget_id: 'b',
    account_id: 'ads',
    amount: 1200,
    period_start: '2026-01-01',
    period_end: '2026-12-31',
    status: 'approved',
  },
  {
    id: 'other-budget',
    budget_id: 'x',
    account_id: 'rent',
    amount: 9,
    period_start: '2026-03-01',
    period_end: '2026-03-31',
  },
]);

describe('budget grid', () => {
  it('lays out the twelve months of a fiscal year', () => {
    const months = yearMonths(2026);
    expect(months).toHaveLength(12);
    expect(months[1]).toMatchObject({ key: '2026-02', start: '2026-02-01', end: '2026-02-28' });
    expect(budgetYear('FY2027')).toBe(2027);
    expect(budgetYear('next year')).toBeNull();
  });

  it('puts monthly lines in their cell and other spans aside', () => {
    const grid = buildBudgetGrid(LINES, 'b', 2026, ['utilities']);
    expect(grid.rows.map((r) => r.accountId)).toEqual(['rent', 'ads', 'utilities']);
    const rent = grid.rows[0]!;
    expect(rent.cells['2026-01']).toMatchObject({ amount: 1000, multiple: false });
    expect(rent.cells['2026-01']?.line?.id).toBe('l1');
    expect(rent.total).toBe(2000);
    const ads = grid.rows[1]!;
    expect(ads.cells['2026-01']).toMatchObject({ amount: 500, multiple: true, line: undefined });
    expect(ads.other).toBe(1200);
    expect(ads.otherLines).toBe(1);
    expect(grid.monthTotals['2026-01']).toBe(1500);
    expect(grid.otherTotal).toBe(1200);
    expect(grid.total).toBe(3700);
  });

  it('edits only empty cells and single draft lines', () => {
    const grid = buildBudgetGrid(LINES, 'b', 2026);
    const rent = grid.rows[0]!;
    const ads = grid.rows[1]!;
    expect(isCellEditable(rent.cells['2026-01'])).toBe(true);
    expect(isCellEditable(rent.cells['2026-02'])).toBe(false);
    expect(isCellEditable(rent.cells['2026-03'])).toBe(true);
    expect(isCellEditable(ads.cells['2026-01'])).toBe(false);
  });

  it('turns a typed amount into the write it needs', () => {
    const grid = buildBudgetGrid(LINES, 'b', 2026);
    const rent = grid.rows[0]!;
    const months = grid.months;
    const ctx = (i: number) => ({
      budgetId: 'b',
      accountId: 'rent',
      accountLabel: '6100 Rent',
      month: months[i]!,
      year: 2026,
    });
    expect(cellWrite(rent.cells['2026-01'], 1200, ctx(0))).toEqual({
      kind: 'update',
      id: 'l1',
      amount: 1200,
      updatedAt: 't1',
    });
    expect(cellWrite(rent.cells['2026-01'], 1000, ctx(0))).toEqual({ kind: 'none' });
    expect(cellWrite(rent.cells['2026-01'], 1000.001, ctx(0), 3)).toMatchObject({
      kind: 'update',
      amount: 1000.001,
    });
    expect(cellWrite(rent.cells['2026-02'], 5, ctx(1))).toEqual({ kind: 'none' });
    expect(cellWrite(rent.cells['2026-03'], 0, ctx(2))).toEqual({ kind: 'none' });
    expect(cellWrite(rent.cells['2026-03'], 800, ctx(2))).toEqual({
      kind: 'create',
      payload: {
        name: `6100 Rent · ${months[2]!.label} 2026`,
        budget_id: 'b',
        account_id: 'rent',
        amount: 800,
        period_start: '2026-03-01',
        period_end: '2026-03-31',
      },
    });
  });

  it('spreads a yearly amount to the cent and reads typed amounts', () => {
    const parts = spreadEvenly(1000, 12);
    expect(parts.reduce((s, v) => s + v, 0)).toBeCloseTo(1000, 6);
    expect(parts[0]).toBe(83.33);
    expect(parts[11]).toBe(83.34);
    expect(spreadEvenly(12, 12)).toEqual(new Array(12).fill(1));
    expect(spreadEvenly(5, 0)).toEqual([]);
    expect(spreadEvenly(1000, 12, currencyMinorUnits('JPY'))[0]).toBe(83);
    expect(spreadEvenly(1, 3, currencyMinorUnits('KWD'))).toEqual([0.333, 0.333, 0.334]);
    expect(roundAmount(1.005, 2)).toBe(1.01);
    expect(roundAmount(250.999, 2)).toBe(251);
    expect(roundAmount(83.6, 0)).toBe(84);
    expect(roundAmount(1.2345, 3)).toBe(1.235);
    expect(roundAmount(1e-7, 2)).toBe(0);
    expect(roundAmount(1e-7, 7)).toBe(1e-7);
    expect(parseCellAmount('')).toBe(0);
    expect(parseCellAmount('1,250.5')).toBe(1250.5);
    expect(parseCellAmount('-4')).toBeNull();
  });

  it('projects the year from the recent run rate', () => {
    const grid = buildBudgetGrid(LINES, 'b', 2026);
    const actual = {
      '2026-01': { rent: 900, ads: 100 },
      '2026-02': { rent: 1100 },
      '2026-03': { rent: 1000 },
      '2026-04': { rent: 400 },
    };
    const series = planSeries(grid, new Set(['rent']), actual, '2026-04');
    expect(series.runRate).toBe(1000);
    expect(series.points[0]).toMatchObject({ budget: 1000, actual: 900, forecast: null });
    expect(series.points[3]).toMatchObject({ actual: 400, forecast: 1000 });
    expect(series.points[4]).toMatchObject({ actual: null, forecast: 1000 });
    expect(series.actualToDate).toBe(3400);
    expect(series.projected).toBe(900 + 1100 + 1000 + 9 * 1000);
    expect(series.budget).toBe(2000);
    const both = planSeries(grid, new Set(['rent', 'ads']), actual, '2026-04');
    expect(both.budget).toBe(2000 + 500 + 1200);
    expect(both.points[0]?.actual).toBe(1000);
  });

  it('counts the months of a year that have started', () => {
    expect(monthsReached(2026, '2026-12')).toBe(12);
    expect(monthsReached(2026, '2026-03')).toBe(3);
    expect(monthsReached(2025, '2026-03')).toBe(12);
    expect(monthsReached(2027, '2026-03')).toBe(0);
  });

  it('reports a partly saved spread as a warning with what landed', () => {
    expect(savedMonthsNotice(12, 12, false)).toEqual({
      message: '12 months updated',
      tone: 'success',
    });
    expect(savedMonthsNotice(1, 1, false)).toEqual({ message: '1 month updated', tone: 'success' });
    expect(savedMonthsNotice(5, 12, true)).toEqual({
      message: '5 of 12 months updated',
      tone: 'warn',
    });
    expect(savedMonthsNotice(3, 3, true).tone).toBe('success');
  });
});

describe('budgetLinesComplete', () => {
  // LINES read: budget b holds 1000 + 1000 + whatever l3 adds.
  const readTotal = LINES.filter((l) => l.budget_id === 'b').reduce((s, l) => s + l.amount, 0);

  it('trusts a full read', () => {
    expect(budgetLinesComplete(LINES, 'b', 0, false)).toBe(true);
  });

  it('takes a partial read as complete when the lines add up to the budget total', () => {
    expect(budgetLinesComplete(LINES, 'b', readTotal, true)).toBe(true);
    expect(budgetLinesComplete(LINES, 'b', String(readTotal.toFixed(2)), true)).toBe(true);
  });

  it('refuses a partial read that misses some of the budget lines', () => {
    expect(budgetLinesComplete(LINES, 'b', 0.001, true, 3)).toBe(false);
    expect(budgetLinesComplete(LINES, 'b', readTotal + 500, true)).toBe(false);
    expect(budgetLinesComplete([], 'old', 12000, true)).toBe(false);
  });

  it('refuses a partial read when the budget total is unknown', () => {
    expect(budgetLinesComplete(LINES, 'b', undefined, true)).toBe(false);
    expect(budgetLinesComplete(LINES, 'b', '', true)).toBe(false);
  });
});
