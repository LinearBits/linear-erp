import type { ErpRecord } from '@erp/kit/entity';
import { countOf, monthLabel } from '@erp/kit/format';

const MONTH = /^\d{4}-\d{2}$/;

/** Whether `value` is a `YYYY-MM` month. */
export function isMonth(value: string): boolean {
  return MONTH.test(value);
}

/** A record's text field, or '' when it is missing or not text. */
export function fieldText(record: ErpRecord | undefined, key: string): string {
  const value = record?.[key];
  return typeof value === 'string' ? value : '';
}

/** The `YYYY-MM` a depreciation entry is for: its period label, else its entry date's month. */
export function entryMonth(entry: ErpRecord | undefined): string {
  return fieldText(entry, 'period_label') || fieldText(entry, 'entry_date').slice(0, 7);
}

/**
 * What the run panel knows before a run: the active schedules and the latest
 * month posted, each left out while it is not known (`null`), as a sentence
 * ("2 active schedules · last posted Mar 2026."), or '' when neither is known.
 */
export function runSummary(activeSchedules: number | null, lastPosted: string | null): string {
  const posted =
    lastPosted === null
      ? ''
      : lastPosted
        ? `last posted ${monthLabel(lastPosted) || lastPosted}`
        : 'nothing posted yet';
  const facts = [
    activeSchedules === null ? '' : countOf(activeSchedules, 'active schedule'),
    posted,
  ]
    .filter(Boolean)
    .join(' · ');
  return facts ? `${facts.charAt(0).toUpperCase()}${facts.slice(1)}.` : '';
}

/**
 * The toast after a period-end run: the months posted, and how many schedules
 * the server could not post, which turns it into a warning (or an error when
 * nothing posted).
 */
export function runOutcome(
  posted: number,
  failed: number,
): { readonly message: string; readonly tone: 'success' | 'warn' | 'error' } {
  const months = `${countOf(posted, 'month')} of depreciation`;
  if (failed === 0) {
    return posted > 0
      ? { message: `Posted ${months}`, tone: 'success' }
      : { message: 'Nothing was due: depreciation is up to date', tone: 'success' };
  }
  const refused = `${countOf(failed, 'schedule')} could not post`;
  return posted > 0
    ? { message: `Posted ${months}; ${refused}`, tone: 'warn' }
    : { message: `Depreciation did not post: ${refused}`, tone: 'error' };
}
