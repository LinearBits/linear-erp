import { describe, expect, it } from 'vitest';
import {
  budgetLines,
  budgetSummary,
  filterBudgetLines,
  parseYear,
  sortBudgetLines,
  yearOptions,
  type BudgetVsActualRow,
} from './budgetVsActual';

function row(partial: Partial<BudgetVsActualRow>): BudgetVsActualRow {
  return {
    line_id: 'l1',
    line_name: 'Marketing',
    line_status: 'approved',
    budget_id: 'b1',
    budget_name: 'FY 2026',
    budget_status: 'approved',
    account_id: 'a1',
    account_code: '6100',
    account_name: 'Marketing expense',
    period_start: '2026-01-01',
    period_end: '2026-12-31',
    budgeted: 1000,
    actual: 400,
    encumbered: 100,
    variance: 600,
    available: 500,
    ...partial,
  };
}

describe('budget against actual', () => {
  it('shows a thousandth of a dinar posted and over budget', () => {
    const lines = budgetLines(
      {
        rows: [row({ budgeted: 0, actual: 0.001, available: -0.001, encumbered: 0 })],
      },
      3,
    );
    expect(lines[0]?.health).toBe('over');
    expect(filterBudgetLines(lines, { health: 'all', query: '', unused: false }, 3)).toHaveLength(
      1,
    );
  });

  it('labels lines and measures what is used', () => {
    const [line] = budgetLines({ rows: [row({})] });
    expect(line).toMatchObject({
      label: 'FY 2026 · Marketing',
      account: '6100 Marketing expense',
      usedPct: 50,
      health: 'ok',
    });
    const [same] = budgetLines({ rows: [row({ line_name: 'FY 2026' })] });
    expect(same?.label).toBe('FY 2026');
  });

  it('flags lines over and near their limit', () => {
    const lines = budgetLines({
      rows: [
        row({ line_id: 'over', actual: 900, encumbered: 200, available: -100 }),
        row({ line_id: 'near', actual: 850, encumbered: 60, available: 90 }),
        row({ line_id: 'ok' }),
        row({ line_id: 'zero', budgeted: 0, actual: 0, encumbered: 0, available: 0 }),
      ],
    });
    expect(lines.map((l) => l.health)).toEqual(['over', 'near', 'ok', 'ok']);
    expect(lines[3]?.usedPct).toBe(0);
    const summary = budgetSummary(lines);
    expect(summary).toMatchObject({
      budgeted: 3000,
      actual: 2150,
      encumbered: 360,
      over: 1,
      near: 1,
    });
    expect(summary.available).toBe(490);
    expect(summary.usedPct).toBeCloseTo(83.67, 1);
    expect(budgetLines(null)).toEqual([]);
  });

  it('offers recent fiscal years', () => {
    expect(yearOptions(2026, 2026)).toEqual([2027, 2026, 2025, 2024, 2023, 2022]);
    expect(yearOptions(2026, 2019)).toContain(2019);
    expect(parseYear('2025', 2026)).toBe(2025);
    expect(parseYear('25', 2026)).toBe(2026);
    expect(parseYear(null, 2026)).toBe(2026);
  });

  it('sorts lines by a column either way and keeps the report order otherwise', () => {
    const lines = budgetLines({
      rows: [
        row({ line_id: 'a', line_name: 'Rent', actual: 900, encumbered: 0, available: 100 }),
        row({ line_id: 'b', line_name: 'Ads', actual: 100, encumbered: 0, available: 900 }),
        row({ line_id: 'c', line_name: 'Travel', actual: 500, encumbered: 0, available: 500 }),
      ],
    });
    const ids = (sorted: readonly { readonly line_id: string }[]) => sorted.map((l) => l.line_id);
    expect(ids(sortBudgetLines(lines, 'used'))).toEqual(['b', 'c', 'a']);
    expect(ids(sortBudgetLines(lines, '-used'))).toEqual(['a', 'c', 'b']);
    expect(ids(sortBudgetLines(lines, 'line'))).toEqual(['b', 'a', 'c']);
    expect(sortBudgetLines(lines, '')).toBe(lines);
    expect(sortBudgetLines(lines, '-nope')).toBe(lines);
    expect(ids(lines)).toEqual(['a', 'b', 'c']);
  });

  it('filters lines by health, search, and unused lines', () => {
    const lines = budgetLines({
      rows: [
        row({ line_id: 'over', line_name: 'Rent', actual: 900, encumbered: 200, available: -100 }),
        row({ line_id: 'idle', line_name: 'Travel', actual: 0, encumbered: 0, available: 1000 }),
        row({ line_id: 'ads', line_name: 'Ads', account_name: 'Advertising' }),
      ],
    });
    const ids = (filter: Parameters<typeof filterBudgetLines>[1]) =>
      filterBudgetLines(lines, filter).map((l) => l.line_id);
    expect(ids({ health: 'all', query: '', unused: true })).toEqual(['over', 'idle', 'ads']);
    expect(ids({ health: 'all', query: '', unused: false })).toEqual(['over', 'ads']);
    expect(ids({ health: 'over', query: '', unused: true })).toEqual(['over']);
    expect(ids({ health: 'all', query: 'advert', unused: true })).toEqual(['ads']);
    expect(ids({ health: 'all', query: ' TRAVEL ', unused: true })).toEqual(['idle']);
    expect(ids({ health: 'near', query: '', unused: true })).toEqual([]);
  });

  it('never calls a revenue line over budget and leaves it out of spending', () => {
    const lines = budgetLines({
      rows: [
        row({}),
        row({
          line_id: 'r1',
          account_type: 'Revenue',
          budgeted: 5000,
          actual: 9000,
          encumbered: 0,
          variance: -4000,
          available: -4000,
        }),
      ],
    });
    expect(lines[1]!.health).toBe('ok');
    expect(budgetSummary(lines)).toMatchObject({ budgeted: 1000, actual: 400, over: 0 });
  });
});
