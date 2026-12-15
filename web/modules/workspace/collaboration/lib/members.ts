import { callErpFunction } from '@erp-platform/api/client';

/**
 * The company's members (linear-erp collaboration `members.go`): the people a
 * comment can mention and a task be assigned to. Each lookup follows the right
 * of its flow, not `users:view`: the @ list needs `comment:create`, the
 * assignee picker `tasks:assign`. `email` is set only for a caller who may
 * read the user directory. A type, not an interface: a member is also a
 * record the assignee picker lists.
 */
export type Member = {
  readonly id: string;
  readonly name: string;
  readonly email: string;
};

export type MemberLookup = 'listMentionableMembers' | 'listAssignableMembers';

const str = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

/** The members in a lookup's answer (`{ items }`), each with an id and a name, once each. */
export function readMembers(raw: unknown): Member[] {
  const items =
    raw && typeof raw === 'object' && Array.isArray((raw as { items?: unknown }).items)
      ? (raw as { items: unknown[] }).items
      : [];
  const out: Member[] = [];
  for (const item of items) {
    if (!item || typeof item !== 'object') continue;
    const entry = item as Record<string, unknown>;
    const id = str(entry['id']);
    const name = str(entry['name']).replace(/\s+/g, ' ');
    if (!id || !name || out.some((m) => m.id === id)) continue;
    out.push({ id, name, email: str(entry['email']) });
  }
  return out;
}

/** Up to `limit` members whose name holds `query` (all of them, by name, when it is empty). */
export async function searchMembers(
  lookup: MemberLookup,
  query: string,
  limit: number,
  signal?: AbortSignal,
): Promise<Member[]> {
  return readMembers(await callErpFunction<unknown>(lookup, { q: query, limit }, signal));
}

/** The members among `ids`: someone who left the company, or was never in it, is not returned. */
export async function membersById(
  lookup: MemberLookup,
  ids: readonly string[],
  signal?: AbortSignal,
): Promise<Member[]> {
  const wanted = [...new Set(ids.map((id) => id.trim()).filter(Boolean))];
  if (wanted.length === 0) return [];
  return readMembers(await callErpFunction<unknown>(lookup, { ids: wanted }, signal));
}
