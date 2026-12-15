import type { ErpTone } from '@erp/kit/entity';
import { WEBHOOK_EVENT_GROUPS, webhookEventLabel } from '../webhookEvents';

/**
 * A webhook's test send (`sendTestWebhook`): a signed sample of one event,
 * posted at once like a real delivery, kept in the delivery log as a test and
 * never retried.
 */

export const TEST_FAILURE_KINDS = [
  'timeout',
  'dns',
  'tls',
  'refused',
  'blocked',
  'address',
  'network',
] as const;

export type TestFailureKind = (typeof TEST_FAILURE_KINDS)[number];

export interface TestSendResult {
  readonly success: boolean;
  readonly event: string;
  readonly logId: string;
  readonly statusCode: number;
  readonly durationMs: number;
  readonly responseBody: string;
  readonly responseTruncated: boolean;
  readonly errorKind: TestFailureKind | null;
  readonly error: string;
}

const FAILURE_TITLES: Record<TestFailureKind, string> = {
  timeout: 'Timed out',
  dns: 'Host name not found',
  tls: 'Secure connection failed',
  refused: 'Connection refused',
  blocked: 'Private address',
  address: 'Address not allowed',
  network: 'Could not connect',
};

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');
const num = (value: unknown) => (typeof value === 'number' && Number.isFinite(value) ? value : 0);
const isKind = (value: unknown): value is TestFailureKind =>
  TEST_FAILURE_KINDS.includes(value as TestFailureKind);

export function readTestResult(payload: unknown): TestSendResult {
  const r =
    payload && typeof payload === 'object' && !Array.isArray(payload)
      ? (payload as Record<string, unknown>)
      : {};
  const kind = r['error_kind'];
  return {
    success: r['success'] === true,
    event: text(r['event']),
    logId: text(r['log_id']),
    statusCode: num(r['status_code']),
    durationMs: num(r['duration_ms']),
    responseBody: typeof r['response_body'] === 'string' ? r['response_body'] : '',
    responseTruncated: r['response_truncated'] === true,
    errorKind: isKind(kind) ? kind : kind ? 'network' : null,
    error: text(r['error']),
  };
}

/** "Delivered", "Answered HTTP 500", "Timed out". */
export function testResultHeadline(result: TestSendResult): {
  readonly title: string;
  readonly tone: ErpTone;
} {
  if (result.success) return { title: 'Delivered', tone: 'good' };
  if (result.statusCode > 0) {
    return {
      title: `Answered HTTP ${result.statusCode}`,
      tone: result.statusCode >= 500 ? 'bad' : 'warn',
    };
  }
  if (result.errorKind) return { title: FAILURE_TITLES[result.errorKind], tone: 'bad' };
  return { title: 'Not delivered', tone: 'bad' };
}

export interface TestEventOption {
  readonly value: string;
  readonly label: string;
  readonly group: string;
}

/**
 * Events a test can send: the ones the webhook sends, or every known event for
 * a webhook that sends all of them (`*`).
 */
export function testEventOptions(events: readonly string[]): readonly TestEventOption[] {
  const own = events.filter((e) => e && e !== '*');
  if (!events.includes('*')) {
    return own.map((value) => ({ value, label: webhookEventLabel(value), group: '' }));
  }
  const known = WEBHOOK_EVENT_GROUPS.flatMap((g) =>
    g.events.map((e) => ({ value: e.value, label: e.label, group: g.title })),
  );
  const extra = own
    .filter((value) => !known.some((k) => k.value === value))
    .map((value) => ({ value, label: webhookEventLabel(value), group: 'Other' }));
  return [...known, ...extra];
}

/** The webhook's first subscribed event; the first known event for a `*` webhook. */
export function defaultTestEvent(events: readonly string[]): string {
  return events.find((e) => e && e !== '*') ?? testEventOptions(events)[0]?.value ?? '';
}
