import { dayMediumLabel, isoDayOf } from '@erp/kit/days';

/** "Nov 24, 2026" for an ISO day or timestamp; a dash without one. */
export function mediumDay(value: unknown): string {
  return dayMediumLabel(isoDayOf(value) ?? '') || '—';
}

/** The message of a failed call, or `fallback` when it has none. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
