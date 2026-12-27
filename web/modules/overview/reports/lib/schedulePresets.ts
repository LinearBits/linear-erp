import type { TemplateDefinition } from '@linearbits/shared/templates';
import {
  periodOptions,
  whenLabel,
  type Frequency,
  type ReportChoice,
  type ScheduleDraft,
} from './schedules';

/** Everything about a schedule except who gets it, which nobody can fill in for you. */
export interface SchedulePresetPayload {
  readonly name: string;
  readonly report: string;
  readonly period: string;
  readonly frequency: Frequency;
  readonly weekday: number;
  readonly monthDay: number;
  readonly time: string;
}

export type SchedulePreset = TemplateDefinition<SchedulePresetPayload>;

export const SCHEDULE_PRESET_CATEGORIES = [
  { id: 'sales', label: 'Sales and stock' },
  { id: 'money', label: 'Money owed' },
  { id: 'books', label: 'For the books' },
] as const;

type CategoryId = (typeof SCHEDULE_PRESET_CATEGORIES)[number]['id'];

type When = Partial<Pick<SchedulePresetPayload, 'frequency' | 'weekday' | 'monthDay' | 'time'>>;

const preset = (
  id: string,
  category: CategoryId,
  title: string,
  description: string,
  report: string,
  period: string,
  when: When,
): SchedulePreset => ({
  id,
  category,
  title,
  description,
  payload: {
    name: title,
    report,
    period,
    frequency: 'daily',
    weekday: 1,
    monthDay: 1,
    time: '07:00',
    ...when,
  },
});

export const SCHEDULE_PRESETS: readonly SchedulePreset[] = [
  preset(
    'yesterday-sales',
    'sales',
    'Yesterday’s sales',
    'What came in the day before, ready with the first coffee.',
    'sales',
    'yesterday',
    {},
  ),
  preset(
    'closing-sales',
    'sales',
    'Today’s sales at closing',
    'The day’s total after you lock up. Set the time to a little after you close.',
    'sales',
    'today',
    { time: '22:00' },
  ),
  preset(
    'weekly-sales',
    'sales',
    'Sales of the week',
    'The last seven full days, for a Monday meeting.',
    'sales',
    'last_7_days',
    { frequency: 'weekly', weekday: 1, time: '08:00' },
  ),
  preset(
    'monthly-sales',
    'sales',
    'Sales of the month',
    'The whole month before, on the first day of the new one.',
    'sales',
    'last_month',
    { frequency: 'monthly', monthDay: 1, time: '08:00' },
  ),
  preset(
    'low-stock',
    'sales',
    'Stock to reorder',
    'What is at or below its reorder level, before you call your suppliers.',
    'low_stock',
    'yesterday',
    { frequency: 'weekly', weekday: 1 },
  ),
  preset(
    'stock-value',
    'sales',
    'Stock value at month end',
    'What your stock is worth on the last evening of the month.',
    'inventory_valuation',
    'yesterday',
    { frequency: 'monthly', monthDay: 31, time: '21:00' },
  ),
  preset(
    'who-owes-you',
    'money',
    'Who owes you',
    'Unpaid customer invoices by age, so you know whom to call this week.',
    'ar_aging',
    'yesterday',
    { frequency: 'weekly', weekday: 1, time: '08:30' },
  ),
  preset(
    'bills-to-pay',
    'money',
    'Bills to pay',
    'What you owe each supplier, by age, before the weekly payment run.',
    'ap_aging',
    'yesterday',
    { frequency: 'weekly', weekday: 3, time: '08:30' },
  ),
  preset(
    'cash-week',
    'money',
    'Cash in and out, weekly',
    'Where the money came from and went over the last seven full days.',
    'cash_flow',
    'last_7_days',
    { frequency: 'weekly', weekday: 5, time: '16:00' },
  ),
  preset(
    'profit-month',
    'books',
    'Profit of the month',
    'Income, costs and profit for the month before, once late entries are in.',
    'profit_loss',
    'last_month',
    { frequency: 'monthly', monthDay: 5, time: '08:00' },
  ),
  preset(
    'balance-month',
    'books',
    'Balance sheet at month end',
    'What the company owned and owed at the end of the month before.',
    'balance_sheet',
    'last_month',
    { frequency: 'monthly', monthDay: 5, time: '08:15' },
  ),
  preset(
    'trial-balance-month',
    'books',
    'Trial balance for the accountant',
    'Every account’s debit and credit for the month before, to check before closing.',
    'trial_balance',
    'last_month',
    { frequency: 'monthly', monthDay: 2, time: '08:00' },
  ),
  preset(
    'ledger-month',
    'books',
    'Ledger lines for the accountant',
    'Every posting of the month before as a CSV file.',
    'transaction_report',
    'last_month',
    { frequency: 'monthly', monthDay: 2, time: '08:15' },
  ),
  preset(
    'tax-month',
    'books',
    'Tax to declare',
    'Tax on sales and purchases for the month before. Move the day to suit your filing date.',
    'tax_summary',
    'last_month',
    { frequency: 'monthly', monthDay: 3, time: '08:00' },
  ),
];

/** The presets whose report this person may send. */
export function presetsFor<T extends SchedulePreset>(
  presets: readonly T[],
  reports: readonly ReportChoice[],
): readonly T[] {
  return presets.filter((item) => reports.some((report) => report.id === item.payload.report));
}

/** `base` filled in from a template. Who gets it, the time zone and the id stay. */
export function draftFromPreset(
  payload: SchedulePresetPayload,
  base: ScheduleDraft,
  reports: readonly ReportChoice[],
): ScheduleDraft {
  const options = periodOptions(reports.find((report) => report.id === payload.report)?.days);
  const fits = options.length === 0 || options.some((option) => option.value === payload.period);
  const { name, report, frequency, weekday, monthDay, time } = payload;
  return {
    ...base,
    name,
    report,
    period: fits ? payload.period : 'yesterday',
    frequency,
    weekday,
    monthDay,
    time,
  };
}

export function presetFromDraft(draft: ScheduleDraft): SchedulePresetPayload {
  const { name, report, period, frequency, weekday, monthDay, time } = draft;
  return { name: name.trim(), report, period, frequency, weekday, monthDay, time };
}

export function presetWhen(payload: SchedulePresetPayload): string {
  const { frequency, weekday, monthDay, time } = payload;
  return whenLabel({ frequency, weekday, month_day: monthDay, time });
}
