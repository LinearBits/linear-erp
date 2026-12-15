import { dayRangeLabel, isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatDate } from '@erp/kit/format';

/** The first of `values` that holds a day, as `YYYY-MM-DD`; null when none does. */
export function firstDay(...values: readonly unknown[]): string | null {
  for (const value of values) {
    const iso = isoDayOf(value);
    if (iso) return iso;
  }
  return null;
}

/** The first of `values` that holds a day, as "Nov 18, 2026"; '—' when none does. */
export function dayLabel(...values: readonly unknown[]): string {
  const day = firstDay(...values);
  return day ? formatDate(day) : '—';
}

/** A record's `period_start`–`period_end` as one label; '—' without both. */
export function periodLabel(record: ErpRecord): string {
  const from = isoDayOf(record['period_start']);
  const to = isoDayOf(record['period_end']);
  return from && to ? dayRangeLabel(from, to) : '—';
}
