import { useMemo } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { closedOnDay, dayQueryWindow, salesMix, summarizeDay } from './endOfDay';
import { loadPages } from './loadPages';

const PAGE_SIZE = 100;
const MAX_PAGES = 10;
/** Above this many closes in a day, the report reads the latest ones only. */
export const CLOSED_SESSIONS_CAP = PAGE_SIZE * MAX_PAGES;
/** The sales mix reads the sales of at most this many tills (one filter). */
const MAX_SALE_SESSIONS = 100;
const SALE_FIELDS = [
  'id',
  'status',
  'payment_method',
  'total',
  'discount',
  'tax',
  'items',
  'voided',
];
const FIELDS = [
  'id',
  'session_number',
  'register_id',
  'register_name',
  'cashier_name',
  'status',
  'closed_at',
  'total_sales',
  'total_refunds',
  'total_cash',
  'total_card',
  'total_mobile',
  'total_other',
  'total_transactions',
  'expected_balance',
  'closing_balance',
  'variance',
];

/** The day's closed sessions (closed and force closed), a page at a time up to the cap. */
async function loadClosedSessions(
  day: string,
  registerId: string,
  timeZone: string | undefined,
  signal: AbortSignal,
): Promise<{ readonly rows: readonly ErpRecord[]; readonly capped: boolean }> {
  const range = dayQueryWindow(day);
  const rows: ErpRecord[] = [];
  for (let page = 1; page <= MAX_PAGES; page += 1) {
    const batch = await listEntities('CashierSession', {
      filter: {
        status: { $in: ['closed', 'force_closed'] },
        closed_at: { $gte: range.from, $lte: range.to },
        ...(registerId ? { register_id: registerId } : {}),
      },
      fields: FIELDS,
      sort: '-closed_at',
      page,
      size: PAGE_SIZE,
      signal,
    });
    rows.push(...batch.items);
    if (batch.items.length < PAGE_SIZE || rows.length >= batch.total) {
      return { rows: rows.filter((s) => closedOnDay(s, day, timeZone)), capped: false };
    }
  }
  return { rows: rows.filter((s) => closedOnDay(s, day, timeZone)), capped: true };
}

/**
 * One company day at the tills: its closed sessions (for one register or
 * all), their totals, and the sales mix of those sessions' sales.
 */
export function useEndOfDay({
  day,
  registerId,
  zone,
  currency,
}: {
  readonly day: string;
  readonly registerId: string;
  readonly zone: string | undefined;
  readonly currency: string | undefined;
}) {
  const report = useErpResource(
    day ? `entity:CashierSession:pos-eod:${day}:${registerId}:${zone ?? ''}` : null,
    (signal) => loadClosedSessions(day, registerId, zone, signal),
  );
  const sessions = useMemo(() => report.data?.rows ?? [], [report.data]);
  const summary = useMemo(() => summarizeDay(sessions, currency), [sessions, currency]);
  const sessionIds = useMemo(
    () =>
      sessions
        .map((s) => s.id)
        .filter((id): id is string => typeof id === 'string')
        .slice(0, MAX_SALE_SESSIONS),
    [sessions],
  );
  const sales = useErpResource(
    sessionIds.length > 0 ? `entity:Sale:pos-eod-mix:${sessionIds.join(',')}` : null,
    (signal) =>
      loadPages(
        'Sale',
        {
          filter: { session_id: { $in: sessionIds } },
          sort: '-sale_date',
          fields: SALE_FIELDS,
        },
        signal,
      ),
  );
  const mix = useMemo(() => salesMix(sales.data?.rows ?? [], currency), [sales.data, currency]);
  /** The sales mix covers only part of the day: too many sessions or sales to read them all. */
  const mixCapped = sessions.length > MAX_SALE_SESSIONS || sales.data?.capped === true;
  return { report, sessions, summary, sales, mix, mixCapped };
}
