import { dayMediumLabel, dayShortLabel, isIsoDay, isoDayOf } from '@erp/kit/days';
import { formatPercent } from '@erp/kit/format';
import { text } from './documents';

/** A 0–1 share as a whole percentage in the viewer's locale, or a dash when there is none. */
export function percent(value: number | null): string {
  return value === null ? '—' : formatPercent(value * 100, 0);
}

/** The UTC calendar day of a date or timestamp as `YYYY-MM-DD`; empty when unreadable. */
export function utcDay(value: unknown): string {
  const raw = text(value);
  if (raw.length <= 10) return isIsoDay(raw) ? raw : '';
  const date = new Date(raw);
  return Number.isNaN(date.getTime()) ? '' : date.toISOString().slice(0, 10);
}

/** A date or timestamp as "Nov 30"; empty when it is missing or unreadable. */
export function shortDay(value: unknown): string {
  return dayShortLabel(utcDay(value));
}

/**
 * The `YYYY-MM-DD` a date or timestamp starts with, ignoring any time or
 * offset; a UTC midnight is a date stored as a timestamp, so it is that UTC
 * day whatever offset the server wrote it in.
 */
function calendarDay(value: unknown): string {
  const raw = text(value);
  const at = Date.parse(raw);
  if (raw.length > 10 && at % 86_400_000 === 0) return new Date(at).toISOString().slice(0, 10);
  return isoDayOf(raw) ?? '';
}

/** The calendar day of a date or timestamp as "Nov 30"; empty when unreadable. */
export function shortCalendarDay(value: unknown): string {
  return dayShortLabel(calendarDay(value));
}

/** The calendar day of a date or timestamp as "Nov 30, 2026"; empty when unreadable. */
export function mediumDay(value: unknown): string {
  return dayMediumLabel(calendarDay(value));
}

/** Payment terms as the customer reads them: `net_30` is "Net 30"; free text is kept. */
export function paymentTermsLabel(value: unknown): string {
  const raw = text(value);
  if (raw === 'immediate') return 'Due on receipt';
  const net = /^net_(\d+)$/.exec(raw);
  return net ? `Net ${net[1]}` : raw;
}

/**
 * A noun with its indefinite article, for sentences such as "Open an invoice";
 * `start` capitalises the article for the start of a sentence.
 */
export function withArticle(noun: string, start = false): string {
  const article = /^[aeiou]/i.test(noun) ? 'an' : 'a';
  return `${start ? article.replace('a', 'A') : article} ${noun}`;
}

/** The message of a thrown error, or `fallback` when it has none. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
