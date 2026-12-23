import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { addDays, monthEnd } from '@erp/kit/days';
import { text } from './documents';
import { mediumDay, utcDay } from './format';

export const RECURRING_FREQUENCIES: readonly ErpFieldOption[] = [
  { value: 'weekly', label: 'Every week' },
  { value: 'monthly', label: 'Every month' },
  { value: 'quarterly', label: 'Every 3 months' },
  { value: 'yearly', label: 'Every year' },
];

export const RECURRING_STATUSES: readonly ErpFieldOption[] = [
  { value: 'active', label: 'Active', tone: 'good' },
  { value: 'paused', label: 'Paused', tone: 'warn' },
  { value: 'ended', label: 'Ended', tone: 'neutral' },
];

/** The same day a month later; the last day of a month stays the last. */
function addMonth(day: string): string {
  const next = addDays(monthEnd(day), 1);
  const wanted = `${next.slice(0, 8)}${day.slice(8)}`;
  const last = monthEnd(next);
  return day === monthEnd(day) || wanted > last ? last : wanted;
}

/** A month after the invoice's date, or the first such day still to come. */
export function firstRepeatDay(invoice: ErpRecord, today: string): string {
  let day = utcDay(invoice['invoice_date']) || today;
  do day = addMonth(day);
  while (day <= today);
  return day;
}

/** Where an invoice's schedule stands, in a sentence. */
export function scheduleText(schedule: ErpRecord): string {
  const often = RECURRING_FREQUENCIES.find((f) => f.value === schedule['frequency'])?.label;
  const next = mediumDay(schedule['next_date']);
  if (schedule['status'] === 'paused') return 'Repeats, but is paused.';
  return `Repeats ${(often ?? 'on a schedule').toLowerCase()}${next ? `, next on ${next}` : ''}.`;
}

/** Why the invoice that is due was not made; blank when nothing is wrong. */
export function scheduleProblem(schedule: ErpRecord): string {
  return schedule['status'] === 'active' ? text(schedule['problem']) : '';
}
