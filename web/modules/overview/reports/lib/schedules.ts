import type { EntityFieldOption } from '@linearbits/sdk';
import { COMMON_TIMEZONE_OPTIONS } from '@erp/kit/formDefaults';
import { countOf } from '@erp/kit/format';

/** The report schedules (`listReportSchedules`, `saveReportSchedule`). */

export type Frequency = 'daily' | 'weekly' | 'monthly';

/** What the days mean to a report: a range, a day it is drawn up on, or nothing (the figures of the moment). */
export type ReportDays = 'span' | 'as_of' | 'now';

export interface Delivery {
  readonly to: string;
  readonly status: 'queued' | 'sent' | 'failed' | 'cancelled';
  readonly send_at: string;
  readonly sent_at?: string | null;
  readonly error?: string;
}

export interface ScheduleRun {
  readonly id: string;
  readonly due_at: string;
  readonly date_from?: string;
  readonly date_to?: string;
  readonly failed: boolean;
  readonly error?: string;
  readonly asked: boolean;
  readonly created_at: string;
  readonly deliveries: readonly Delivery[];
}

export interface Schedule {
  readonly id: string;
  readonly name: string;
  readonly report: string;
  readonly period: string;
  readonly frequency: Frequency;
  readonly weekday?: number | null;
  readonly month_day?: number | null;
  readonly time: string;
  readonly time_zone: string;
  readonly recipients: readonly string[];
  readonly active: boolean;
  readonly runs_as?: string;
  readonly next_run_at?: string | null;
  readonly last_run?: ScheduleRun | null;
}

export interface ReportChoice {
  readonly id: string;
  readonly title: string;
  readonly days: ReportDays;
}

export interface SchedulesPageData {
  readonly schedules: readonly Schedule[];
  readonly reports: readonly ReportChoice[];
  readonly time_zone: string;
  readonly email_ready: boolean;
}

interface Option {
  readonly value: string;
  readonly label: string;
}

const RANGE_OPTIONS: readonly Option[] = [
  { value: 'yesterday', label: 'The day before' },
  { value: 'today', label: 'The day it is sent' },
  { value: 'last_7_days', label: 'The last 7 full days' },
  { value: 'this_month', label: 'The month so far' },
  { value: 'last_month', label: 'The month before' },
  { value: 'this_year', label: 'The financial year so far' },
];

const DAY_OPTIONS: readonly Option[] = [
  { value: 'yesterday', label: 'The end of the day before' },
  { value: 'today', label: 'The day it is sent' },
  { value: 'last_month', label: 'The end of the month before' },
];

/** The days a schedule of `report` can cover; none when it shows the moment it is made. */
export function periodOptions(days: ReportDays | undefined): readonly Option[] {
  if (days === 'now') return [];
  return days === 'as_of' ? DAY_OPTIONS : RANGE_OPTIONS;
}

export const FREQUENCIES = [
  { value: 'daily', label: 'Every day' },
  { value: 'weekly', label: 'Every week' },
  { value: 'monthly', label: 'Every month' },
] as const satisfies readonly { value: Frequency; label: string }[];

export const WEEKDAYS: readonly { readonly value: number; readonly label: string }[] = [
  { value: 1, label: 'Monday' },
  { value: 2, label: 'Tuesday' },
  { value: 3, label: 'Wednesday' },
  { value: 4, label: 'Thursday' },
  { value: 5, label: 'Friday' },
  { value: 6, label: 'Saturday' },
  { value: 0, label: 'Sunday' },
];

export const MONTH_DAYS: readonly { readonly value: number; readonly label: string }[] = [
  ...Array.from({ length: 30 }, (_, i) => ({ value: i + 1, label: `Day ${i + 1}` })),
  { value: 31, label: 'The last day' },
];

/** The zones to choose from: the company's own first. */
export function zoneOptions(companyZone: string): readonly EntityFieldOption[] {
  const rest = COMMON_TIMEZONE_OPTIONS.filter((o) => o.value !== companyZone);
  return companyZone
    ? [{ value: companyZone, label: `${companyZone} (your company)` }, ...rest]
    : rest;
}

/** "Every Monday at 07:00". */
export function whenLabel(
  s: Pick<Schedule, 'frequency' | 'weekday' | 'month_day' | 'time'>,
): string {
  const at = `at ${s.time}`;
  if (s.frequency === 'weekly') {
    const day = WEEKDAYS.find((d) => d.value === s.weekday)?.label ?? 'week';
    return `Every ${day} ${at}`;
  }
  if (s.frequency === 'monthly')
    return s.month_day === 31
      ? `On the last day of each month ${at}`
      : `On day ${s.month_day ?? 1} of each month ${at}`;
  return `Every day ${at}`;
}

export function reportLabel(s: Schedule, reports: readonly ReportChoice[]): string {
  const report = reports.find((r) => r.id === s.report);
  if (!report) return s.report;
  const period = periodOptions(report.days).find((o) => o.value === s.period)?.label;
  return period
    ? `${report.title}: ${period.charAt(0).toLowerCase()}${period.slice(1)}`
    : report.title;
}

/** The addresses in what somebody typed: one per line, or split by commas. */
export function addressesIn(typed: string): string[] {
  const seen = new Set<string>();
  return typed
    .split(/[\s,;]+/)
    .map((part) => part.trim())
    .filter((address) => {
      const key = address.toLowerCase();
      if (!address || seen.has(key)) return false;
      seen.add(key);
      return true;
    });
}

export interface ScheduleDraft {
  readonly id: string;
  readonly isNew: boolean;
  readonly name: string;
  readonly report: string;
  readonly period: string;
  readonly frequency: Frequency;
  readonly weekday: number;
  readonly monthDay: number;
  readonly time: string;
  readonly timeZone: string;
  readonly recipients: string;
  readonly active: boolean;
}

/** A new schedule of `report` (the first one the person may read when it is not theirs to send). */
export function newDraft(
  id: string,
  report: string | null,
  page: SchedulesPageData,
  recipient = '',
): ScheduleDraft {
  const chosen = page.reports.find((r) => r.id === report) ?? page.reports[0];
  return {
    id,
    isNew: true,
    name: '',
    report: chosen?.id ?? '',
    period: 'yesterday',
    frequency: 'daily',
    weekday: 1,
    monthDay: 1,
    time: '07:00',
    timeZone: page.time_zone,
    recipients: recipient,
    active: true,
  };
}

export function draftFrom(s: Schedule): ScheduleDraft {
  return {
    id: s.id,
    isNew: false,
    name: s.name,
    report: s.report,
    period: s.period,
    frequency: s.frequency,
    weekday: s.weekday ?? 1,
    monthDay: s.month_day ?? 1,
    time: s.time,
    timeZone: s.time_zone,
    recipients: s.recipients.join('\n'),
    active: s.active,
  };
}

/** The draft with another report: days that report cannot cover give way to the day before. */
export function withReport(
  draft: ScheduleDraft,
  report: string,
  reports: readonly ReportChoice[],
): ScheduleDraft {
  const options = periodOptions(reports.find((r) => r.id === report)?.days);
  const fits = options.length === 0 || options.some((o) => o.value === draft.period);
  return { ...draft, report, period: fits ? draft.period : 'yesterday' };
}

export const MAX_RECIPIENTS = 10;

export type DraftField = 'recipients' | 'time' | 'timeZone' | 'report';

/** What stands in the way of saving; null when nothing does. */
export function draftProblem(
  draft: ScheduleDraft,
): { readonly field: DraftField; readonly error: string } | null {
  if (!draft.report) return { field: 'report', error: 'Choose a report.' };
  const addresses = addressesIn(draft.recipients);
  const wrong = addresses.find((a) => !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(a));
  if (wrong) return { field: 'recipients', error: `“${wrong}” is not an email address.` };
  if (addresses.length === 0)
    return { field: 'recipients', error: 'Add at least one email address.' };
  if (addresses.length > MAX_RECIPIENTS)
    return {
      field: 'recipients',
      error: `Send a report to at most ${MAX_RECIPIENTS} addresses.`,
    };
  if (!draft.time) return { field: 'time', error: 'Choose the time of day.' };
  if (!draft.timeZone.trim()) return { field: 'timeZone', error: 'Choose a time zone.' };
  return null;
}

/** The request `saveReportSchedule` takes. */
export function saveBody(draft: ScheduleDraft) {
  return {
    new: draft.isNew,
    id: draft.id,
    name: draft.name.trim(),
    report: draft.report,
    period: draft.period,
    frequency: draft.frequency,
    ...(draft.frequency === 'weekly' ? { weekday: draft.weekday } : {}),
    ...(draft.frequency === 'monthly' ? { month_day: draft.monthDay } : {}),
    time: draft.time,
    time_zone: draft.timeZone.trim(),
    recipients: addressesIn(draft.recipients),
    active: draft.active,
  };
}

export type RunTone = 'good' | 'bad' | 'neutral';

/** How a run went, in a few words, and why when it did not arrive. */
export function runOutcome(run: ScheduleRun): {
  readonly tone: RunTone;
  readonly label: string;
  readonly reason?: string | undefined;
} {
  if (run.failed) return { tone: 'bad', label: 'Not sent', reason: run.error };
  const total = run.deliveries.length;
  const count = (status: Delivery['status']) =>
    run.deliveries.filter((d) => d.status === status).length;
  const failed = count('failed');
  if (failed > 0)
    return {
      tone: 'bad',
      label: failed === total ? 'Not delivered' : `${failed} of ${total} not delivered`,
      reason: run.deliveries.find((d) => d.status === 'failed')?.error,
    };
  if (count('queued') > 0) return { tone: 'neutral', label: 'Sending' };
  if (count('sent') > 0)
    return { tone: 'good', label: `Sent to ${countOf(count('sent'), 'address', 'addresses')}` };
  if (total > 0) return { tone: 'neutral', label: 'Stopped before it left' };
  return { tone: 'neutral', label: 'Delivery details are no longer kept' };
}

const SENDING_SOON_MS = 2 * 60_000;

/** Whether an email of `run` is on its way, so its state is worth reading again. */
export function onItsWay(run: ScheduleRun | null | undefined, now: number): boolean {
  return (
    run?.deliveries.some(
      (d) => d.status === 'queued' && now - Date.parse(d.send_at) < SENDING_SOON_MS,
    ) === true
  );
}
