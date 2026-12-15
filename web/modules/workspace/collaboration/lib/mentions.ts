import type { Member } from './members';
import { escapeRegExp } from '@linearbits/shared/escapeRegExp';

/**
 * Comment mentions (linear-erp collaboration `comment_mentions.go`): a person
 * picked from the composer's list is written into the text as `@Their Name`
 * and sent in `mentions` as `{ user_id, name }`. The server keeps only the
 * mentions whose `@name` the text still holds and tells each person once.
 */
export interface Mention {
  readonly user_id: string;
  readonly name: string;
}

/** A member the composer can mention. */
export type MemberOption = Member;

const QUERY = /(^|[\s([{"'“‘])@([\p{L}\p{N}._+-]{0,40})$/u;

/** The `@query` typed just before the caret: where its `@` is and what follows it. */
export function mentionQueryAt(
  text: string,
  caret: number,
): { readonly start: number; readonly query: string } | null {
  const before = text.slice(0, caret);
  const match = QUERY.exec(before);
  if (!match) return null;
  const query = match[2] ?? '';
  return { start: before.length - query.length - 1, query };
}

/** `text` with the `@query` from `start` to `caret` replaced by `@name` and a space. */
export function insertMention(
  text: string,
  start: number,
  caret: number,
  name: string,
): { readonly text: string; readonly caret: number } {
  const after = text.slice(caret);
  const token = `@${name}`;
  const next = `${text.slice(0, start)}${token}${after.startsWith(' ') ? '' : ' '}${after}`;
  return { text: next, caret: start + token.length + 1 };
}

/** The mentions whose `@name` the text still holds, once per person. */
export function mentionsIn(text: string, mentions: readonly Mention[]): Mention[] {
  const seen = new Set<string>();
  return mentions.filter((m) => {
    if (seen.has(m.user_id) || !text.includes(`@${m.name}`)) return false;
    seen.add(m.user_id);
    return true;
  });
}

/** A comment's stored `mentions`, as a list or its JSON. */
export function readMentions(raw: unknown): Mention[] {
  let value = raw;
  if (typeof value === 'string') {
    try {
      value = JSON.parse(value);
    } catch {
      return [];
    }
  }
  if (!Array.isArray(value)) return [];
  const out: Mention[] = [];
  for (const item of value) {
    if (!item || typeof item !== 'object') continue;
    const entry = item as Record<string, unknown>;
    const rawId = typeof entry['user_id'] === 'string' ? entry['user_id'] : entry['id'];
    const id = typeof rawId === 'string' ? rawId.trim() : '';
    const name = typeof entry['name'] === 'string' ? entry['name'].trim().replace(/\s+/g, ' ') : '';
    if (id && name && !out.some((m) => m.user_id === id)) out.push({ user_id: id, name });
  }
  return out;
}

export interface CommentPart {
  readonly text: string;
  readonly mention?: Mention | undefined;
}

/** The text in plain runs and `@name` mentions, so the mentions can be drawn apart. */
export function splitMentions(text: string, mentions: readonly Mention[]): CommentPart[] {
  const byName = new Map<string, Mention>();
  for (const m of mentions) if (!byName.has(m.name)) byName.set(m.name, m);
  if (byName.size === 0 || !text) return text ? [{ text }] : [];
  const names = [...byName.keys()].sort((a, b) => b.length - a.length).map(escapeRegExp);
  const pattern = new RegExp(`@(${names.join('|')})`, 'g');
  const parts: CommentPart[] = [];
  let last = 0;
  for (const match of text.matchAll(pattern)) {
    const at = match.index;
    if (at > last) parts.push({ text: text.slice(last, at) });
    parts.push({ text: match[0], mention: byName.get(match[1] ?? '') });
    last = at + match[0].length;
  }
  if (last < text.length) parts.push({ text: text.slice(last) });
  return parts;
}

/** The members the composer offers: all but `excludeId` (the person writing), at most `limit`. */
export function memberOptions(
  members: readonly Member[],
  excludeId: string,
  limit = members.length,
): MemberOption[] {
  return members.filter((m) => m.id !== excludeId).slice(0, limit);
}
