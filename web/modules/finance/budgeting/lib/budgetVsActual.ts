import { sortRowsBy } from '@erp/kit/sort';
import { matchesQuery, numberOf } from './fields';

/**
 * Budget against actual (`getBudgetVsActual`): one row per enforced budget
 * line (approved or locked lines of approved or closed budgets) with the
 * posted ledger on its account over its own period, and what approved
 * purchase orders have committed.
 */

export interface BudgetVsActualRow {
  readonly line_id: string;
  readonly line_name: string;
  readonly line_status: string;
  readonly budget_id: string;
  readonly budget_name: string;
  readonly budget_status: string;
  readonly account_id: string;
  readonly account_code: string;
  readonly account_name: string;
  /** The account's type; a revenue line is met, not overspent, by actuals above budget. */
  readonly account_type?: string | undefined;
  readonly period_start: string;
  readonly period_end: string;
  readonly budgeted: number;
  readonly actual: number;
  /** Approved purchase orders not yet received. */
  readonly encumbered: number;
  /** Budgeted less actual; negative is over budget. */
  readonly variance: number;
  /** Budgeted less actual less committed: what the budget check still allows. */
  readonly available: number;
}

export interface BudgetVsActualResponse {
  readonly fiscal_year?: number | undefined;
  readonly rows?: readonly BudgetVsActualRow[] | null | undefined;
  readonly total_budgeted?: number | undefined;
  readonly total_actual?: number | undefined;
  readonly total_encumbered?: number | undefined;
  readonly total_variance?: number | undefined;
}

export type LineHealth = 'over' | 'near' | 'ok';

export interface BudgetLineView extends BudgetVsActualRow {
  /** "Budget · line". */
  readonly label: string;
  /** "code name" of the line's account. */
  readonly account: string;
  /** Actual plus committed over budgeted, as a percent (what the check enforces). */
  readonly usedPct: number;
  readonly health: LineHealth;
}

/** At or above this share of the budget a line is close to its limit. */
const NEAR_LIMIT_PCT = 90;

/** Revenue lines are targets: they are never over budget and are not spending. */
export const isRevenueLine = (row: Pick<BudgetVsActualRow, 'account_type'>): boolean =>
  (row.account_type ?? '').toLowerCase() === 'revenue';

export function budgetLines(
  response: BudgetVsActualResponse | null | undefined,
  decimals = 2,
): BudgetLineView[] {
  const threshold = 0.5 / 10 ** decimals;
  return (response?.rows ?? []).map((row) => {
    const budgeted = numberOf(row.budgeted);
    const actual = numberOf(row.actual);
    const encumbered = numberOf(row.encumbered);
    const available = numberOf(row.available);
    const usedPct =
      budgeted > 0 ? ((actual + encumbered) / budgeted) * 100 : actual + encumbered > 0 ? 100 : 0;
    const health: LineHealth = isRevenueLine(row)
      ? 'ok'
      : available <= -threshold
        ? 'over'
        : usedPct >= NEAR_LIMIT_PCT
          ? 'near'
          : 'ok';
    return {
      ...row,
      budgeted,
      actual,
      encumbered,
      variance: numberOf(row.variance),
      available,
      label:
        row.line_name && row.line_name !== row.budget_name
          ? `${row.budget_name} · ${row.line_name}`
          : row.budget_name || row.line_name || 'Budget line',
      account: [row.account_code, row.account_name].filter(Boolean).join(' ') || row.account_id,
      usedPct,
      health,
    };
  });
}

export interface BudgetSummary {
  readonly budgeted: number;
  readonly actual: number;
  readonly encumbered: number;
  readonly available: number;
  readonly usedPct: number;
  readonly over: number;
  readonly near: number;
}

/** Spending totals: revenue lines are left out so income does not read as spend. */
export function budgetSummary(all: readonly BudgetLineView[]): BudgetSummary {
  const lines = all.filter((l) => !isRevenueLine(l));
  const budgeted = lines.reduce((sum, l) => sum + l.budgeted, 0);
  const actual = lines.reduce((sum, l) => sum + l.actual, 0);
  const encumbered = lines.reduce((sum, l) => sum + l.encumbered, 0);
  return {
    budgeted,
    actual,
    encumbered,
    available: budgeted - actual - encumbered,
    usedPct: budgeted > 0 ? ((actual + encumbered) / budgeted) * 100 : 0,
    over: lines.filter((l) => l.health === 'over').length,
    near: lines.filter((l) => l.health === 'near').length,
  };
}

/** The report's "Show lines" choices (`?show=`). */
export const LINE_SHOWS = ['all', 'over', 'near'] as const;
export type LineShow = (typeof LINE_SHOWS)[number];

interface LineFilter {
  /** Only lines of this health; `all` keeps every line. */
  readonly health: LineHealth | 'all';
  /** Text in the line's label or account. */
  readonly query: string;
  /** Keep lines with nothing posted and nothing on order. */
  readonly unused: boolean;
}

/** The lines a report shows for its health tab, search, and unused-lines choice. */
export function filterBudgetLines(
  lines: readonly BudgetLineView[],
  { health, query, unused }: LineFilter,
  decimals = 2,
): readonly BudgetLineView[] {
  const threshold = 0.5 / 10 ** decimals;
  return lines.filter(
    (line) =>
      (health === 'all' || line.health === health) &&
      (unused || Math.abs(line.actual) >= threshold || Math.abs(line.encumbered) >= threshold) &&
      matchesQuery(query, line.label, line.account),
  );
}

/** Next year back to four years ago, plus the chosen year, newest first. */
export function yearOptions(currentYear: number, selected: number): number[] {
  const years = new Set<number>([selected]);
  for (let y = currentYear + 1; y >= currentYear - 4; y -= 1) years.add(y);
  return [...years].sort((a, b) => b - a);
}

/** A four-digit year from the URL, else `fallback`. */
export function parseYear(value: string | null, fallback: number): number {
  return value && /^\d{4}$/.test(value) ? Number(value) : fallback;
}

const LINE_SORT_VALUE: Readonly<Record<string, (line: BudgetLineView) => string | number>> = {
  line: (l) => l.label,
  account: (l) => l.account,
  budgeted: (l) => l.budgeted,
  actual: (l) => l.actual,
  variance: (l) => l.variance,
  encumbered: (l) => l.encumbered,
  available: (l) => l.available,
  used: (l) => l.usedPct,
};

/** Every sort a report column offers: `key` ascending, `-key` descending, `''` as reported. */
export const LINE_SORTS: readonly string[] = [
  '',
  ...Object.keys(LINE_SORT_VALUE).flatMap((key) => [key, `-${key}`]),
];

/** `lines` in a column's order (`-key` descending); an unknown or empty sort keeps the order. */
export function sortBudgetLines(
  lines: readonly BudgetLineView[],
  sort: string | undefined,
): readonly BudgetLineView[] {
  return sortRowsBy(lines, sort || undefined, LINE_SORT_VALUE);
}
