import { addDays } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';

/**
 * Expenses of a period, read whole: the server filters by `expense_date`, so
 * a period's figures do not depend on how many newer expenses there are.
 */

/**
 * The `expense_date` filter for the days `from` to `to`. An expense's day is
 * the UTC day of its timestamp (the ten characters `readExpenses` keeps), so
 * the bounds are UTC midnights.
 */
export function expenseDateFilter(from: string, to: string) {
  return { $gte: `${from}T00:00:00.000Z`, $lt: `${addDays(to, 1)}T00:00:00.000Z` };
}

/** How many expenses with `status` are dated from `from` to `to`. */
export async function countPeriodExpenses(
  status: string,
  from: string,
  to: string,
  signal?: AbortSignal,
): Promise<number> {
  const page = await listEntities('Expense', {
    filter: { status, expense_date: expenseDateFilter(from, to) },
    size: 1,
    fields: ['status'],
    signal,
  });
  return page.total;
}

const PAGE_SIZE = 500;
const MAX_PAGES = 40;

export interface PeriodExpenses {
  readonly items: readonly ErpRecord[];
  /** How many the period holds: more than `items` only past the 20,000 read at most. */
  readonly total: number;
}

/** Every expense with one of `statuses` dated from `from` to `to`, read page by page. */
export async function listPeriodExpenses(
  statuses: readonly string[],
  from: string,
  to: string,
  fields: readonly string[],
  signal?: AbortSignal,
): Promise<PeriodExpenses> {
  const items: ErpRecord[] = [];
  let total = 0;
  for (let page = 1; page <= MAX_PAGES; page += 1) {
    const res = await listEntities('Expense', {
      filter: { status: { $in: statuses }, expense_date: expenseDateFilter(from, to) },
      sort: '-expense_date',
      page,
      size: PAGE_SIZE,
      fields: [...fields],
      signal,
    });
    items.push(...res.items);
    total = Math.max(res.total, items.length);
    if (res.items.length === 0 || (!res.hasMore && items.length >= res.total)) break;
  }
  return { items, total };
}
