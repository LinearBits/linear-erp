import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatTime } from '@erp/kit/format';
import { arrivalOf, type Arrival, type LayoutOccupancy } from './floor';

/** How the floor names, times and sizes a reservation. */

/** The name the booking is under, else the customer's, else "Guest". */
export function guestName(record: ErpRecord, refs: ReadonlyMap<string, string>): string {
  const name = typeof record['name'] === 'string' ? record['name'].trim() : '';
  const customer = typeof record['customer_id'] === 'string' ? refs.get(record['customer_id']) : '';
  return name || customer || 'Guest';
}

/** The reservation's local time ("7:30 PM"), or a dash without one. */
export function timeLabel(record: ErpRecord): string {
  return formatTime(record['reservation_time']) || '—';
}

export function partySize(record: ErpRecord): number {
  const n = Number(record['party_size']);
  return Number.isFinite(n) && n > 0 ? n : 0;
}

/** Whether the reservation time has come (the server allows a no-show from then). */
export function timePassed(record: ErpRecord, now: number = Date.now()): boolean {
  const at = Date.parse(String(record['reservation_time'] ?? ''));
  return Number.isFinite(at) && now >= at;
}

/** Whether a booking matches a search: the guest, the phone, or its table layout. */
export function matchesBooking(
  record: ErpRecord,
  refs: ReadonlyMap<string, string>,
  query: string,
): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  const layout = record['table_layout_id'];
  const table = typeof layout === 'string' ? (refs.get(layout) ?? '') : '';
  const phone = typeof record['contact_phone'] === 'string' ? record['contact_phone'] : '';
  return [guestName(record, refs), phone, table].some((value) => value.toLowerCase().includes(q));
}

/** How long a party has waited: "just now", "12 min", "1 h 5 min". */
export function waitedLabel(minutes: number): string {
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${formatCount(minutes)} min`;
  return `${formatCount(Math.floor(minutes / 60))} h ${formatCount(minutes % 60)} min`;
}

/** Cancelled or missed: the booking no longer expects anyone. */
export function isClosed(record: ErpRecord): boolean {
  const status = String(record['status'] ?? '').toLowerCase();
  return status === 'cancelled' || status === 'no_show';
}

interface ArrivalBadge {
  readonly label: string;
  readonly className: string;
}

const ARRIVAL_BADGE: Partial<Record<Arrival, ArrivalBadge>> = {
  late: { label: 'Late', className: 'bg-badbg text-bad' },
  due: { label: 'Due', className: 'bg-warnbg text-warn' },
};

/** "Late" or "Due" on the live floor (`now` set); nothing otherwise. */
export function arrivalBadge(record: ErpRecord, now: Date | null): ArrivalBadge | undefined {
  return now ? ARRIVAL_BADGE[arrivalOf(record, now)] : undefined;
}

/** The text tone of a layout's free tables: overbooked, full, or room left. */
export function freeTone(layout: LayoutOccupancy): 'text-bad' | 'text-warn' | 'text-good' {
  return layout.overbooked ? 'text-bad' : layout.free === 0 ? 'text-warn' : 'text-good';
}

/** "2 of 6 free", or how far a layout is overbooked. */
export function freeLabel(layout: LayoutOccupancy): string {
  return layout.overbooked
    ? `Overbooked by ${formatCount(layout.holding.length - layout.tables)}`
    : `${formatCount(layout.free)} of ${formatCount(layout.tables)} free`;
}
