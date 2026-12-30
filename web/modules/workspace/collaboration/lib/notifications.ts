import type { ErpRecord } from '@erp/kit/entity';
import { listEntities, updateEntity } from '@erp-platform/api/client';

/** Cache prefix of every notification read, so a write re-reads them all. */
export const NOTIFICATIONS_KEY = 'entity:Notification:';

export const NOTIFICATION_FIELDS = [
  'id',
  'title',
  'message',
  'type',
  'priority',
  'is_read',
  'created_at',
  'actor_name',
  'entity_type',
  'entity_id',
  'entity_name',
  'action_url',
] as const;

/**
 * The page a notification opens: its `action_url`, a path inside the ERP app
 * (`/collaboration/tasks?record=…`), under `/erp`. Null for none, or for a
 * link that would leave the app.
 */
export function notificationHref(record: ErpRecord): string | null {
  const raw = record['action_url'];
  const link = typeof raw === 'string' ? raw.trim() : '';
  if (!link.startsWith('/') || link.startsWith('//') || link.startsWith('/\\')) return null;
  return /^\/erp(?:[/?#]|$)/.test(link) ? link : `/erp${link}`;
}

const SERVER_PAGE = 100;
const MAX_PAGES = 10;
export const MAX_MARK_ALL = SERVER_PAGE * MAX_PAGES;
const CONCURRENCY = 6;

export function priorityTone(priority: unknown): 'bad' | 'warn' | null {
  switch (String(priority ?? '').toLowerCase()) {
    case 'urgent':
    case 'critical':
      return 'bad';
    case 'high':
      return 'warn';
    default:
      return null;
  }
}

function readPatch() {
  return { is_read: true, read_at: new Date().toISOString() };
}

/** The recipient may change only `is_read` / `read_at`; the server checks it is theirs. */
export function markNotificationRead(id: string) {
  return updateEntity('Notification', id, readPatch());
}

/** Runs `task` over `items`, at most `limit` at once; the first failure rejects. */
async function runPooled<T>(
  items: readonly T[],
  limit: number,
  task: (item: T) => Promise<unknown>,
): Promise<void> {
  let next = 0;
  const worker = async () => {
    while (next < items.length) {
      const item = items[next++] as T;
      await task(item);
    }
  };
  const results = await Promise.allSettled(
    Array.from({ length: Math.min(limit, items.length) }, worker),
  );
  for (const result of results) {
    if (result.status === 'rejected') throw result.reason;
  }
}

/** Marks the given notifications read, a few at a time; the first failure rejects. */
export async function markNotificationsRead(ids: readonly string[]): Promise<void> {
  const patch = readPatch();
  await runPooled(ids, CONCURRENCY, (id) => updateEntity('Notification', id, patch));
}

/**
 * Marks every unread notification of the viewer read. The server scopes the
 * list to the signed-in recipient, so this never touches anyone else's inbox.
 * Ids are collected first: marking while paging would shift the pages.
 */
export async function markAllNotificationsRead(): Promise<number> {
  const ids = new Set<string>();
  for (let page = 1; page <= MAX_PAGES; page++) {
    const result = await listEntities('Notification', {
      page,
      size: SERVER_PAGE,
      sort: '-created_at',
      filter: { is_read: false },
      fields: ['id'],
    });
    for (const row of result.items) if (typeof row.id === 'string' && row.id) ids.add(row.id);
    if (result.hasMore || result.total > ids.size) {
      if (page === MAX_PAGES || result.items.length === 0) {
        throw new Error(
          'Too many unread notifications or the inbox changed. Refresh and mark a page at a time.',
        );
      }
    } else {
      break;
    }
  }
  await markNotificationsRead([...ids]);
  return ids.size;
}
