import type { ErpRecord } from '@erp/kit/entity';
import { isoDayOf, localIsoDay } from '@erp/kit/days';
import { EVENT_STATUS_OPTIONS } from './fields';

/** What the box office reads of events, ticket types, tickets and sessions. */
export const EVENT_FIELDS = [
  'id',
  'name',
  'event_code',
  'venue',
  'starts_at',
  'ends_at',
  'capacity',
  'status',
];
export const TYPE_FIELDS = [
  'id',
  'name',
  'event_id',
  'product_id',
  'price',
  'currency',
  'quantity_available',
  'status',
  'sales_start',
  'sales_end',
];
export const TICKET_READ_FIELDS = [
  'id',
  'ticket_code',
  'event_id',
  'ticket_type_id',
  'name',
  'status',
  'issued_at',
  'checked_in_at',
  'customer_id',
  'voided',
];
export const SESSION_FIELDS = [
  'id',
  'event_id',
  'name',
  'room',
  'starts_at',
  'ends_at',
  'status',
  'capacity',
];
/** Events the door can still sell for or admit to. */
export const OPEN_EVENT_STATUSES = ['scheduled', 'published', 'active'];

export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

export function eventStatusLabel(value: unknown): string {
  return EVENT_STATUS_OPTIONS.find((o) => o.value === value)?.label ?? String(value ?? '');
}

const startOf = (record: ErpRecord) =>
  Date.parse(String(record['starts_at'] ?? '')) || Number.MAX_SAFE_INTEGER;

/** Events soonest first; those without a start go last. */
export function eventsByStart(events: readonly ErpRecord[]): ErpRecord[] {
  return [...events].sort((a, b) => startOf(a) - startOf(b));
}

export type SalesWindowStatus = 'open' | 'not_started' | 'ended';

/** Whether a ticket type is currently on sale within its optional sales_start..sales_end window. */
export function salesWindowStatus(row: ErpRecord, now: Date = new Date()): SalesWindowStatus {
  const today = localIsoDay(now);
  const checkBound = (raw: unknown, bound: 'start' | 'end'): boolean => {
    if (typeof raw !== 'string') return false;
    const trimmed = raw.trim();
    if (!trimmed) return false;
    if (!trimmed.includes('T')) {
      const day = isoDayOf(trimmed);
      if (!day) return false;
      return bound === 'start' ? today < day : today > day;
    }
    const ms = Date.parse(trimmed);
    if (Number.isNaN(ms)) return false;
    return bound === 'start' ? now.getTime() < ms : now.getTime() > ms;
  };
  if (checkBound(row['sales_start'], 'start')) return 'not_started';
  if (checkBound(row['sales_end'], 'end')) return 'ended';
  return 'open';
}
