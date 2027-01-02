import { countOf, formatCount, monthLabel } from '@erp/kit/format';
import { numberOf, textOf } from './fields';

/**
 * A budget as a grid: one row per account, one column per month of its
 * fiscal year. A cell is the budget line for exactly that account and month;
 * lines over any other span sit in "Other periods". Editing a cell creates or
 * changes its monthly line (only draft lines change). The forecast compares
 * the months against the posted ledger and projects the year from the recent
 * run rate.
 */

export interface BudgetLineRecord {
  readonly id: string;
  readonly name: string;
  readonly budget_id: string;
  readonly account_id: string;
  readonly amount: number;
  readonly period_start: string;
  readonly period_end: string;
  readonly status: string;
  readonly updated_at: string;
}

export function readBudgetLines(
  items: readonly Readonly<Record<string, unknown>>[] | undefined,
): BudgetLineRecord[] {
  return (items ?? [])
    .filter((r) => typeof r['id'] === 'string')
    .map((r) => ({
      id: String(r['id']),
      name: textOf(r['name']),
      budget_id: textOf(r['budget_id']),
      account_id: textOf(r['account_id']),
      amount: numberOf(r['amount']),
      period_start: textOf(r['period_start']).slice(0, 10),
      period_end: textOf(r['period_end']).slice(0, 10),
      status: textOf(r['status']).toLowerCase() || 'draft',
      updated_at: textOf(r['updated_at']),
    }));
}

export interface MonthColumn {
  /** `YYYY-MM`. */
  readonly key: string;
  readonly label: string;
  readonly start: string;
  readonly end: string;
}

export function yearMonths(year: number): MonthColumn[] {
  return Array.from({ length: 12 }, (_, i) => {
    const start = new Date(Date.UTC(year, i, 1)).toISOString().slice(0, 10);
    const end = new Date(Date.UTC(year, i + 1, 0)).toISOString().slice(0, 10);
    return { key: start.slice(0, 7), label: monthLabel(start, 'axis'), start, end };
  });
}

/** The fiscal year a budget names ("2026", "FY2026"), or null. */
export function budgetYear(fiscalYear: unknown): number | null {
  const match = /(\d{4})/.exec(textOf(fiscalYear));
  const year = match ? Number(match[1]) : NaN;
  return year >= 1000 && year <= 9999 ? year : null;
}

export interface GridCell {
  readonly amount: number;
  /** The one monthly line behind the cell, when there is exactly one. */
  readonly line?: BudgetLineRecord | undefined;
  /** More than one line covers this account and month: edit them on the lines screen. */
  readonly multiple: boolean;
}

export interface GridRow {
  readonly accountId: string;
  readonly cells: Readonly<Record<string, GridCell>>;
  /** Lines over spans other than one calendar month of the year. */
  readonly other: number;
  readonly otherLines: number;
  readonly total: number;
}

export interface BudgetGrid {
  readonly months: readonly MonthColumn[];
  readonly rows: readonly GridRow[];
  readonly monthTotals: Readonly<Record<string, number>>;
  readonly otherTotal: number;
  readonly total: number;
}

export function buildBudgetGrid(
  lines: readonly BudgetLineRecord[],
  budgetId: string,
  year: number,
  extraAccounts: readonly string[] = [],
): BudgetGrid {
  const months = yearMonths(year);
  const byStart = new Map(months.map((m) => [m.start, m]));
  const rows = new Map<
    string,
    { cells: Map<string, BudgetLineRecord[]>; other: number; otherLines: number }
  >();
  const rowFor = (accountId: string) => {
    let row = rows.get(accountId);
    if (!row) rows.set(accountId, (row = { cells: new Map(), other: 0, otherLines: 0 }));
    return row;
  };
  for (const line of lines) {
    if (line.budget_id !== budgetId || !line.account_id) continue;
    const row = rowFor(line.account_id);
    const month = byStart.get(line.period_start);
    if (month && month.end === line.period_end) {
      row.cells.set(month.key, [...(row.cells.get(month.key) ?? []), line]);
    } else {
      row.other += line.amount;
      row.otherLines += 1;
    }
  }
  for (const accountId of extraAccounts) if (accountId) rowFor(accountId);

  const monthTotals: Record<string, number> = Object.fromEntries(months.map((m) => [m.key, 0]));
  let otherTotal = 0;
  const out: GridRow[] = [...rows.entries()].map(([accountId, row]) => {
    const cells: Record<string, GridCell> = {};
    let total = row.other;
    for (const month of months) {
      const list = row.cells.get(month.key) ?? [];
      const amount = list.reduce((sum, l) => sum + l.amount, 0);
      cells[month.key] = {
        amount,
        line: list.length === 1 ? list[0] : undefined,
        multiple: list.length > 1,
      };
      monthTotals[month.key] = (monthTotals[month.key] ?? 0) + amount;
      total += amount;
    }
    otherTotal += row.other;
    return { accountId, cells, other: row.other, otherLines: row.otherLines, total };
  });
  return {
    months,
    rows: out,
    monthTotals,
    otherTotal,
    total: Object.values(monthTotals).reduce((s, v) => s + v, 0) + otherTotal,
  };
}

/**
 * Whether `lines` hold every line of `budgetId`. A partial read (`truncated`)
 * can leave some out, and a month whose line was left out would look empty and
 * take a second line. The budget's total is the sum of its lines, so the read
 * counts as complete when this budget's lines read add up to it.
 */
export function budgetLinesComplete(
  lines: readonly BudgetLineRecord[],
  budgetId: string,
  budgetTotal: unknown,
  truncated: boolean,
  decimals = 2,
): boolean {
  if (!truncated) return true;
  const total =
    typeof budgetTotal === 'number' || (typeof budgetTotal === 'string' && budgetTotal.trim())
      ? Number(budgetTotal)
      : Number.NaN;
  if (!Number.isFinite(total)) return false;
  const read = lines.reduce((s, l) => (l.budget_id === budgetId ? s + l.amount : s), 0);
  return Math.abs(read - total) < 0.5 / 10 ** decimals;
}

/** A cell takes a new amount: no line yet, or one draft line. */
export function isCellEditable(cell: GridCell | undefined): boolean {
  if (!cell || cell.multiple) return false;
  return !cell.line || cell.line.status === 'draft';
}

export type CellWrite =
  | { readonly kind: 'none' }
  | { readonly kind: 'create'; readonly payload: Readonly<Record<string, unknown>> }
  | {
      readonly kind: 'update';
      readonly id: string;
      readonly amount: number;
      readonly updatedAt: string;
    };

/** What saving `amount` into a cell writes. An empty cell left at zero writes nothing. */
export function cellWrite(
  cell: GridCell | undefined,
  amount: number,
  context: {
    readonly budgetId: string;
    readonly accountId: string;
    readonly accountLabel: string;
    readonly month: MonthColumn;
    readonly year: number;
  },
  decimals = 2,
): CellWrite {
  if (!isCellEditable(cell) || !(amount >= 0) || !Number.isFinite(amount)) return { kind: 'none' };
  const line = cell?.line;
  if (line) {
    return Math.abs(line.amount - amount) < 0.5 / 10 ** decimals
      ? { kind: 'none' }
      : { kind: 'update', id: line.id, amount, updatedAt: line.updated_at };
  }
  if (amount === 0) return { kind: 'none' };
  return {
    kind: 'create',
    payload: {
      name: `${context.accountLabel} · ${context.month.label} ${context.year}`,
      budget_id: context.budgetId,
      account_id: context.accountId,
      amount,
      period_start: context.month.start,
      period_end: context.month.end,
    },
  };
}

/**
 * The toast after several months were written: a success when every planned
 * write landed, else how many of them did (the error says why the rest did not).
 */
export function savedMonthsNotice(
  written: number,
  planned: number,
  failed: boolean,
): { readonly message: string; readonly tone: 'success' | 'warn' } {
  if (!failed || written >= planned) {
    return { message: `${countOf(written, 'month')} updated`, tone: 'success' };
  }
  return {
    message: `${formatCount(written)} of ${countOf(planned, 'month')} updated`,
    tone: 'warn',
  };
}

/** `amount` at `decimals`, half up: "1.005" at 2 decimals is 1.01, which `Math.round` misses. */
export function roundAmount(amount: number, decimals: number): number {
  const [mantissa, exp = '0'] = amount.toString().split('e');
  const shifted = Number(`${mantissa}e${Number(exp) + decimals}`);
  if (!Number.isFinite(shifted)) return amount;
  const [rm, re = '0'] = Math.round(shifted).toString().split('e');
  return Number(`${rm}e${Number(re) - decimals}`);
}

/** `total` split over `count` months to the minor unit; the remainder lands on the last months. */
export function spreadEvenly(total: number, count: number, decimals = 2): number[] {
  if (!(count > 0) || !Number.isFinite(total)) return [];
  const scale = 10 ** decimals;
  const minor = Math.round(total * scale);
  const base = Math.trunc(minor / count);
  const remainder = minor - base * count;
  return Array.from({ length: count }, (_, i) => (base + (i >= count - remainder ? 1 : 0)) / scale);
}

/** An amount typed into the grid: empty is zero; null when it is not a number of zero or more. */
export function parseCellAmount(raw: string): number | null {
  const cleaned = raw.replace(/[\s,]/g, '');
  if (cleaned === '') return 0;
  if (!/^\d*\.?\d*$/.test(cleaned) || cleaned === '.') return null;
  const n = Number(cleaned);
  return Number.isFinite(n) ? n : null;
}

/** Posted amounts: `YYYY-MM` → account id → amount. */
export type MonthlyActuals = Readonly<Record<string, Readonly<Record<string, number>>>>;

/** How many months of `year` have started by `currentMonth` (`YYYY-MM`). */
export function monthsReached(year: number, currentMonth: string): number {
  const currentYear = Number(currentMonth.slice(0, 4));
  if (year < currentYear) return 12;
  if (year > currentYear) return 0;
  return Number(currentMonth.slice(5, 7));
}

export interface PlanPoint {
  readonly key: string;
  readonly label: string;
  readonly budget: number;
  /** Posted; null for months not reached yet. */
  readonly actual: number | null;
  /** Projected for the current and later months. */
  readonly forecast: number | null;
}

export interface PlanSeries {
  readonly points: readonly PlanPoint[];
  readonly budget: number;
  readonly actualToDate: number;
  /** Actual for past months plus the forecast for the rest. */
  readonly projected: number;
  /** The monthly pace the forecast uses. */
  readonly runRate: number;
}

/**
 * Budget against actual per month, with a forecast: the average of the last
 * (up to) three complete months with postings, carried over the current and
 * later months. `actual` maps `YYYY-MM` to the posted amount of the rows'
 * accounts; `currentMonth` is today's `YYYY-MM`.
 */
export function planSeries(
  grid: BudgetGrid,
  accountIds: ReadonlySet<string>,
  actual: MonthlyActuals,
  currentMonth: string,
): PlanSeries {
  const rows = grid.rows.filter((r) => accountIds.has(r.accountId));
  const months = grid.months;
  const actualOf = (key: string) =>
    [...accountIds].reduce((sum, id) => sum + (actual[key]?.[id] ?? 0), 0);
  const complete = months.filter((m) => m.key < currentMonth);
  const recent = complete.slice(-3).map((m) => actualOf(m.key));
  const withData = recent.filter((v) => Math.abs(v) >= 0.005);
  const runRate = withData.length > 0 ? withData.reduce((s, v) => s + v, 0) / withData.length : 0;

  let budget = 0;
  let actualToDate = 0;
  let projected = 0;
  const points = months.map((m) => {
    const monthBudget = rows.reduce((sum, r) => sum + (r.cells[m.key]?.amount ?? 0), 0);
    budget += monthBudget;
    const past = m.key < currentMonth;
    const current = m.key === currentMonth;
    const posted = past || current ? actualOf(m.key) : null;
    if (posted !== null) actualToDate += posted;
    const forecast = past ? null : current ? Math.max(posted ?? 0, runRate) : runRate;
    projected += past ? (posted ?? 0) : (forecast ?? 0);
    return { key: m.key, label: m.label, budget: monthBudget, actual: posted, forecast };
  });
  const other = rows.reduce((sum, r) => sum + r.other, 0);
  return { points, budget: budget + other, actualToDate, projected, runRate };
}
