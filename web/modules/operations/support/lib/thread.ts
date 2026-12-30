import type { ErpRecord } from '@erp/kit/entity';
import { matchTerms } from '@erp/kit/termSearch';
import { textOf } from './records';

/**
 * A ticket's conversation (linear-erp TicketComments under a ticket): the
 * request as opened, then every reply and internal note (`TicketComment`
 * by `ticket_id`), oldest first. The server records each comment's author.
 */

export interface ThreadEntry {
  readonly id: string;
  readonly kind: 'request' | 'reply' | 'note';
  readonly body: string;
  /** User id of the author; '' for the opening request. */
  readonly authorId: string;
  readonly at: string;
  readonly archived: boolean;
  readonly delivery?: ReplyDelivery | undefined;
}

/** Where the email of a reply stands (`TicketComment.email_status`). */
export interface ReplyDelivery {
  readonly state: 'queued' | 'sent' | 'failed' | 'not_sent';
  readonly to: string;
  readonly reason: string;
  readonly sentAt: string;
}

/** Where a reply on the ticket goes (`getTicketReplyTarget`). */
export interface ReplyTarget {
  readonly to: string;
  readonly emails: boolean;
  readonly reason?: string | undefined;
}

export const COMMENT_FIELDS = [
  'id',
  'ticket_id',
  'body',
  'internal',
  'author_id',
  'status',
  'created_at',
  'email_status',
  'email_to',
  'email_error',
  'email_sent_at',
] as const;

const DELIVERY_STATES: ReadonlySet<string> = new Set(['queued', 'sent', 'failed', 'not_sent']);

/** Undefined for a note, and for a reply from before replies were emailed. */
function deliveryOf(comment: ErpRecord): ReplyDelivery | undefined {
  const state = textOf(comment, 'email_status');
  if (comment['internal'] === true || !DELIVERY_STATES.has(state)) return undefined;
  return {
    state: state as ReplyDelivery['state'],
    to: textOf(comment, 'email_to'),
    reason: textOf(comment, 'email_error'),
    sentAt: textOf(comment, 'email_sent_at'),
  };
}

const SENDING_MS = 2 * 60_000;

/** True while a reply posted in the last two minutes is still on its way. */
export function isSending(entries: readonly ThreadEntry[], now: number): boolean {
  return entries.some(
    (entry) => entry.delivery?.state === 'queued' && now - (Date.parse(entry.at) || 0) < SENDING_MS,
  );
}

export function buildThread(ticket: ErpRecord, comments: readonly ErpRecord[]): ThreadEntry[] {
  const entries: ThreadEntry[] = [];
  const opening = textOf(ticket, 'description');
  entries.push({
    id: 'request',
    kind: 'request',
    body: opening,
    authorId: '',
    at: textOf(ticket, 'opened_at') || textOf(ticket, 'created_at'),
    archived: false,
  });
  const replies = comments
    .map((c, i): ThreadEntry => ({
      id: textOf(c, 'id') || `comment-${i}`,
      kind: c['internal'] === true ? 'note' : 'reply',
      body: textOf(c, 'body'),
      authorId: textOf(c, 'author_id'),
      at: textOf(c, 'created_at'),
      archived: textOf(c, 'status').toLowerCase() === 'archived',
      delivery: deliveryOf(c),
    }))
    .sort((a, b) => (Date.parse(a.at) || 0) - (Date.parse(b.at) || 0));
  return [...entries, ...replies];
}

/**
 * When the first reply was given: the time the server recorded on the ticket,
 * else (a ticket from before it did) the oldest reply that is not a note.
 */
export function firstReplyAt(ticket: ErpRecord, comments: readonly ErpRecord[]): number | null {
  const recorded = Date.parse(textOf(ticket, 'first_response_at'));
  if (Number.isFinite(recorded)) return recorded;
  let first: number | null = null;
  for (const comment of comments) {
    if (comment['internal'] === true) continue;
    if (textOf(comment, 'status').toLowerCase() === 'archived') continue;
    const at = Date.parse(textOf(comment, 'created_at'));
    if (Number.isFinite(at) && (first === null || at < first)) first = at;
  }
  return first;
}

export interface ThreadStats {
  readonly replies: number;
  readonly notes: number;
  readonly people: number;
}

export function filterThread(
  entries: readonly ThreadEntry[],
  query: string,
  filter: string,
  authors: ReadonlyMap<string, string>,
  customer: string,
): ThreadEntry[] {
  const matches = matchTerms(query);
  return entries.filter((entry) => {
    if (filter === 'undelivered') {
      if (entry.delivery?.state !== 'failed' && entry.delivery?.state !== 'not_sent') return false;
    } else if (filter && entry.kind !== filter) return false;
    const name = entry.kind === 'request' ? customer : (authors.get(entry.authorId) ?? '');
    return matches(entry.body, name, entry.delivery?.to ?? '', entry.delivery?.reason ?? '');
  });
}

export function threadStats(entries: readonly ThreadEntry[]): ThreadStats {
  const people = new Set<string>();
  let replies = 0;
  let notes = 0;
  for (const entry of entries) {
    if (entry.kind === 'reply') replies++;
    if (entry.kind === 'note') notes++;
    if (entry.authorId) people.add(entry.authorId);
  }
  return { replies, notes, people: people.size };
}
