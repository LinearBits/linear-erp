/**
 * Report periods as `YYYY-MM-DD` calendar days. The ledger dates postings by
 * the company's calendar day, so the arithmetic is done in UTC on day strings
 * and never shifts a day in a timezone west of Greenwich.
 */
import { addDays, dayRangeLabel, isIsoDay } from '@erp/kit/days';
import { monthLabel } from '@erp/kit/format';

export function companyDay(timeZone: string | undefined, now = new Date()): string {
  if (!timeZone) return now.toISOString().slice(0, 10);
  try {
    const parts = new Intl.DateTimeFormat('en', {
      timeZone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).formatToParts(now);
    const part = (type: Intl.DateTimeFormatPartTypes) =>
      parts.find((part) => part.type === type)?.value;
    return `${part('year')}-${part('month')}-${part('day')}`;
  } catch {
    return now.toISOString().slice(0, 10);
  }
}

export interface DayRange {
  readonly from: string;
  readonly to: string;
}

export type PeriodPreset =
  | 'this-month'
  | 'last-month'
  | 'this-quarter'
  | 'last-quarter'
  | 'ytd'
  | 'last-year';

export const PERIOD_PRESETS: readonly { readonly value: PeriodPreset; readonly label: string }[] = [
  { value: 'this-month', label: 'This month' },
  { value: 'last-month', label: 'Last month' },
  { value: 'this-quarter', label: 'This quarter' },
  { value: 'last-quarter', label: 'Last quarter' },
  { value: 'ytd', label: 'Year to date' },
  { value: 'last-year', label: 'Last year' },
];

/** What a statement is compared with: the period just before, the same dates a year earlier, or nothing. */
export type CompareMode = 'previous' | 'year' | 'off';

export const COMPARE_MODES: readonly { readonly value: CompareMode; readonly label: string }[] = [
  { value: 'previous', label: 'Previous period' },
  { value: 'year', label: 'Last year' },
  { value: 'off', label: 'No comparison' },
];

export function isCompareMode(value: unknown): value is CompareMode {
  return COMPARE_MODES.some((m) => m.value === value);
}

function split(day: string): { readonly y: number; readonly m: number; readonly d: number } {
  const [y = 1970, m = 1, d = 1] = day.split('-').map(Number);
  return { y, m, d };
}

/** The day `y-m-d`; months past December (or before January) roll into the next (previous) year. */
function dayOf(y: number, m: number, d: number): string {
  return new Date(Date.UTC(y, m - 1, d)).toISOString().slice(0, 10);
}

function daysInMonth(y: number, m: number): number {
  return new Date(Date.UTC(y, m, 0)).getUTCDate();
}

export function monthStart(day: string): string {
  const { y, m } = split(day);
  return dayOf(y, m, 1);
}

function monthEnd(day: string): string {
  const { y, m } = split(day);
  return dayOf(y, m, daysInMonth(y, m));
}

/** `day` moved by whole months; the 31st becomes the last day of a shorter month. */
export function addMonths(day: string, months: number): string {
  const { y, m, d } = split(day);
  const first = split(dayOf(y, m + months, 1));
  return dayOf(first.y, first.m, Math.min(d, daysInMonth(first.y, first.m)));
}

export function quarterStart(day: string): string {
  const { y, m } = split(day);
  return dayOf(y, Math.floor((m - 1) / 3) * 3 + 1, 1);
}

export function yearStart(day: string): string {
  return dayOf(split(day).y, 1, 1);
}

export function presetRange(preset: PeriodPreset, today: string): DayRange {
  switch (preset) {
    case 'this-month':
      return { from: monthStart(today), to: today };
    case 'last-month': {
      const start = addMonths(monthStart(today), -1);
      return { from: start, to: monthEnd(start) };
    }
    case 'this-quarter':
      return { from: quarterStart(today), to: today };
    case 'last-quarter': {
      const start = addMonths(quarterStart(today), -3);
      return { from: start, to: addDays(quarterStart(today), -1) };
    }
    case 'ytd':
      return { from: yearStart(today), to: today };
    case 'last-year': {
      const { y } = split(today);
      return { from: dayOf(y - 1, 1, 1), to: dayOf(y - 1, 12, 31) };
    }
  }
}

/** The preset a range matches as of `today`, if any. */
export function presetOf(range: DayRange, today: string): PeriodPreset | null {
  return (
    PERIOD_PRESETS.find((p) => {
      const r = presetRange(p.value, today);
      return r.from === range.from && r.to === range.to;
    })?.value ?? null
  );
}

/** Whole calendar months a range spans (1st of a month to the end of a month), else null. */
export function wholeMonths(range: DayRange): number | null {
  if (range.from !== monthStart(range.from) || range.to !== monthEnd(range.to)) return null;
  const a = split(range.from);
  const b = split(range.to);
  const months = (b.y - a.y) * 12 + (b.m - a.m) + 1;
  return months > 0 ? months : null;
}

/**
 * Months a period-to-date range (month, quarter, or year to date) moves back
 * to its previous period, or null for any other range.
 */
function toDateShift(range: DayRange): number | null {
  if (range.from !== monthStart(range.from)) return null;
  if (monthStart(range.to) === range.from) return 1;
  if (range.from === quarterStart(range.from) && quarterStart(range.to) === range.from) return 3;
  if (range.from === yearStart(range.from) && yearStart(range.to) === range.from) return 12;
  return null;
}

/**
 * The range a statement is compared with. "previous" is the stretch just
 * before of the same length: whole months compare with the months before,
 * month, quarter, or year to date with the same days of the period before,
 * any other range with as many days before it. "year" is the same dates a
 * year earlier.
 */
export function comparisonRange(range: DayRange, mode: CompareMode): DayRange | null {
  if (mode === 'off' || !isIsoDay(range.from) || !isIsoDay(range.to) || range.to < range.from) {
    return null;
  }
  if (mode === 'year') return { from: addMonths(range.from, -12), to: addMonths(range.to, -12) };
  const months = wholeMonths(range);
  if (months !== null) {
    const from = addMonths(range.from, -months);
    return { from, to: addDays(range.from, -1) };
  }
  const shift = toDateShift(range);
  if (shift !== null) {
    return { from: addMonths(range.from, -shift), to: addMonths(range.to, -shift) };
  }
  const length = Math.round((Date.parse(range.to) - Date.parse(range.from)) / 86_400_000) + 1;
  return { from: addDays(range.from, -length), to: addDays(range.from, -1) };
}

/** Why a picked range cannot be reported, or null when it can. */
export function rangeProblem(range: DayRange): string | null {
  if (!isIsoDay(range.from) || !isIsoDay(range.to)) return 'Pick both dates.';
  if (range.from > range.to) return 'The start is after the end.';
  return null;
}

/** A balance sheet date and what it is compared with. */
export type AsOfPreset = 'today' | 'month-end' | 'quarter-end' | 'year-end';

export const AS_OF_PRESETS: readonly { readonly value: AsOfPreset; readonly label: string }[] = [
  { value: 'today', label: 'Today' },
  { value: 'month-end', label: 'Last month end' },
  { value: 'quarter-end', label: 'Last quarter end' },
  { value: 'year-end', label: 'Last year end' },
];

export function asOfPresetDay(preset: AsOfPreset, today: string): string {
  switch (preset) {
    case 'today':
      return today;
    case 'month-end':
      return addDays(monthStart(today), -1);
    case 'quarter-end':
      return addDays(quarterStart(today), -1);
    case 'year-end':
      return addDays(yearStart(today), -1);
  }
}

/** The day a balance sheet as of `day` is compared with: a month-end a month back, else the same day. */
export function comparisonDay(day: string, mode: CompareMode): string | null {
  if (mode === 'off' || !isIsoDay(day)) return null;
  if (mode === 'year') return addMonths(day, -12);
  return day === monthEnd(day) ? monthEnd(addMonths(monthStart(day), -1)) : addMonths(day, -1);
}

export type TrendSpan = '6m' | '12m' | '4q';

export const TREND_SPANS: readonly { readonly value: TrendSpan; readonly label: string }[] = [
  { value: '6m', label: '6 months' },
  { value: '12m', label: '12 months' },
  { value: '4q', label: '4 quarters' },
];

export interface PeriodWindow extends DayRange {
  /** The window's first day: a stable key. */
  readonly key: string;
  readonly label: string;
}

/**
 * Consecutive calendar months or quarters ending with the one `today` is in
 * (that one only up to today), oldest first.
 */
export function trendWindows(span: TrendSpan, today: string): PeriodWindow[] {
  const quarters = span === '4q';
  const count = span === '6m' ? 6 : span === '12m' ? 12 : 4;
  const step = quarters ? 3 : 1;
  const current = quarters ? quarterStart(today) : monthStart(today);
  const windows: PeriodWindow[] = [];
  for (let i = count - 1; i >= 0; i -= 1) {
    const from = addMonths(current, -i * step);
    const end = addDays(addMonths(from, step), -1);
    const to = end > today ? today : end;
    const label = quarters
      ? `Q${Math.floor((split(from).m - 1) / 3) + 1} ’${String(split(from).y).slice(2)}`
      : monthLabel(from, split(from).m === 1 || i === count - 1 ? 'axisYear' : 'axis');
    windows.push({ key: from, from, to, label });
  }
  return windows;
}

/** "Nov 1 – Nov 28, 2026" for a report window; across years, each end names its own. */
export function rangeTitle(from: string, to: string): string {
  if (from.slice(0, 4) !== to.slice(0, 4)) return dayRangeLabel(from, to, { year: true });
  const label = dayRangeLabel(from, to);
  return label ? `${label}, ${to.slice(0, 4)}` : '';
}
