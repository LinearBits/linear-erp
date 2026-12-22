import { addDays } from '@erp/kit/days';
import { listEntities } from '@erp-platform/api/client';

/**
 * Expenses of a period: the server filters by `expense_date`, so a period's
 * figures do not depend on how many newer expenses there are.
 */

/**
 * The `expense_date` filter for the days `from` to `to`. An expense's day is
 * the UTC day of its timestamp, so the bounds are UTC midnights.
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
