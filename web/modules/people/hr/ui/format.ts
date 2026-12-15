import { dayMediumLabel, isoDayOf } from '@erp/kit/days';
import { formatTime } from '@erp/kit/format';

/** A stored day ("2026-11-03" or a timestamp) as a medium date, or a dash. */
export function dayText(value: unknown): string {
  const day = isoDayOf(value);
  return day ? dayMediumLabel(day) : '—';
}

/** A timestamp's local clock time, or a dash. */
export function timeText(value: string | null): string {
  return formatTime(value) || '—';
}
