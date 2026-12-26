import type { ErpRecord } from '@erp/kit/entity';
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
