import type { ErpRecord } from '@erp/kit/entity';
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
}

export const COMMENT_FIELDS = [
  'id',
  'ticket_id',
  'body',
  'internal',
  'author_id',
  'status',
  'created_at',
] as const;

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
    }))
    .sort((a, b) => (Date.parse(a.at) || 0) - (Date.parse(b.at) || 0));
  return [...entries, ...replies];
}

/** When the first reply the customer could see was posted; null before one. */
export function firstReplyAt(comments: readonly ErpRecord[]): number | null {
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
