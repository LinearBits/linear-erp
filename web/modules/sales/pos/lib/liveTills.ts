import type { ErpRecord } from '@erp/kit/entity';
import { keptTotal } from './salesLedger';
import { currencyDecimals, roundMoney } from './checkout';

/**
 * The admin display (linear-erp `AdminDisplay`): every register with its open
 * shift, and the day's takings by hour and by cashier, refreshed on a timer.
 */

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

export interface TillCard {
  readonly registerId: string;
  readonly registerName: string;
  readonly location: string;
  /** Drawer cash as the register last recorded it. */
  readonly drawer: number | null;
  /** Undefined when the open-session read is incomplete, null when confirmed closed. */
  readonly session: ErpRecord | null | undefined;
}

/** Each active register with its open session; sessions on registers not listed still show. */
export function tillBoard(
  registers: readonly ErpRecord[],
  openSessions: readonly ErpRecord[],
  sessionsComplete = true,
): readonly TillCard[] {
  const byRegister = new Map<string, ErpRecord>();
  for (const session of openSessions) {
    const registerId = text(session['register_id']);
    if (!registerId) continue;
    const current = byRegister.get(registerId);
    const opened = Date.parse(text(session['opened_at']));
    const previous = Date.parse(text(current?.['opened_at']));
    if (!current || opened > previous || (Number.isFinite(opened) && !Number.isFinite(previous))) {
      byRegister.set(registerId, session);
    }
  }
  const cards: TillCard[] = registers.map((register) => {
    const id = text(register.id);
    const drawer = Number(register['current_balance']);
    return {
      registerId: id,
      registerName: text(register['name']) || text(register['register_number']) || 'Register',
      location: text(register['location']),
      drawer:
        register['current_balance'] == null ||
        register['current_balance'] === '' ||
        !Number.isFinite(drawer)
          ? null
          : drawer,
      session: byRegister.get(id) ?? (sessionsComplete ? null : undefined),
    };
  });
  const listed = new Set(cards.map((c) => c.registerId));
  for (const [registerId, session] of byRegister) {
    if (listed.has(registerId)) continue;
    cards.push({
      registerId,
      registerName: text(session['register_name']) || 'Register',
      location: '',
      drawer: null,
      session,
    });
  }
  // Open tills first, then by name.
  return cards.sort(
    (a, b) =>
      Number(Boolean(b.session)) - Number(Boolean(a.session)) ||
      a.registerName.localeCompare(b.registerName),
  );
}

/** "3h 12m", "45m", "<1m" since `openedAt`. */
export function shiftLength(openedAt: unknown, now: number): string {
  const start = Date.parse(text(openedAt));
  if (Number.isNaN(start)) return '—';
  const minutes = Math.max(0, Math.floor((now - start) / 60_000));
  if (minutes < 1) return '<1m';
  const hours = Math.floor(minutes / 60);
  return hours > 0 ? `${hours}h ${minutes % 60}m` : `${minutes}m`;
}

export type Heartbeat = 'live' | 'quiet' | 'silent' | 'none';

/** A paired terminal pings while it runs; a browser till sends none. */
export function heartbeat(lastHeartbeat: unknown, now: number): Heartbeat {
  const at = Date.parse(text(lastHeartbeat));
  if (Number.isNaN(at)) return 'none';
  const age = now - at;
  if (age < 2 * 60_000) return 'live';
  if (age < 15 * 60_000) return 'quiet';
  return 'silent';
}

const STANDING = new Set(['completed', 'partially_refunded']);

/** The hour (0–23) `instant` falls in, in `timeZone`. */
export function hourIn(instant: string, timeZone: string | undefined): number | null {
  const date = new Date(instant);
  if (Number.isNaN(date.getTime())) return null;
  try {
    const hour = Number(
      new Intl.DateTimeFormat('en-US', {
        hour: 'numeric',
        hourCycle: 'h23',
        timeZone: timeZone || 'UTC',
      })
        .formatToParts(date)
        .find((p) => p.type === 'hour')?.value,
    );
    return Number.isFinite(hour) ? hour % 24 : null;
  } catch {
    return date.getUTCHours();
  }
}

/** Takings per hour of the company day. */
export function takingsByHour(
  sales: readonly ErpRecord[],
  timeZone: string | undefined,
  currency?: string,
): readonly { readonly hour: number; readonly amount: number; readonly count: number }[] {
  const buckets = Array.from({ length: 24 }, (_, hour) => ({ hour, amount: 0, count: 0 }));
  for (const sale of sales) {
    if (!STANDING.has(String(sale['status'] ?? '').toLowerCase())) continue;
    const hour = hourIn(text(sale['sale_date']), timeZone);
    const bucket = hour === null ? undefined : buckets[hour];
    if (!bucket) continue;
    bucket.amount = roundMoney(bucket.amount + keptTotal(sale), currencyDecimals(currency));
    bucket.count += 1;
  }
  return buckets;
}

/** Hours from the first to the last with a sale (the whole day when none). */
export function tradingHours<T extends { readonly hour: number; readonly count: number }>(
  buckets: readonly T[],
): readonly T[] {
  const busy = buckets.filter((b) => b.count > 0).map((b) => b.hour);
  if (busy.length === 0) return buckets.filter((b) => b.hour >= 8 && b.hour <= 20);
  const first = Math.min(...busy);
  const last = Math.max(...busy);
  return buckets.filter((b) => b.hour >= first && b.hour <= last);
}

export interface CashierTakings {
  readonly key: string;
  readonly name: string;
  readonly amount: number;
  readonly count: number;
}

export function takingsByCashier(
  sales: readonly ErpRecord[],
  currency?: string,
): readonly CashierTakings[] {
  const rows = new Map<string, { name: string; amount: number; count: number }>();
  for (const sale of sales) {
    if (!STANDING.has(String(sale['status'] ?? '').toLowerCase())) continue;
    const name = text(sale['cashier_name']) || 'Unknown cashier';
    const key = text(sale['cashier_id']) || name;
    const row = rows.get(key) ?? { name, amount: 0, count: 0 };
    row.amount = roundMoney(row.amount + keptTotal(sale), currencyDecimals(currency));
    row.count += 1;
    rows.set(key, row);
  }
  return [...rows.entries()]
    .map(([key, row]) => ({ key, ...row }))
    .sort((a, b) => b.amount - a.amount);
}
