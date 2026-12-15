import { countOf } from '@erp/kit/format';
import type { OpenItemsSummary } from './aging';
import { financePath } from './links';
import { num } from './statements';

/** `getFinanceMetrics`: receivables and payments headline figures. */
export interface FinanceMetrics {
  readonly totalInvoiced?: number;
  readonly invoicesCount?: number;
  readonly unpaidAmount?: number;
  readonly unpaidCount?: number;
  readonly overdueAmount?: number;
  readonly overdueCount?: number;
  readonly totalPayments?: number;
  readonly pendingPaymentsAmount?: number;
  readonly pendingPaymentsCount?: number;
  readonly collectionRate?: number;
}

/** One thing on the finance overview that needs someone's attention. */
export interface Advisor {
  readonly key: string;
  readonly tone: 'bad' | 'warn';
  readonly title: string;
  readonly detail: string;
  readonly to: string;
}

/**
 * What needs attention in the books, most urgent kinds first: overdue
 * invoices and bills, bills due this week, payments not yet posted, and a
 * balance sheet that does not balance. A source that has not loaded adds
 * nothing.
 */
export function financeAdvisors({
  metrics,
  receivables,
  payables,
  balanceSheet,
  money,
}: {
  readonly metrics: FinanceMetrics | undefined;
  readonly receivables?: Pick<OpenItemsSummary, 'overdueCount' | 'overdueAmount'> | null;
  /** The payables summary, once the open bills are known. */
  readonly payables: Pick<
    OpenItemsSummary,
    'overdueCount' | 'overdueAmount' | 'dueSoonAmount'
  > | null;
  readonly balanceSheet: { readonly is_balanced: boolean; readonly difference: number } | undefined;
  readonly money: (value: number) => string;
}): Advisor[] {
  const out: Advisor[] = [];
  const receivableAlerts = receivables === undefined ? metrics : receivables;
  const overdue = num(receivableAlerts?.overdueCount);
  if (overdue > 0) {
    out.push({
      key: 'ar-overdue',
      tone: 'bad',
      title: countOf(overdue, 'overdue invoice'),
      detail: `${money(num(receivableAlerts?.overdueAmount))} past its due date`,
      to: financePath('receivables', { due: 'overdue', view: 'items', sort: 'due' }),
    });
  }
  if (payables && payables.overdueCount > 0) {
    out.push({
      key: 'ap-overdue',
      tone: 'bad',
      title: countOf(payables.overdueCount, 'overdue bill'),
      detail: `${money(payables.overdueAmount)} owed to suppliers past due`,
      to: financePath('payables', { due: 'overdue', view: 'items', sort: 'due' }),
    });
  }
  if (payables && payables.dueSoonAmount > 0) {
    out.push({
      key: 'ap-soon',
      tone: 'warn',
      title: 'Bills due this week',
      detail: `${money(payables.dueSoonAmount)} falls due in the next 7 days`,
      to: financePath('payables', { due: 'soon', view: 'items', sort: 'due' }),
    });
  }
  const pending = num(metrics?.pendingPaymentsCount);
  if (metrics && pending > 0) {
    out.push({
      key: 'pending',
      tone: 'warn',
      title: countOf(pending, 'pending payment'),
      detail: `${money(num(metrics.pendingPaymentsAmount))} not yet posted`,
      to: financePath('payments', { status: 'pending' }),
    });
  }
  if (balanceSheet && !balanceSheet.is_balanced) {
    out.push({
      key: 'unbalanced',
      tone: 'bad',
      title: 'The balance sheet does not balance',
      detail: `Out by ${money(Math.abs(num(balanceSheet.difference)))}`,
      to: financePath('balance-sheet'),
    });
  }
  return out;
}
