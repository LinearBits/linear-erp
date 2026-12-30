import type { ErpRecord, ErpTone } from '@erp/kit/entity';
import { addDays, localDayStart, localIsoDay } from '@erp/kit/days';
import { movementDay, num, str } from '@erp/kit/supplyStock';

/**
 * Pure maths behind the expiry, serial trace, warehouse and flow screens:
 * batch expiry windows and weekly timeline, a serial's history, stock per
 * warehouse, and movement quantities per day by type.
 */

const DAY_MS = 86_400_000;

/** The last `range` company calendar days, today included. */
export function movementWindow(range: string) {
  const today = localIsoDay();
  const from = addDays(today, 1 - Number(range));
  return { from, today };
}

/** Timestamps on the company calendar days `from` to `to`, both included. */
export function movementDateFilter(from: string, to: string) {
  return { $gte: localDayStart(from), $lt: localDayStart(addDays(to, 1)) };
}

/** Whole days from `today` to `day` (negative when past); null without a day. */
export function daysUntil(day: unknown, today: string): number | null {
  const d = str(day).slice(0, 10);
  const t = Date.parse(`${d}T00:00:00Z`);
  const now = Date.parse(`${today}T00:00:00Z`);
  if (!d || Number.isNaN(t) || Number.isNaN(now)) return null;
  return Math.round((t - now) / DAY_MS);
}

/* ── Batch expiry ─────────────────────────────────────────────────────── */

export type ExpiryWindow = 'expired' | 'week' | 'month' | 'quarter' | 'later' | 'none';

export const EXPIRY_WINDOWS: readonly { value: ExpiryWindow; label: string; tone: ErpTone }[] = [
  { value: 'expired', label: 'Expired', tone: 'bad' },
  { value: 'week', label: 'Within 7 days', tone: 'bad' },
  { value: 'month', label: 'Days 8–30', tone: 'warn' },
  { value: 'quarter', label: 'Days 31–90', tone: 'accent' },
  { value: 'later', label: 'Later', tone: 'good' },
  { value: 'none', label: 'No expiry date', tone: 'neutral' },
];

export function expiryWindow(expiry: unknown, today: string): ExpiryWindow {
  const days = daysUntil(expiry, today);
  if (days === null) return 'none';
  if (days < 0) return 'expired';
  if (days <= 7) return 'week';
  if (days <= 30) return 'month';
  if (days <= 90) return 'quarter';
  return 'later';
}

export interface WindowTotals {
  readonly batches: number;
  readonly quantity: number;
}

/** Batches holding stock, counted and summed per expiry window. */
export function expiryTotals(
  batches: readonly ErpRecord[],
  today: string,
): Record<ExpiryWindow, WindowTotals> {
  const out = Object.fromEntries(
    EXPIRY_WINDOWS.map((w) => [w.value, { batches: 0, quantity: 0 }]),
  ) as Record<ExpiryWindow, { batches: number; quantity: number }>;
  for (const batch of batches) {
    const quantity = num(batch['quantity']);
    if (quantity <= 0) continue;
    const w = out[expiryWindow(batch['expiry_date'], today)];
    w.batches += 1;
    w.quantity += quantity;
  }
  return out;
}

/** Whether a batch is in the window a filter names (`soon` = expired or within 30 days). */
export function inWindow(window: ExpiryWindow, filter: string): boolean {
  if (!filter) return true;
  if (filter === 'soon') return window === 'expired' || window === 'week' || window === 'month';
  return window === filter;
}

export interface ExpiryWeek {
  /** Monday-free: the week starts `today + 7·i`. */
  readonly start: string;
  readonly quantity: number;
  readonly batches: number;
}

/** Units expiring in each of the next `weeks` weeks (week 0 starts today); expired batches are left out. */
export function expiryTimeline(
  batches: readonly ErpRecord[],
  today: string,
  weeks = 12,
): ExpiryWeek[] {
  const rows = Array.from({ length: weeks }, (_, i) => ({
    start: addDays(today, i * 7),
    quantity: 0,
    batches: 0,
  }));
  for (const batch of batches) {
    const quantity = num(batch['quantity']);
    const days = daysUntil(batch['expiry_date'], today);
    if (quantity <= 0 || days === null || days < 0) continue;
    const row = rows[Math.floor(days / 7)];
    if (!row) continue;
    row.quantity += quantity;
    row.batches += 1;
  }
  return rows;
}

/* ── Serial trace ─────────────────────────────────────────────────────── */

export interface TraceEvent {
  readonly at: string;
  readonly kind: string;
  readonly quantity: number;
  readonly warehouse: string;
  readonly reference: string;
}

/** Movements that carried this serial, oldest first. */
export function serialEvents(serial: string, movements: readonly ErpRecord[]): TraceEvent[] {
  const wanted = serial.trim().toLowerCase();
  if (!wanted) return [];
  return movements
    .filter((m) =>
      str(m['serial_number'])
        .split(',')
        .some((s) => s.trim().toLowerCase() === wanted),
    )
    .map((m) => ({
      at: str(m['moved_at']) || str(m['created_at']),
      kind: str(m['movement_type']),
      quantity: num(m['quantity']),
      warehouse: str(m['warehouse_name']),
      reference: str(m['reference_number']),
    }))
    .sort((a, b) => Date.parse(a.at) - Date.parse(b.at) || a.at.localeCompare(b.at));
}

export type Warranty = 'none' | 'active' | 'ending' | 'ended';

/** Warranty state on `today`: ending = 30 days or less left. */
export function warrantyState(serial: ErpRecord, today: string): Warranty {
  const days = daysUntil(serial['warranty_end'], today);
  if (days === null) return 'none';
  if (days < 0) return 'ended';
  return days <= 30 ? 'ending' : 'active';
}

/* ── Warehouses ───────────────────────────────────────────────────────── */

export interface WarehouseStock {
  readonly warehouseId: string;
  /** Products and variants with stock on hand. */
  readonly skus: number;
  readonly units: number;
  readonly reserved: number;
  /** Lines below zero (sold before received). */
  readonly negative: number;
}

export function stockPerWarehouse(levels: readonly ErpRecord[]): Map<string, WarehouseStock> {
  const acc = new Map<
    string,
    { skus: Set<string>; units: number; reserved: number; negative: number }
  >();
  for (const row of levels) {
    const warehouseId = str(row['warehouse_id']);
    if (!warehouseId) continue;
    const entry = acc.get(warehouseId) ?? {
      skus: new Set<string>(),
      units: 0,
      reserved: 0,
      negative: 0,
    };
    const onHand = num(row['quantity_on_hand']);
    if (onHand > 0) {
      entry.skus.add(`${str(row['product_id'])}|${str(row['product_variant_id'])}`);
      entry.units += onHand;
    } else if (onHand < 0) {
      entry.negative += 1;
    }
    entry.reserved += Math.max(0, num(row['quantity_reserved']));
    acc.set(warehouseId, entry);
  }
  return new Map(
    [...acc.entries()].map(([warehouseId, e]) => [
      warehouseId,
      {
        warehouseId,
        skus: e.skus.size,
        units: e.units,
        reserved: e.reserved,
        negative: e.negative,
      },
    ]),
  );
}

/** What a stock line can still give: its available quantity, else what is on hand, else 0. */
export function availableQuantity(level: ErpRecord): number {
  const n = Number(level['quantity_available'] ?? level['quantity_on_hand']);
  return Number.isFinite(n) ? n : 0;
}

/** What one transfer line takes from a stock row. */
export interface TransferTake {
  readonly stockId: string;
  readonly quantity: number;
  readonly serials?: readonly string[] | undefined;
}

/**
 * The first line that takes its stock row past what the row has available,
 * counting the lines above it that take from the same row (the server adds
 * them up too), with what they ask for together; null when every row has enough.
 */
export function firstOverdrawnLine(
  lines: readonly TransferTake[],
  availableOf: (stockId: string) => number,
): { readonly index: number; readonly asked: number; readonly available: number } | null {
  const asked = new Map<string, number>();
  for (const [index, line] of lines.entries()) {
    const total = Math.round(((asked.get(line.stockId) ?? 0) + line.quantity) * 10_000) / 10_000;
    asked.set(line.stockId, total);
    const available = availableOf(line.stockId);
    if (total > available) return { index, asked: total, available };
  }
  return null;
}

/** The first serial number ticked on two lines, at the later line; null when none is. */
export function firstRepeatedSerial(
  lines: readonly TransferTake[],
): { readonly index: number; readonly serial: string } | null {
  const seen = new Set<string>();
  for (const [index, line] of lines.entries()) {
    for (const serial of line.serials ?? []) {
      if (seen.has(serial)) return { index, serial };
      seen.add(serial);
    }
  }
  return null;
}

/* ── Flow by movement type ────────────────────────────────────────────── */

export interface TypeDay {
  readonly day: string;
  /** Units moved per movement type (absolute). */
  readonly byType: Readonly<Record<string, number>>;
  readonly total: number;
}

/** Units moved per company calendar day and movement type, in or out alike. */
export function flowByType(movements: readonly ErpRecord[], days: readonly string[]): TypeDay[] {
  const index = new Map(days.map((d, i) => [d, i]));
  const rows = days.map((day) => ({ day, byType: {} as Record<string, number>, total: 0 }));
  for (const m of movements) {
    const i = index.get(movementDay(m));
    if (i === undefined) continue;
    const type = str(m['movement_type']) || 'other';
    const q = Math.abs(num(m['quantity']));
    const row = rows[i]!;
    row.byType[type] = (row.byType[type] ?? 0) + q;
    row.total += q;
  }
  return rows;
}

/** Movement types by units moved, largest first. */
export function typeTotals(
  movements: readonly ErpRecord[],
): { type: string; units: number; count: number }[] {
  const map = new Map<string, { units: number; count: number }>();
  for (const m of movements) {
    const type = str(m['movement_type']) || 'other';
    const entry = map.get(type) ?? { units: 0, count: 0 };
    entry.units += Math.abs(num(m['quantity']));
    entry.count += 1;
    map.set(type, entry);
  }
  return [...map.entries()]
    .map(([type, e]) => ({ type, ...e }))
    .sort((a, b) => b.units - a.units || a.type.localeCompare(b.type));
}
