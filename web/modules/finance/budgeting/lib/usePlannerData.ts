import { useCallback, useMemo } from 'react';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import {
  budgetLinesComplete,
  budgetYear,
  buildBudgetGrid,
  monthsReached,
  planSeries,
  readBudgetLines,
  type MonthlyActuals,
} from './budgetGrid';
import { fetchMonthlyActuals, listAll, type Listed } from './budgetingApi';
import {
  accountLabelOf,
  addableAccounts,
  planRows,
  readAccounts,
  type PlanKind,
} from './planAccounts';
import { budgetStatusKey } from './presentation';

const LINE_FIELDS = [
  'name',
  'budget_id',
  'account_id',
  'amount',
  'period_start',
  'period_end',
  'status',
  'updated_at',
];

const ACCOUNT_FIELDS = ['account_code', 'account_name', 'account_type', 'is_active'];

/**
 * Everything the planner reads and derives: the budgets (the picked one, else
 * the first draft, else the newest), every budget line and account, the
 * months posted so far, and the grid, rows, and forecast for the shown
 * accounts of `kind` matching `query`.
 */
export function usePlannerData({
  picked,
  kind,
  query,
  extra,
  today,
  canSeeActuals,
  decimals,
}: {
  /** The budget id from the URL; '' picks one. */
  readonly picked: string;
  readonly kind: PlanKind;
  readonly query: string;
  /** Accounts added to the grid before they have a line. */
  readonly extra: readonly string[];
  /** Today as `YYYY-MM-DD`. */
  readonly today: string;
  readonly canSeeActuals: boolean;
  readonly decimals: number;
}) {
  const currentMonth = today.slice(0, 7);
  const budgets = useErpResource<EntityPage>('entity:Budget:budgeting-planner', (signal) =>
    listEntities('Budget', {
      sort: '-fiscal_year',
      size: 100,
      fields: ['name', 'fiscal_year', 'status', 'total_amount'],
      signal,
    }),
  );
  const budgetList = budgets.data?.items ?? [];
  const budget =
    budgetList.find((b) => b.id === picked) ??
    budgetList.find((b) => budgetStatusKey(b['status']) === 'draft') ??
    budgetList[0];
  const budgetId = typeof budget?.id === 'string' ? budget.id : '';
  const year = budgetYear(budget?.['fiscal_year']) ?? Number(today.slice(0, 4));

  const lines = useErpResource<Listed>('entity:BudgetLine:budgeting-all', (signal) =>
    listAll('BudgetLine', '-created_at', LINE_FIELDS, signal),
  );
  const accounts = useErpResource<Listed>('entity:Account:budgeting-all', (signal) =>
    listAll('Account', 'account_code', ACCOUNT_FIELDS, signal),
  );
  const reached = monthsReached(year, currentMonth);
  const actual = useErpResource<MonthlyActuals>(
    budgetId && reached > 0 && canSeeActuals
      ? `fn:getTrialBalance:budgeting:${year}:${reached}`
      : null,
    (signal) => fetchMonthlyActuals(year, reached, today, signal),
  );

  const accountInfo = useMemo(() => readAccounts(accounts.data?.items), [accounts.data]);
  const accountLabel = useCallback((id: string) => accountLabelOf(accountInfo, id), [accountInfo]);
  const records = useMemo(() => readBudgetLines(lines.data?.items), [lines.data]);
  const grid = useMemo(
    () => buildBudgetGrid(records, budgetId, year, extra),
    [records, budgetId, year, extra],
  );
  const rows = useMemo(
    () => planRows(grid.rows, accountInfo, kind, query),
    [grid, accountInfo, kind, query],
  );
  const series = useMemo(
    () => planSeries(grid, new Set(rows.map((r) => r.accountId)), actual.data ?? {}, currentMonth),
    [grid, rows, actual.data, currentMonth],
  );
  const addable = useMemo(
    () => addableAccounts(accountInfo, grid.rows, kind),
    [accountInfo, grid, kind],
  );
  const lineCount = useMemo(
    () => records.filter((l) => l.budget_id === budgetId).length,
    [records, budgetId],
  );
  const budgetTotal = budget?.['total_amount'];
  const truncated = lines.data?.truncated ?? false;
  const complete = useMemo(
    () => budgetLinesComplete(records, budgetId, budgetTotal, truncated, decimals),
    [records, budgetId, budgetTotal, truncated, decimals],
  );

  const reload = () => {
    budgets.reload();
    lines.reload();
    accounts.reload();
    actual.reload();
  };
  const statusKey = budgetStatusKey(budget?.['status']);

  return {
    budgets,
    lines,
    accounts,
    actual,
    budgetList,
    budget,
    budgetId,
    year,
    closed: statusKey === 'closed',
    /** Waiting for its approval chain: the server refuses any change to its lines. */
    pending: statusKey === 'pending',
    currentMonth,
    reached,
    accountInfo,
    accountLabel,
    grid,
    rows,
    series,
    addable,
    lineCount,
    /** Every line of the picked budget was read: an empty month has no line. */
    complete,
    loading:
      (lines.loading && !lines.data) ||
      (budgets.loading && !budgets.data) ||
      (accounts.loading && !accounts.data),
    reload,
  } as const;
}
