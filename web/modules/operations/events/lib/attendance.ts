import { localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';

/**
 * An event at the door: how full it is and who has come in, from its issued
 * tickets (`issueTicket` takes a place from the ticket type; `voidTicket`
 * gives it back, so a type's capacity is what it sold plus what is left), and
 * its sessions laid out by day.
 */

const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};
const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

interface TypeAttendance {
  readonly id: string;
  readonly name: string;
  readonly sold: number;
  readonly checkedIn: number;
  /** Places still on sale (`quantity_available`). */
  readonly left: number;
  /** sold + left. */
  readonly places: number;
}

export interface Attendance {
  /** Valid or used tickets (voided ones gave their place back). */
  readonly sold: number;
  readonly checkedIn: number;
  readonly voided: number;
  /** The event's own capacity; 0 = none set. */
  readonly capacity: number;
  /** capacity − sold, or null without a capacity. */
  readonly remaining: number | null;
  /** checkedIn / sold (0–1), or null before any sale. */
  readonly checkInRate: number | null;
  readonly byType: readonly TypeAttendance[];
}

export function attendance(
  tickets: readonly ErpRecord[],
  types: readonly ErpRecord[],
  eventCapacity: unknown,
): Attendance {
  let sold = 0;
  let checkedIn = 0;
  let voided = 0;
  const perType = new Map<string, { sold: number; checkedIn: number }>();
  for (const ticket of tickets) {
    const status = text(ticket['status']).toLowerCase();
    if (status === 'voided' || ticket['voided'] === true) {
      voided += 1;
      continue;
    }
    sold += 1;
    const typeId = text(ticket['ticket_type_id']);
    const row = perType.get(typeId) ?? { sold: 0, checkedIn: 0 };
    row.sold += 1;
    if (status === 'checked_in') {
      checkedIn += 1;
      row.checkedIn += 1;
    }
    perType.set(typeId, row);
  }
  const capacity = Math.max(0, Math.floor(num(eventCapacity)));
  return {
    sold,
    checkedIn,
    voided,
    capacity,
    remaining: capacity > 0 ? capacity - sold : null,
    checkInRate: sold > 0 ? checkedIn / sold : null,
    byType: types
      .map((type) => {
        const id = text(type.id);
        const counts = perType.get(id) ?? { sold: 0, checkedIn: 0 };
        const offSale = text(type['status']).trim().toLowerCase() === 'inactive';
        const left = offSale ? 0 : Math.max(0, Math.floor(num(type['quantity_available'])));
        return {
          id,
          name: text(type['name']) || 'Ticket type',
          sold: counts.sold,
          checkedIn: counts.checkedIn,
          left,
          places: counts.sold + left,
        };
      })
      .sort((a, b) => b.sold - a.sold || a.name.localeCompare(b.name)),
  };
}

export type SessionState = 'live' | 'next' | 'later' | 'done' | 'cancelled';

interface ScheduledSession {
  readonly record: ErpRecord;
  readonly start: Date | null;
  readonly end: Date | null;
  readonly state: SessionState;
}

export interface ScheduleDay {
  /** Local YYYY-MM-DD, or '' for sessions with no start. */
  readonly day: string;
  readonly sessions: readonly ScheduledSession[];
}

function instant(value: unknown): Date | null {
  const raw = text(value);
  if (!raw) return null;
  const date = new Date(raw);
  return Number.isNaN(date.getTime()) ? null : date;
}

/**
 * One event's sessions by local day, in start order. A session is live when
 * started (by status, or by the clock within its times), the next one is the
 * first still to start, and finished or past ones are done.
 */
export function sessionSchedule(
  sessions: readonly ErpRecord[],
  eventId: string,
  now: Date,
): readonly ScheduleDay[] {
  const mine = sessions
    .filter((s) => text(s['event_id']) === eventId)
    .map((record) => ({
      record,
      start: instant(record['starts_at']),
      end: instant(record['ends_at']),
    }))
    .sort(
      (a, b) =>
        (a.start?.getTime() ?? Number.MAX_SAFE_INTEGER) -
        (b.start?.getTime() ?? Number.MAX_SAFE_INTEGER),
    );
  let nextGiven = false;
  const scheduled: ScheduledSession[] = mine.map(({ record, start, end }) => {
    const status = text(record['status']).toLowerCase();
    let state: SessionState;
    if (status === 'cancelled') state = 'cancelled';
    else if (status === 'completed') state = 'done';
    else if (status === 'active' || (start && start <= now && (end ? now < end : false)))
      state = 'live';
    else if (start && start > now) {
      state = nextGiven ? 'later' : 'next';
      nextGiven = true;
    } else state = start ? 'done' : 'later';
    return { record, start, end, state };
  });
  const days = new Map<string, ScheduledSession[]>();
  for (const s of scheduled) {
    const day = s.start ? localIsoDay(s.start) : '';
    const list = days.get(day);
    if (list) list.push(s);
    else days.set(day, [s]);
  }
  return [...days.entries()]
    .sort(([a], [b]) => (a === '' ? 1 : b === '' ? -1 : a.localeCompare(b)))
    .map(([day, list]) => ({ day, sessions: list }));
}

export type ScanVerdict =
  | { readonly kind: 'admit'; readonly ticket: ErpRecord }
  | { readonly kind: 'refuse'; readonly reason: string; readonly ticket: ErpRecord | null };

/** Whether a ticket found by its code may come in to `eventId` ('' = any event). */
export function verdictFor(ticket: ErpRecord | undefined, eventId: string): ScanVerdict {
  if (!ticket) return { kind: 'refuse', reason: 'No ticket has this code.', ticket: null };
  const status = text(ticket['status']).toLowerCase();
  if (eventId && text(ticket['event_id']) !== eventId) {
    return { kind: 'refuse', reason: 'This ticket is for another event.', ticket };
  }
  if (status === 'checked_in') {
    return { kind: 'refuse', reason: 'Already checked in.', ticket };
  }
  if (status === 'voided' || ticket['voided'] === true) {
    return { kind: 'refuse', reason: 'This ticket was voided.', ticket };
  }
  if (status !== 'issued') {
    return { kind: 'refuse', reason: `A ${status || 'unknown'} ticket cannot be used.`, ticket };
  }
  return { kind: 'admit', ticket };
}
