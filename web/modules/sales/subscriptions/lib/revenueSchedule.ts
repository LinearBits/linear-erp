import { callErpFunction } from '@erp-platform/api/client';
import { isoDayOf } from '@erp/kit/days';

/** One month of a deferred invoice's revenue (finance `getRevenueSchedule`). */
export interface RevenueScheduleLine {
  readonly id: string;
  readonly invoice_id: string;
  readonly source_type: 'invoice' | 'credit_note';
  readonly period_start: string;
  readonly period_end: string;
  readonly recognition_date: string;
  /** Company currency; a credit note's share of a month is negative. */
  readonly amount: number;
  readonly status: 'pending' | 'recognized' | 'cancelled' | 'reversed';
}

/**
 * Revenue billed ahead of the service: `deferred` is still to be recognised,
 * `recognized` has moved into revenue, both in the company `currency`.
 */
export interface RevenueSchedule {
  readonly currency: string;
  readonly deferred: number;
  readonly recognized: number;
  readonly cancelled: number;
  readonly lines: readonly RevenueScheduleLine[];
}

/** The company's revenue schedule from last month on, or one subscription's. */
export function loadRevenueSchedule(
  signal: AbortSignal,
  scope: { readonly subscriptionId?: string } = {},
): Promise<RevenueSchedule> {
  return callErpFunction<RevenueSchedule>(
    'getRevenueSchedule',
    scope.subscriptionId ? { subscription_id: scope.subscriptionId } : {},
    signal,
  );
}

export interface RecognitionMonth {
  /** The month's recognition day (its last day), `YYYY-MM-DD`. */
  readonly day: string;
  readonly amount: number;
}

/**
 * What is still to be recognised, per recognition day, net of credit notes,
 * soonest first; at most `limit` days.
 */
export function upcomingRecognition(
  lines: readonly RevenueScheduleLine[],
  limit = 6,
  decimals = 2,
): RecognitionMonth[] {
  const scale = 10 ** decimals;
  const threshold = 0.5 / scale;
  const byDay = new Map<string, number>();
  for (const line of lines) {
    if (line.status !== 'pending') continue;
    const day = isoDayOf(line.recognition_date);
    if (!day) continue;
    byDay.set(day, (byDay.get(day) ?? 0) + (Number(line.amount) || 0));
  }
  return [...byDay]
    .filter(([, amount]) => Math.abs(amount) >= threshold)
    .sort(([a], [b]) => a.localeCompare(b))
    .slice(0, limit)
    .map(([day, amount]) => ({ day, amount: Math.round(amount * scale) / scale }));
}

/** Whether a read is a revenue schedule holding any spread revenue to show. */
export function hasDeferredRevenue(schedule: unknown): schedule is RevenueSchedule {
  if (!schedule || typeof schedule !== 'object') return false;
  const { deferred, recognized, lines } = schedule as Partial<RevenueSchedule>;
  if (typeof deferred !== 'number' || typeof recognized !== 'number' || !Array.isArray(lines)) {
    return false;
  }
  return deferred !== 0 || recognized !== 0 || lines.length > 0;
}
