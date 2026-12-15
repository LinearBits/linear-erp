import { isIsoDay } from '@erp/kit/days';
import { humanize } from '@erp/kit/entity';
import { formatDate, formatDateTime as kitDateTime } from '@erp/kit/format';

/** Small formatters the access screens share: dates, hosts, devices and errors. */

function parse(value: string | null | undefined): Date | null {
  if (!value) return null;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

/**
 * A stored timestamp as the viewer's local day ("Mar 12, 2026"); a calendar day
 * (`YYYY-MM-DD`) keeps its day. `empty` when missing or unreadable.
 */
export function formatDay(value: string | null | undefined, empty = '—'): string {
  return formatDate(value) || empty;
}

/** A stored timestamp with its time of day; `seconds` adds the seconds. */
export function formatDateTime(
  value: string | null | undefined,
  { seconds = false, empty = '—' }: { readonly seconds?: boolean; readonly empty?: string } = {},
): string {
  return kitDateTime(value, { seconds }) || empty;
}

/** `YYYY-MM-DD` of a stored timestamp in local time, for a date input. */
export function dayOf(value: string | null | undefined): string {
  if (isIsoDay(value)) return value;
  const date = parse(value);
  if (!date) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

/** The last second of a picked day (`YYYY-MM-DD`), local time, as an ISO timestamp. */
export function endOfDay(day: string): string {
  return new Date(`${day}T23:59:59`).toISOString();
}

/** The host of an address ("hooks.example.com"), or the address itself when it is not a URL. */
export function hostOf(url: string): string {
  try {
    return new URL(url).host || url;
  } catch {
    return url;
  }
}

/** The message of a thrown error, or `fallback` when it has none. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

interface DeviceParts {
  readonly browser?: string | undefined;
  readonly os?: string | undefined;
  readonly device_type?: string | undefined;
}

/** "Chrome · macOS · Desktop" for a signed-in session. */
export function deviceLabel(row: DeviceParts): string {
  const parts = [row.browser, row.os, row.device_type ? humanize(row.device_type) : undefined];
  return parts.filter((p): p is string => !!p && p.trim() !== '').join(' · ') || 'Unknown device';
}
