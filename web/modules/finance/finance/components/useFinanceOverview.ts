import { useMemo } from 'react';
import { addDays } from '@erp/kit/days';
import { callErpFunction, listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import type { FinanceMetrics } from '../lib/advisors';
import { openItemsSummary, readOpenItems, type OpenItemsResponse } from '../lib/aging';
import {
  agingBuckets,
  daysPayablesOutstanding,
  daysSalesOutstanding,
  dueWithin,
  monthlyBurn,
  runwayMonths,
} from '../lib/kpis';
import { addMonths, companyDay, monthStart, trendWindows, type TrendSpan } from '../lib/periods';
import {
  num,
  revenueExpensePoint,
  type BalanceSheet,
  type CashFlow,
  type ProfitLoss,
  type RevenueExpensePoint,
} from '../lib/statements';
import type { InvoiceMetricsSnapshot } from './DashboardParts';
import { statementPayload, useStatement } from './useStatement';

const JOURNAL_FIELDS = [
  'journal_number',
  'journal_date',
  'journal_type',
  'description',
  'total_debit',
  'status',
];

/** DSO and DPO are measured over the last 90 days. */
export const KPI_DAYS = 90;
export const AGING_LIMITS = [30, 60, 90];

/**
 * Everything the finance overview reads, and the figures worked out from it:
 * headline metrics, the balance sheet today, both sides' open items and
 * aging, DSO/DPO, the cash burn and runway, the revenue trend, and the latest
 * postings. Each read is skipped without the permission it needs. `reload`
 * re-reads them all, and `readTimes` covers the same reads for "Updated".
 */
export function useFinanceOverview(span: TrendSpan) {
  const can = useErpCan();
  const today = companyDay(useErpCompany()?.timezone);
  const canInvoices = can('invoice:view');
  const canJournals = can('journalentry:view');
  const canReports = can('report:view');

  const metrics = useErpResource<FinanceMetrics>(
    canReports ? 'fn:getFinanceMetrics:' : null,
    (signal) => callErpFunction<FinanceMetrics>('getFinanceMetrics', {}, signal),
  );
  const salesInvoiceMetrics = useErpResource<InvoiceMetricsSnapshot>(
    canInvoices ? 'fn:getInvoiceMetrics:sales' : null,
    (signal) =>
      callErpFunction<InvoiceMetricsSnapshot>(
        'getInvoiceMetrics',
        { invoice_type: 'sales' },
        signal,
      ),
  );
  const purchaseInvoiceMetrics = useErpResource<InvoiceMetricsSnapshot>(
    canInvoices ? 'fn:getInvoiceMetrics:purchase' : null,
    (signal) =>
      callErpFunction<InvoiceMetricsSnapshot>(
        'getInvoiceMetrics',
        { invoice_type: 'purchase' },
        signal,
      ),
  );
  const sheet = useStatement<BalanceSheet>('getBalanceSheet', canJournals ? { to: today } : null);
  const payables = useErpResource<OpenItemsResponse>(
    canInvoices ? 'fn:getOpenItems:payable' : null,
    (signal) => callErpFunction<OpenItemsResponse>('getOpenItems', { side: 'payable' }, signal),
  );
  const receivables = useErpResource<OpenItemsResponse>(
    canInvoices ? 'fn:getOpenItems:receivable' : null,
    (signal) => callErpFunction<OpenItemsResponse>('getOpenItems', { side: 'receivable' }, signal),
  );
  const kpiWindow = useStatement<ProfitLoss>(
    'getProfitLoss',
    canJournals ? { from: addDays(today, -(KPI_DAYS - 1)), to: today } : null,
  );
  // The last three whole months, for the cash burn.
  const burnFrom = addMonths(monthStart(today), -3);
  const burnTo = addDays(monthStart(today), -1);
  const cashFlow = useStatement<CashFlow>(
    'getCashFlow',
    canJournals ? { from: burnFrom, to: burnTo } : null,
  );
  const windows = useMemo(() => trendWindows(span, today), [span, today]);
  const trend = useErpResource<RevenueExpensePoint[]>(
    canJournals ? `fn:getProfitLoss:trend:${span}:${today}` : null,
    async (signal) => {
      const statements = await Promise.all(
        windows.map((w) =>
          callErpFunction<ProfitLoss>('getProfitLoss', statementPayload(w.from, w.to), signal),
        ),
      );
      return windows.map((w, i) => revenueExpensePoint(w, statements[i]));
    },
  );
  const journals = useErpResource<EntityPage>(
    canJournals ? 'entity:JournalEntry:finance-recent' : null,
    (signal) =>
      listEntities('JournalEntry', {
        filter: { status: 'posted' },
        sort: '-journal_date',
        size: 6,
        fields: JOURNAL_FIELDS,
        signal,
      }),
  );

  const bs = sheet.data;
  const arItems = useMemo(() => readOpenItems(receivables.data), [receivables.data]);
  const apItems = useMemo(() => readOpenItems(payables.data), [payables.data]);
  const arAsOf = receivables.data?.as_of?.slice(0, 10) || today;
  const apAsOf = payables.data?.as_of?.slice(0, 10) || today;
  const ar = useMemo(() => openItemsSummary(arItems, arAsOf), [arItems, arAsOf]);
  const ap = useMemo(() => openItemsSummary(apItems, apAsOf), [apItems, apAsOf]);
  const arBuckets = useMemo(() => agingBuckets(arItems, arAsOf, AGING_LIMITS), [arItems, arAsOf]);
  const apBuckets = useMemo(() => agingBuckets(apItems, apAsOf, AGING_LIMITS), [apItems, apAsOf]);
  const billsDue = useMemo(() => dueWithin(apItems, apAsOf, 7), [apItems, apAsOf]);
  const kpi = kpiWindow.data;
  const dso =
    kpi && receivables.data
      ? daysSalesOutstanding(ar.outstanding, num(kpi.total_revenue), KPI_DAYS)
      : null;
  const dpo =
    kpi && payables.data
      ? daysPayablesOutstanding(
          ap.outstanding,
          num(kpi.total_cogs) + num(kpi.total_expenses),
          KPI_DAYS,
        )
      : null;
  const burn = cashFlow.data ? monthlyBurn(num(cashFlow.data.net_cash_change), 3) : null;
  const cash = bs ? num(bs.assets?.current?.cash) : null;
  const runway = burn !== null && cash !== null ? runwayMonths(cash, burn) : null;
  const points = useMemo(() => trend.data ?? [], [trend.data]);
  const trendTotals = useMemo(
    () =>
      points.reduce(
        (sum, p) => ({
          revenue: sum.revenue + p.revenue,
          costs: sum.costs + p.expenses,
          net: sum.net + p.net,
        }),
        { revenue: 0, costs: 0, net: 0 },
      ),
    [points],
  );

  const reads = [
    metrics,
    salesInvoiceMetrics,
    purchaseInvoiceMetrics,
    sheet,
    payables,
    receivables,
    kpiWindow,
    cashFlow,
    trend,
    journals,
  ];
  const reload = () => {
    for (const read of reads) read.reload();
  };

  return {
    today,
    canInvoices,
    canJournals,
    canReports,
    metrics,
    salesInvoiceMetrics,
    purchaseInvoiceMetrics,
    sheet,
    payables,
    receivables,
    kpiWindow,
    cashFlow,
    trend,
    journals,
    ap,
    ar,
    arBuckets,
    apBuckets,
    billsDue,
    billsDueTotal: billsDue.reduce((sum, b) => sum + b.amount, 0),
    dso,
    dpo,
    burn,
    burnFrom,
    burnTo,
    cash,
    runway,
    points,
    ...trendTotals,
    refreshing: reads.some((read) => read.loading),
    readTimes: reads.some((read) => read.error || read.lastError || read.loading)
      ? [null]
      : [
          ...(canReports ? [metrics.updatedAt] : []),
          ...(canInvoices
            ? [salesInvoiceMetrics, purchaseInvoiceMetrics, payables, receivables].map(
                (read) => read.updatedAt,
              )
            : []),
          ...(canJournals
            ? [sheet, kpiWindow, cashFlow, trend, journals].map((read) => read.updatedAt)
            : []),
        ],
    reload,
  };
}

export type FinanceOverview = ReturnType<typeof useFinanceOverview>;
