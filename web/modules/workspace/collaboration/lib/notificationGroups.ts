import { humanize, type ErpRecord } from '@erp/kit/entity';
import { formatDate, formatWeekday } from '@erp/kit/format';
import { text } from './records';

/**
 * Notification grouping (linear-erp NotificationHub "group by"): the inbox
 * page's notifications by day received, by the record they are about, or by
 * kind, so twenty updates on one purchase order read as one line item.
 */

export const NOTIFICATION_GROUPINGS = [
  { value: 'day', label: 'By day' },
  { value: 'record', label: 'By record' },
  { value: 'type', label: 'By kind' },
  { value: 'none', label: 'Flat' },
] as const;

export type NotificationGrouping = (typeof NOTIFICATION_GROUPINGS)[number]['value'];

export const DEFAULT_GROUPING: NotificationGrouping = 'day';

export function isNotificationGrouping(value: unknown): value is NotificationGrouping {
  return NOTIFICATION_GROUPINGS.some((g) => g.value === value);
}

export interface NotificationGroup {
  readonly key: string;
  readonly title: string;
  /** "Purchase order", "3 from Amira" — a second line under the title. */
  readonly detail: string;
  readonly items: readonly ErpRecord[];
  readonly unread: number;
  /** Ids of the unread notifications, for "mark this group read". */
  readonly unreadIds: readonly string[];
}

function localDay(date: Date): number {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
}

/** "Today", "Yesterday", "Monday" within the week, else the date. */
export function dayBucket(value: unknown, now: Date): { key: string; title: string } {
  const at = new Date(String(value ?? ''));
  if (Number.isNaN(at.getTime())) return { key: 'undated', title: 'Undated' };
  const days = Math.round((localDay(now) - localDay(at)) / 86_400_000);
  const key = `d${localDay(at)}`;
  if (days <= 0) return { key, title: 'Today' };
  if (days === 1) return { key, title: 'Yesterday' };
  if (days < 7) return { key, title: formatWeekday(at) };
  return { key, title: formatDate(at) };
}

function keyOf(
  record: ErpRecord,
  grouping: NotificationGrouping,
  now: Date,
): { key: string; title: string; detail: string } {
  switch (grouping) {
    case 'record': {
      const type = text(record, 'entity_type');
      const id = text(record, 'entity_id');
      const name = text(record, 'entity_name');
      if (!type && !id) return { key: 'general', title: 'General', detail: 'Not about a record' };
      return {
        key: `${type}:${id || name}`,
        title: name || (type ? humanize(type) : 'Record'),
        detail: type ? humanize(type) : '',
      };
    }
    case 'type': {
      const type = text(record, 'type');
      return { key: type || 'other', title: type ? humanize(type) : 'Other', detail: '' };
    }
    case 'day':
      return { ...dayBucket(record['created_at'], now), detail: '' };
    default:
      return { key: 'all', title: 'All', detail: '' };
  }
}

/**
 * Groups in the order their newest notification arrived (the page is newest
 * first), each keeping the page's order inside.
 */
export function groupNotifications(
  rows: readonly ErpRecord[],
  grouping: NotificationGrouping,
  now: Date = new Date(),
): NotificationGroup[] {
  const groups = new Map<
    string,
    {
      title: string;
      detail: string;
      items: ErpRecord[];
      unreadIds: string[];
      unread: number;
      actors: Set<string>;
    }
  >();
  for (const record of rows) {
    const { key, title, detail } = keyOf(record, grouping, now);
    let group = groups.get(key);
    if (!group) {
      group = { title, detail, items: [], unreadIds: [], unread: 0, actors: new Set() };
      groups.set(key, group);
    }
    group.items.push(record);
    const actor = text(record, 'actor_name');
    if (actor) group.actors.add(actor);
    if (record['is_read'] !== true) {
      group.unread++;
      if (typeof record.id === 'string' && record.id) group.unreadIds.push(record.id);
    }
  }
  return [...groups.entries()].map(([key, g]) => {
    const actors = [...g.actors];
    const from =
      grouping === 'record' && actors.length > 0
        ? actors.length === 1
          ? `from ${actors[0]}`
          : `from ${actors[0]} and ${actors.length - 1} more`
        : '';
    return {
      key,
      title: g.title,
      detail: [g.detail, from].filter(Boolean).join(' · '),
      items: g.items,
      unread: g.unread,
      unreadIds: g.unreadIds,
    };
  });
}
