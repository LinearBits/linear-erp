import { localDayStart, localHourOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';

/**
 * The floor plan, computed the way the reservations module books tables: a
 * reservation holds one table of its layout from its time for as long as the
 * company's seating rule gave the party (two hours without one) while it is
 * pending, draft, scheduled or confirmed, a seated party (completed) keeps its
 * table for that time too, and a party may not exceed the layout's seats per
 * table.
 */
export const DEFAULT_TURN_MS = 2 * 60 * 60 * 1000;
/** The longest a party can hold a table (the server's `maxTurn`). */
export const MAX_TURN_MS = 12 * 60 * 60 * 1000;
const HOLDING_STATUSES = ['pending', 'draft', 'scheduled', 'confirmed'] as const;

function text(record: ErpRecord, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value.trim() : '';
}

function count(record: ErpRecord, key: string): number {
  const n = Number(record[key]);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
}

function holdsTable(record: ErpRecord): boolean {
  const status = text(record, 'status').toLowerCase();
  return status === '' || (HOLDING_STATUSES as readonly string[]).includes(status);
}

function timeOf(record: ErpRecord): number | null {
  const at = Date.parse(text(record, 'reservation_time'));
  return Number.isFinite(at) ? at : null;
}

/** An open booking, or a seated party still at its table. */
function occupiesTable(record: ErpRecord): boolean {
  return holdsTable(record) || text(record, 'status').toLowerCase() === 'completed';
}

/** How long the party keeps its table. */
function turnMs(record: ErpRecord): number {
  return count(record, 'turn_minutes') * 60_000 || DEFAULT_TURN_MS;
}

/**
 * Whether `record` leaves no table for a party that comes at `at`: it sits
 * there then, or arrives before that party would be done. How long the new
 * party stays is not known yet: as long as this one, two hours at most.
 */
export function holdsAt(record: ErpRecord, at: Date): boolean {
  const time = timeOf(record);
  if (!occupiesTable(record) || time === null) return false;
  const turn = turnMs(record);
  const since = at.getTime() - time;
  return since < turn && since > -Math.min(turn, DEFAULT_TURN_MS);
}

export interface LayoutOccupancy {
  readonly id: string;
  readonly name: string;
  readonly area: string;
  /** Tables in the layout (the server books at least one). */
  readonly tables: number;
  /** Seats per table; 0 = no limit set. */
  readonly seatsPerTable: number;
  /** Reservations and seated parties taking a table at the chosen time, earliest first. */
  readonly holding: readonly ErpRecord[];
  readonly covers: number;
  readonly free: number;
  /** More bookings than tables (saved before a layout shrank, or outside the guard). */
  readonly overbooked: boolean;
  /** Open bookings for the day on this layout. */
  readonly dayBookings: number;
  readonly active: boolean;
}

export function layoutOccupancy(
  layouts: readonly ErpRecord[],
  reservations: readonly ErpRecord[],
  at: Date,
  /** The day's bookings, for `dayBookings`; defaults to `reservations`. */
  dayReservations: readonly ErpRecord[] = reservations,
): LayoutOccupancy[] {
  return layouts.map((layout) => {
    const id = text(layout, 'id');
    const tables = Math.max(1, count(layout, 'table_count'));
    const mine = reservations.filter((r) => text(r, 'table_layout_id') === id);
    const holding = mine
      .filter((r) => holdsAt(r, at))
      .sort((a, b) => (timeOf(a) ?? 0) - (timeOf(b) ?? 0));
    return {
      id,
      name: text(layout, 'name') || 'Table layout',
      area: text(layout, 'area'),
      tables,
      seatsPerTable: count(layout, 'seat_capacity'),
      holding,
      covers: holding.reduce((sum, r) => sum + count(r, 'party_size'), 0),
      free: Math.max(0, tables - holding.length),
      overbooked: holding.length > tables,
      dayBookings: dayReservations.filter((r) => text(r, 'table_layout_id') === id && holdsTable(r))
        .length,
      active: text(layout, 'status').toLowerCase() !== 'inactive',
    };
  });
}

export interface FloorSummary {
  readonly tables: number;
  readonly seats: number;
  readonly freeTables: number;
  readonly busyTables: number;
}

export function floorSummary(occupancy: readonly LayoutOccupancy[]): FloorSummary {
  let tables = 0;
  let seats = 0;
  let free = 0;
  for (const layout of occupancy) {
    if (!layout.active) continue;
    tables += layout.tables;
    seats += layout.tables * layout.seatsPerTable;
    free += layout.free;
  }
  return { tables, seats, freeTables: free, busyTables: tables - free };
}

export interface DaySummary {
  readonly bookings: number;
  /** Guests expected: parties of reservations that still hold a table or were seated. */
  readonly covers: number;
  readonly confirmed: number;
  /** Pending, draft or booked: still to confirm. */
  readonly waiting: number;
  readonly seated: number;
  readonly cancelled: number;
  readonly noShow: number;
  /** Holding a table but on no layout. */
  readonly unassigned: number;
}

export function daySummary(reservations: readonly ErpRecord[]): DaySummary {
  const summary = {
    bookings: reservations.length,
    covers: 0,
    confirmed: 0,
    waiting: 0,
    seated: 0,
    cancelled: 0,
    noShow: 0,
    unassigned: 0,
  };
  for (const r of reservations) {
    const status = text(r, 'status').toLowerCase();
    if (status === 'confirmed') summary.confirmed++;
    else if (status === 'completed') summary.seated++;
    else if (status === 'cancelled') summary.cancelled++;
    else if (status === 'no_show') summary.noShow++;
    else summary.waiting++;
    if (holdsTable(r) || status === 'completed') summary.covers += count(r, 'party_size');
    if (holdsTable(r) && !text(r, 'table_layout_id')) summary.unassigned++;
  }
  return summary;
}

const DAY_MINUTES = 24 * 60;

/** Minutes since midnight on the company's clock (the browser's when none is set). */
function wallMinutes(at: Date): number {
  const { hour, start } = localHourOf(at);
  return hour * 60 + Math.floor((at.getTime() - start.getTime()) / 60_000);
}

/** "19:00"-style time of `at` on the company's clock, for a `<input type="time">`. */
export function timeInputValue(at: Date): string {
  const minutes = wallMinutes(at);
  const hh = String(Math.floor(minutes / 60)).padStart(2, '0');
  return `${hh}:${String(minutes % 60).padStart(2, '0')}`;
}

/**
 * The instant the company's clock reads `time` (HH:MM) on its calendar `day`
 * (YYYY-MM-DD), the day the floor shows; null when either is malformed.
 */
export function atDayTime(day: string, time: string): Date | null {
  const t = /^(\d{2}):(\d{2})$/.exec(time);
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day) || !t || Number(t[1]) >= 24 || Number(t[2]) >= 60)
    return null;
  const start = Date.parse(localDayStart(day));
  if (Number.isNaN(start)) return null;
  const target = Number(t[1]) * 60 + Number(t[2]);
  const guess = new Date(start + target * 60_000);
  // A clock change earlier that day moves the wall clock off by its offset.
  const drift =
    ((((wallMinutes(guess) - target) % DAY_MINUTES) + DAY_MINUTES * 1.5) % DAY_MINUTES) -
    DAY_MINUTES / 2;
  const fixed = new Date(guess.getTime() - drift * 60_000);
  return drift !== 0 && wallMinutes(fixed) === target % DAY_MINUTES ? fixed : guess;
}

/** A party arrives on time within this; past it an unseated booking is late. */
const LATE_AFTER_MS = 15 * 60 * 1000;
/** A booking this close is due: get its table ready. */
const DUE_WITHIN_MS = 30 * 60 * 1000;

export type Arrival = 'late' | 'due' | 'later' | 'seated' | 'closed';

/** Where a booking stands against the clock, for the live floor. */
export function arrivalOf(record: ErpRecord, now: Date): Arrival {
  const status = text(record, 'status').toLowerCase();
  if (status === 'completed') return 'seated';
  if (!holdsTable(record)) return 'closed';
  const time = timeOf(record);
  if (time === null) return 'later';
  const delta = time - now.getTime();
  if (delta < -LATE_AFTER_MS) return 'late';
  if (delta <= DUE_WITHIN_MS) return 'due';
  return 'later';
}

export interface WaitingParty {
  readonly record: ErpRecord;
  readonly party: number;
  /** Whole minutes since the party was put on the list. */
  readonly waitedMinutes: number;
}

/**
 * The waitlist: pending reservations with no table yet (walk-ins, or a booking
 * waiting for room), longest wait first. They hold no table until seated.
 */
export function waitlist(reservations: readonly ErpRecord[], now: Date): readonly WaitingParty[] {
  return reservations
    .filter((r) => {
      const arrival = timeOf(r);
      return (
        text(r, 'status').toLowerCase() === 'pending' &&
        !text(r, 'table_layout_id') &&
        arrival !== null &&
        arrival <= now.getTime()
      );
    })
    .map((record) => {
      const since = timeOf(record) ?? now.getTime();
      return {
        record,
        party: count(record, 'party_size'),
        waitedMinutes: Math.max(0, Math.floor((now.getTime() - since) / 60_000)),
      };
    })
    .sort((a, b) => b.waitedMinutes - a.waitedMinutes);
}

/** Active layouts with a free table now that seat `party`, most free tables first. */
export function fittingLayouts(
  occupancy: readonly LayoutOccupancy[],
  party: number,
): readonly LayoutOccupancy[] {
  return occupancy
    .filter((l) => l.active && l.free > 0 && (l.seatsPerTable === 0 || party <= l.seatsPerTable))
    .sort((a, b) => b.free - a.free || a.name.localeCompare(b.name));
}
