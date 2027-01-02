import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { currentSelection } from '@erp-platform/api/session';
import type { BudgetVsActualResponse } from './budgetVsActual';
import type { MonthlyActuals } from './budgetGrid';
import { numberOf } from './fields';

const PAGE_SIZE = 200;
const MAX_PAGES = 5;

export interface Listed {
  readonly items: readonly ErpRecord[];
  /** More records exist than the pages read. */
  readonly truncated: boolean;
}

/** Up to `MAX_PAGES` pages of an entity, in `sort` order. */
export async function listAll(
  entity: string,
  sort: string,
  fields: readonly string[],
  signal: AbortSignal,
): Promise<Listed> {
  const items: ErpRecord[] = [];
  let total = 0;
  let more = true;
  for (let page = 1; page <= MAX_PAGES && more; page += 1) {
    const result = await listEntities(entity, { sort, page, size: PAGE_SIZE, fields, signal });
    total = result.total;
    items.push(...result.items);
    more = result.items.length > 0 && (result.hasMore || items.length < result.total);
  }
  return { items, truncated: items.length < total };
}

const companyScope = (): { readonly company_id?: string } => {
  const companyId = currentSelection()?.companyId;
  return companyId ? { company_id: companyId } : {};
};

/** Every enforced budget line of `year` against the ledger (`getBudgetVsActual`). */
export function fetchBudgetVsActual(
  year: number,
  signal: AbortSignal,
): Promise<BudgetVsActualResponse> {
  return callErpFunction<BudgetVsActualResponse>(
    'getBudgetVsActual',
    { fiscal_year: year, ...companyScope() },
    signal,
  );
}

interface TrialBalanceRows {
  readonly rows?: readonly { readonly account_id: string; readonly balance: number }[] | null;
}

/**
 * The posted amount per account for each of the first `months` months of
 * `year` (one `getTrialBalance` per month so asset/inventory accounts are
 * included alongside P&L, the current month up to `today`).
 */
export async function fetchMonthlyActuals(
  year: number,
  months: number,
  today: string,
  signal: AbortSignal,
): Promise<MonthlyActuals> {
  const scope = companyScope();
  const spans = Array.from({ length: months }, (_, i) => {
    const start = new Date(Date.UTC(year, i, 1)).toISOString().slice(0, 10);
    const end = new Date(Date.UTC(year, i + 1, 0)).toISOString().slice(0, 10);
    return { key: start.slice(0, 7), start, end: end > today ? today : end };
  });
  const statements = await Promise.all(
    spans.map((m) =>
      callErpFunction<TrialBalanceRows>(
        'getTrialBalance',
        { ...scope, date_from: m.start, date_to: m.end },
        signal,
      ),
    ),
  );
  const out: Record<string, Record<string, number>> = {};
  spans.forEach((m, i) => {
    const byAccount: Record<string, number> = {};
    for (const a of statements[i]?.rows ?? []) {
      byAccount[a.account_id] = (byAccount[a.account_id] ?? 0) + numberOf(a.balance);
    }
    out[m.key] = byAccount;
  });
  return out;
}
