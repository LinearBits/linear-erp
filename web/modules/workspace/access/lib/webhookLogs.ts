import type { ErpTone } from '@erp/kit/entity';
import { formatCount, formatDecimal } from '@erp/kit/format';
import { webhookEventLabel } from './webhookEvents';
import { formatDateTime, hostOf } from './format';

/**
 * A webhook's delivery log (`getWebhookLogs`): each attempt to post an event,
 * its HTTP status, how long it took, and whether the delivery gave up
 * (dead letter, which `retryDeadLetter` sends again). A test send
 * (`sendTestWebhook`) is logged too, as its own outcome.
 */

export const DELIVERY_OUTCOMES = [
  { value: '', label: 'All' },
  { value: 'delivered', label: 'Delivered', tone: 'good' },
  { value: 'failed', label: 'Failed, retrying', tone: 'warn' },
  { value: 'dead_letter', label: 'Gave up', tone: 'bad' },
  { value: 'test', label: 'Tests' },
] as const satisfies readonly { value: string; label: string; tone?: ErpTone }[];

export type DeliveryOutcome = (typeof DELIVERY_OUTCOMES)[number]['value'];

export interface DeliveryRow {
  readonly id: string;
  readonly webhookId?: string;
  readonly event: string;
  readonly url: string;
  readonly statusCode: number;
  readonly success: boolean;
  readonly attempt: number;
  readonly error: string;
  readonly durationMs: number;
  readonly deadLetter: boolean;
  readonly isTest: boolean;
  readonly createdAt: string;
  readonly payload: Readonly<Record<string, unknown>> | null;
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');
const num = (value: unknown) => (typeof value === 'number' && Number.isFinite(value) ? value : 0);

export function readDeliveries(payload: unknown): {
  readonly rows: readonly DeliveryRow[];
  readonly total: number;
} {
  const data =
    payload && typeof payload === 'object' && !Array.isArray(payload)
      ? (payload as Record<string, unknown>)
      : {};
  const items = Array.isArray(data['items']) ? (data['items'] as unknown[]) : [];
  const rows = items
    .filter((r): r is Record<string, unknown> => !!r && typeof r === 'object')
    .map((r) => {
      const snapshot = r['payload_snapshot'];
      return {
        id: text(r['id']),
        webhookId: text(r['webhook_id']),
        event: text(r['event']),
        url: text(r['url']),
        statusCode: num(r['status_code']),
        success: r['success'] === true,
        attempt: num(r['attempt']),
        error: text(r['error_message']),
        durationMs: num(r['duration_ms']),
        deadLetter: r['dead_letter'] === true,
        isTest: r['is_test'] === true,
        createdAt: text(r['created_at']),
        payload:
          snapshot && typeof snapshot === 'object' && !Array.isArray(snapshot)
            ? (snapshot as Record<string, unknown>)
            : null,
      };
    })
    .filter((r) => r.id);
  return { rows, total: num(data['total']) || rows.length };
}

export function deliveryOutcome(row: DeliveryRow): {
  readonly label: string;
  readonly tone: ErpTone;
} {
  if (row.isTest) {
    return row.success
      ? { label: 'Test delivered', tone: 'good' }
      : { label: 'Test failed', tone: 'bad' };
  }
  if (row.success) return { label: 'Delivered', tone: 'good' };
  if (row.deadLetter) return { label: 'Gave up', tone: 'bad' };
  return { label: 'Failed, retrying', tone: 'warn' };
}

/** "HTTP 503", "No response", "HTTP 200". */
export function statusText(row: DeliveryRow): string {
  return row.statusCode > 0 ? `HTTP ${row.statusCode}` : 'No response';
}

/** Share of deliveries that went through, as a whole percent; null with none. */
export function successRate(delivered: number, total: number): number | null {
  if (total <= 0) return null;
  return Math.round((delivered / total) * 100);
}

export function formatDuration(ms: number): string {
  if (ms <= 0) return '—';
  if (ms < 1000) return `${formatCount(Math.round(ms))} ms`;
  return `${formatDecimal(ms / 1000, ms < 10_000 ? 1 : 0)} s`;
}

/** "Retry Sale made to hooks.example.com, Nov 18, 2026, 10:04 AM": tells two dead letters apart. */
export function deadLetterRetryLabel(entry: {
  readonly event?: string | undefined;
  readonly url?: string | undefined;
  readonly created_at?: string | undefined;
}): string {
  const when = formatDateTime(entry.created_at, { empty: '' });
  return `Retry ${webhookEventLabel(entry.event ?? '')}${entry.url ? ` to ${hostOf(entry.url)}` : ''}${when ? `, ${when}` : ''}`;
}
