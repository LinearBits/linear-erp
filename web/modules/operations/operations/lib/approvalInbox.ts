import type { ErpRecord } from '@erp/kit/entity';
import { matchTerms } from '@erp/kit/termSearch';
import { readChainProgress, requestLabel, type ChainProgress } from './approvalChain';
import { requestSource, type RequestSource } from './requestSource';

/**
 * The approvals inbox's view of an `ApprovalWorkflow` row: what is asked, of
 * which record, where it stands, and (for rows read with their chain) its
 * progress through the stages.
 */
export interface InboxRequest {
  readonly id: string;
  readonly type: string;
  readonly recordId: string;
  /** What the request is about (`PO-000123`, a leave's person and days), or ''. */
  readonly reference: string;
  /** What the workflow step that asks says about it, or ''. */
  readonly message: string;
  readonly source: RequestSource | null;
  readonly status: string;
  readonly createdAt: string;
  readonly progress: ChainProgress | null;
  /** The absent approver the viewer would decide it for, or ''. */
  readonly decidesFor: string;
}

export type InboxBox = 'waiting' | 'decided' | 'mine';

export type RequestOrder = '' | 'oldest' | 'deadline';

function deadline(request: InboxRequest): number {
  const progress = request.progress;
  const time = Date.parse(progress?.stages[progress.current]?.dueAt ?? '');
  return Number.isFinite(time) ? time : Infinity;
}

export function filterRequests(
  requests: readonly InboxRequest[],
  query: string,
  scope: string,
  order: RequestOrder,
): InboxRequest[] {
  const matches = matchTerms(query);
  const visible = requests.filter((request) => {
    if (scope === 'escalated') {
      if (!request.progress?.stages.some((stage) => stage.escalated)) return false;
    } else if (scope === 'stand-in') {
      if (!request.decidesFor) return false;
    } else if (scope && scope !== request.status) return false;
    return matches(
      request.reference,
      request.message,
      request.recordId,
      requestLabel(request.type),
      request.source?.name ?? '',
      request.progress?.decisions.at(-1)?.reason ?? '',
    );
  });
  if (!order) return visible;
  return visible.sort((a, b) => {
    const byDeadline = order === 'deadline' ? deadline(a) - deadline(b) : 0;
    return byDeadline || a.createdAt.localeCompare(b.createdAt);
  });
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

function payloadText(row: ErpRecord, key: string): string {
  const payload = row['raw_payload'];
  return payload && typeof payload === 'object'
    ? text((payload as Record<string, unknown>)[key])
    : '';
}

/** What the request is about ("PO-000002"), as its workflow recorded it. */
export const referenceOf = (row: ErpRecord): string => payloadText(row, 'reference');

function toRequest(row: ErpRecord, now: Date, withChain: boolean): InboxRequest {
  const progress = withChain ? readChainProgress(row, now) : null;
  return {
    id: text(row.id),
    type: text(row['entity_type']),
    recordId: text(row['entity_id']),
    reference: referenceOf(row),
    message: payloadText(row, 'message'),
    source: requestSource(row, progress),
    status: text(row['status']).toLowerCase() || 'pending',
    createdAt: text(row['created_at']),
    progress,
    decidesFor: text(row['decides_for']),
  };
}

/** Rows as requests, dropping any without an id. */
export function toRequests(
  rows: readonly ErpRecord[] | null | undefined,
  now: Date,
  withChain: boolean,
): InboxRequest[] {
  return (rows ?? []).map((row) => toRequest(row, now, withChain)).filter((r) => r.id);
}

/** Rows by `created_at`, newest first (a new array). */
export function newestFirst(rows: readonly ErpRecord[]): ErpRecord[] {
  return [...rows].sort((a, b) => text(b['created_at']).localeCompare(text(a['created_at'])));
}

export interface InboxSummary {
  /** Requests with a stage past its time limit. */
  readonly overdue: number;
  /** Requests a stage escalated. */
  readonly escalated: number;
  /** Requests routed by an approval chain. */
  readonly chained: number;
  /** When the oldest request was asked (ISO), or '' when none. */
  readonly oldest: string;
}

/** Whether a stage of the request is past its time limit. */
export function isOverdue(request: InboxRequest): boolean {
  return request.progress?.stages.some((s) => s.overdue) ?? false;
}

export function inboxSummary(waiting: readonly InboxRequest[]): InboxSummary {
  let overdue = 0;
  let escalated = 0;
  let chained = 0;
  let oldest = '';
  for (const request of waiting) {
    if (isOverdue(request)) overdue++;
    if (request.progress?.stages.some((s) => s.escalated)) escalated++;
    if (request.progress?.byChain) chained++;
    if (request.createdAt && (!oldest || request.createdAt < oldest)) oldest = request.createdAt;
  }
  return { overdue, escalated, chained, oldest };
}

/** Each kind of request with how many there are, most first. */
export function kindCounts(requests: readonly InboxRequest[]): [string, number][] {
  const counts = new Map<string, number>();
  for (const r of requests) counts.set(r.type, (counts.get(r.type) ?? 0) + 1);
  return [...counts.entries()].sort((a, b) => b[1] - a[1]);
}

const MIX_TONES = ['accent', 'warn', 'good', 'bad', 'neutral', 'accent'] as const;

export interface KindMixPart {
  readonly key: string;
  readonly label: string;
  readonly count: number;
  readonly tone: (typeof MIX_TONES)[number];
}

/** The six most common kinds as status-mix parts. */
export function kindMix(kinds: readonly (readonly [string, number])[]): KindMixPart[] {
  return kinds.slice(0, MIX_TONES.length).map(([value, count], i) => ({
    key: value || `t${i}`,
    label: requestLabel(value),
    count,
    tone: MIX_TONES[i] ?? 'neutral',
  }));
}

/**
 * Why the shown list is empty: another kind is picked while others are listed
 * (`kind`), only overdue requests are asked for while others wait
 * (`overdue`), or the box itself holds nothing (`box`).
 */
export function inboxEmptyReason({
  kindPicked,
  listed,
  overdueOnly,
  waiting,
}: {
  readonly kindPicked: boolean;
  readonly listed: number;
  readonly overdueOnly: boolean;
  readonly waiting: number;
}): 'kind' | 'overdue' | 'box' {
  if (kindPicked && listed > 0) return 'kind';
  if (overdueOnly && waiting > 0) return 'overdue';
  return 'box';
}
