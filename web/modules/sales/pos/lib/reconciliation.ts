import type { ErpRecord } from '@erp/kit/entity';
import { isBalanced } from './endOfDay';

/**
 * Reconciliation history (linear-erp `ReconciliationViewer`): one row per
 * till close, from the end-of-day snapshot the close saved. Its raw payload
 * carries the drawer's expected cash, the count, and the difference; a drawer
 * closed without a count has neither, and is never read as a count of zero.
 */

type ReconStatus = 'matched' | 'variance' | 'uncounted';

export interface ReconRow {
  readonly id: string;
  readonly day: string;
  readonly sessionId: string;
  readonly sessionNumber: string;
  readonly registerId: string;
  readonly registerName: string;
  readonly cashierName: string;
  readonly closedAt: string;
  readonly sales: number;
  readonly refunds: number;
  readonly cash: number;
  readonly card: number;
  readonly expected: number | null;
  readonly counted: number | null;
  readonly variance: number | null;
  readonly status: ReconStatus;
}

function payloadOf(value: unknown): Record<string, unknown> {
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    return value as Record<string, unknown>;
  }
  if (typeof value === 'string' && value.trim()) {
    try {
      const parsed: unknown = JSON.parse(value);
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        return parsed as Record<string, unknown>;
      }
    } catch {
      return {};
    }
  }
  return {};
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

function amount(value: unknown): number | null {
  if (value === null || value === undefined || value === '') return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}

const money = (value: unknown) => amount(value) ?? 0;

export function reconRow(snapshot: ErpRecord, currency: string | undefined): ReconRow {
  const payload = payloadOf(snapshot['raw_payload']);
  const uncounted =
    payload['drawer_uncounted'] === true ||
    amount(payload['closing_balance']) === null ||
    amount(payload['variance']) === null;
  const variance = uncounted ? null : amount(payload['variance']);
  return {
    id: text(snapshot.id),
    day: text(snapshot['snapshot_date']).slice(0, 10) || text(payload['closed_at']).slice(0, 10),
    sessionId: text(snapshot['session_id']),
    sessionNumber: text(payload['session_number']),
    registerId: text(snapshot['register_id']),
    registerName: text(payload['register_name']),
    cashierName: text(payload['cashier_name']),
    closedAt: text(payload['closed_at']),
    sales: money(snapshot['total_sales']),
    refunds: money(snapshot['total_refunds']),
    cash: money(snapshot['total_cash']),
    card: money(snapshot['total_card']),
    expected: amount(payload['expected_balance']),
    counted: uncounted ? null : amount(payload['closing_balance']),
    variance,
    status: uncounted
      ? 'uncounted'
      : variance !== null && isBalanced(variance, currency)
        ? 'matched'
        : 'variance',
  };
}

export interface ReconSummary {
  readonly closes: number;
  readonly matched: number;
  readonly over: number;
  readonly short: number;
  readonly uncounted: number;
  /** Over counted drawers only. */
  readonly netVariance: number;
  readonly shortTotal: number;
  readonly overTotal: number;
  readonly sales: number;
}

export function summarizeRecon(rows: readonly ReconRow[]): ReconSummary {
  let matched = 0;
  let over = 0;
  let short = 0;
  let uncounted = 0;
  let netVariance = 0;
  let shortTotal = 0;
  let overTotal = 0;
  let sales = 0;
  for (const row of rows) {
    sales += row.sales;
    if (row.status === 'uncounted') {
      uncounted += 1;
      continue;
    }
    const variance = row.variance ?? 0;
    netVariance += variance;
    if (row.status === 'matched') matched += 1;
    else if (variance < 0) {
      short += 1;
      shortTotal += -variance;
    } else {
      over += 1;
      overTotal += variance;
    }
  }
  return {
    closes: rows.length,
    matched,
    over,
    short,
    uncounted,
    netVariance,
    shortTotal,
    overTotal,
    sales,
  };
}

/** Share of counted closes that balanced; null with none counted. */
export function matchRate(summary: ReconSummary): number | null {
  const counted = summary.closes - summary.uncounted;
  return counted > 0 ? summary.matched / counted : null;
}

export type ReconFilter = 'all' | 'matched' | 'short' | 'over' | 'uncounted';

export function matchesFilter(row: ReconRow, filter: ReconFilter): boolean {
  switch (filter) {
    case 'all':
      return true;
    case 'matched':
      return row.status === 'matched';
    case 'uncounted':
      return row.status === 'uncounted';
    case 'short':
      return row.status === 'variance' && (row.variance ?? 0) < 0;
    case 'over':
      return row.status === 'variance' && (row.variance ?? 0) > 0;
  }
}
