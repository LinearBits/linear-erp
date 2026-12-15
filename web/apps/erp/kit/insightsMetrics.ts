import { num } from './salesAnalytics';

/**
 * `getFinanceMetrics` (finance module, `report:view`): what customers owe,
 * how much of it is overdue, and how much of what was billed is collected.
 * Shared by the dashboard widget and the reports overview.
 */

export interface RawFinanceMetrics {
  readonly totalInvoiced?: unknown;
  readonly invoicesCount?: unknown;
  readonly unpaidAmount?: unknown;
  readonly unpaidCount?: unknown;
  readonly overdueAmount?: unknown;
  readonly overdueCount?: unknown;
  readonly totalPayments?: unknown;
  readonly collectionRate?: unknown;
  readonly currency?: unknown;
}

export interface Receivables {
  readonly invoiced: number;
  readonly unpaid: number;
  readonly unpaidCount: number;
  readonly overdue: number;
  readonly overdueCount: number;
  readonly received: number;
  /** 0–100: the share of what was billed that is no longer owed. */
  readonly collectionRate: number;
  /** Overdue as a share of what is unpaid, 0–1. */
  readonly overdueShare: number;
  readonly currency: string | undefined;
}

export function shapeReceivables(raw: RawFinanceMetrics | null | undefined): Receivables {
  const unpaid = Math.max(0, num(raw?.unpaidAmount));
  const overdue = Math.max(0, num(raw?.overdueAmount));
  const currency = typeof raw?.currency === 'string' && raw.currency ? raw.currency : undefined;
  return {
    invoiced: num(raw?.totalInvoiced),
    unpaid,
    unpaidCount: num(raw?.unpaidCount),
    overdue,
    overdueCount: num(raw?.overdueCount),
    received: num(raw?.totalPayments),
    collectionRate: Math.min(100, Math.max(0, num(raw?.collectionRate))),
    overdueShare: unpaid > 0 ? Math.min(1, overdue / unpaid) : 0,
    currency,
  };
}
