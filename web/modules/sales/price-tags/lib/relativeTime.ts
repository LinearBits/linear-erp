import { formatDate } from '@erp/kit/format';

const SECOND = 1_000;
const MINUTE = 60 * SECOND;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

function toMillis(value: Date | number): number {
  return typeof value === 'number' ? value : value.getTime();
}

/** "just now", "5 minutes ago", "yesterday", "last week", then "on Aug 7" in the viewer's locale. */
export function relativeTime(iso: string, now: Date | number = Date.now()): string {
  const then = Date.parse(iso);
  if (!Number.isFinite(then)) return '';
  const nowMs = toMillis(now);
  const diff = nowMs - then;
  if (diff < 45 * SECOND) return 'just now';
  if (diff < 90 * SECOND) return 'a minute ago';
  if (diff < 45 * MINUTE) return `${Math.round(diff / MINUTE)} minutes ago`;
  if (diff < 90 * MINUTE) return 'an hour ago';
  if (diff < 22 * HOUR) return `${Math.round(diff / HOUR)} hours ago`;
  if (diff < 2 * DAY) return 'yesterday';
  if (diff < 7 * DAY) return `${Math.floor(diff / DAY)} days ago`;
  if (diff < 14 * DAY) return 'last week';
  if (diff < 30 * DAY) return `${Math.floor(diff / (7 * DAY))} weeks ago`;
  const date = new Date(then);
  const sameYear = date.getFullYear() === new Date(nowMs).getFullYear();
  return `on ${formatDate(date, { year: !sameYear })}`;
}
