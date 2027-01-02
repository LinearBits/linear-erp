import { erpModulePath } from '@erp/erpPaths';
import { dayRangeLabel, isoDayOf } from '@erp/kit/days';
import { countOf, formatCount, formatList, formatPercent, showingOf } from '@erp/kit/format';
import {
  isRevenueLine,
  type BudgetLineView,
  type LineHealth,
  type LineShow,
} from './budgetVsActual';
import { textOf } from './fields';

/** A screen of this module, with an optional query string. */
export function budgetingPath(sub: string, query = ''): string {
  return `${erpModulePath('budgeting', sub)}${query ? `?${query}` : ''}`;
}

/** The finance ledger of one account between two `YYYY-MM-DD` days. */
export function accountLedgerPath(accountId: string, from: string, to: string): string {
  const params = new URLSearchParams({ account: accountId, from, to });
  return `${erpModulePath('finance', 'account-ledger')}?${params.toString()}`;
}

export interface BudgetStatus {
  readonly label: string;
  readonly tone: 'default' | 'warn' | 'good' | 'muted';
}

const BUDGET_STATUS: Readonly<Record<string, BudgetStatus>> = {
  draft: { label: 'Draft', tone: 'default' },
  pending: { label: 'Waiting for approval', tone: 'warn' },
  approved: { label: 'Approved', tone: 'good' },
  closed: { label: 'Closed', tone: 'muted' },
};

const DRAFT: BudgetStatus = { label: 'Draft', tone: 'default' };

/** A budget's status as a lower-case key (`'Closed'` → `'closed'`); '' when missing. */
export function budgetStatusKey(status: unknown): string {
  return textOf(status).toLowerCase();
}

/** A budget's status chip; anything unknown reads as a draft. */
export function budgetStatus(status: unknown): BudgetStatus {
  return BUDGET_STATUS[budgetStatusKey(status)] ?? DRAFT;
}

export const LINE_HEALTH: Readonly<
  Record<LineHealth, { readonly label: string; readonly tone: 'bad' | 'warn' | 'good' }>
> = {
  over: { label: 'Over budget', tone: 'bad' },
  near: { label: 'Near the limit', tone: 'warn' },
  ok: { label: 'Within budget', tone: 'good' },
};

/** A line's status in words: a revenue line is a target, never "within budget". */
export function lineHealthLabel(line: Pick<BudgetLineView, 'account_type' | 'health'>): string {
  return isRevenueLine(line) ? 'Revenue target' : LINE_HEALTH[line.health].label;
}

/** A whole percentage in the viewer's locale (`89.6` → "90%"). */
export const percent = (value: number): string => formatPercent(value, 0);

/**
 * A line's period in the viewer's locale ("Jan 1 – 31, 2026"); the raw
 * values when either end is not a calendar day.
 */
export function periodLabel(from: string, to: string): string {
  const start = isoDayOf(from);
  const end = isoDayOf(to);
  if (!start || !end) return [from, to].filter(Boolean).join(' – ');
  return dayRangeLabel(start, end, { year: true });
}

/**
 * What the hub's budget list leaves out: the latest `fetched` of `total`
 * budgets, and whether closed ones are hidden from those.
 */
export function latestBudgetsNote(
  fetched: number,
  total: number,
  showClosed: boolean,
): string | undefined {
  if (total <= fetched) return undefined;
  const latest = `The latest ${formatCount(fetched)} of ${countOf(total, 'budget')}`;
  return showClosed ? `${latest}.` : `${latest}, closed ones hidden.`;
}

const SHOWN_HEALTH: Readonly<Record<Exclude<LineShow, 'all'>, string>> = {
  over: 'over budget',
  near: 'near the limit',
};

/**
 * What the report's filters leave, with the filters in words so a printout
 * keeps them: "Showing 3 of 40 lines: over budget and matching “rent”."
 * Undefined while every line shows.
 */
export function shownLinesNote(
  shown: number,
  total: number,
  filters: {
    readonly show: LineShow;
    readonly query: string;
    readonly unusedHidden: boolean;
    readonly budgetName?: string | undefined;
    readonly ordersOnly?: boolean | undefined;
  },
): string | undefined {
  if (shown >= total) return undefined;
  const query = filters.query.trim();
  const budgetName = filters.budgetName?.trim();
  const parts = [
    filters.show === 'all' ? '' : SHOWN_HEALTH[filters.show],
    budgetName ? `in ${budgetName}` : '',
    query ? `matching “${query}”` : '',
    filters.unusedHidden ? 'used lines only' : '',
    filters.ordersOnly ? 'on order only' : '',
  ].filter(Boolean);
  const note = showingOf(shown, total, 'line');
  return parts.length > 0 ? `${note}: ${formatList(parts)}.` : `${note}.`;
}
