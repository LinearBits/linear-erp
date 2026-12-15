// Pure calculation helpers for the sidebar tool panels. Kept dependency-free
// and easy to reason about in isolation from React/DOM state.

import { storageKey } from '../shared/storage';

export type Bookmark = { id: string; label: string; moment: number; zone: string };
export type Countdown = {
  id: string;
  label: string;
  target: number;
  alarm: boolean;
  firedAt?: number | undefined;
};

const DAY_MS = 86400000;

/**
 * Browser storage key for one of the epoch tool's saved sections. `name` is the
 * section's backup name (`epoc-prefs`, `epoc-bookmarks` …), which backup files
 * keep, so a backup from the standalone epocTime still imports.
 */
export function epochKey(name: string): string {
  return storageKey(`epoch.${name.replace(/^epoc-/, '')}`);
}

/** A millisecond value a Date can hold: past ±8.64e15 every formatter throws. */
export function isDateMs(value: unknown): value is number {
  return typeof value === 'number' && Math.abs(value) <= 8.64e15;
}

export function makeId() {
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

// Defends against malformed localStorage/import data (hand-edited files,
// partial writes, future schema changes) crashing the render — anything
// that doesn't look like a real entry is silently dropped rather than
// reaching a `.map()` that assumes the shape is already valid.
export function sanitizeBookmarks(value: unknown): Bookmark[] {
  if (!Array.isArray(value)) return [];
  return value
    .filter((entry): entry is Bookmark => {
      const candidate = entry as Partial<Bookmark> | null;
      return (
        typeof candidate === 'object' &&
        candidate !== null &&
        typeof candidate.id === 'string' &&
        typeof candidate.label === 'string' &&
        isDateMs(candidate.moment) &&
        typeof candidate.zone === 'string'
      );
    })
    .slice(0, 40);
}

export function sanitizeCountdowns(value: unknown): Countdown[] {
  if (!Array.isArray(value)) return [];
  return value
    .filter((entry): entry is Countdown => {
      const candidate = entry as Partial<Countdown> | null;
      return (
        typeof candidate === 'object' &&
        candidate !== null &&
        typeof candidate.id === 'string' &&
        typeof candidate.label === 'string' &&
        isDateMs(candidate.target) &&
        typeof candidate.alarm === 'boolean'
      );
    })
    .slice(0, 20);
}

// Accepts epoch seconds/milliseconds (with optional leading -) or anything
// Date.parse understands (ISO strings, RFC 2822, etc.).
export function parseBatchLine(line: string): number | null {
  const text = line.trim();
  if (!text) return null;
  if (/^-?\d{1,13}$/.test(text)) {
    const numeric = Number(text);
    const ms = text.replace('-', '').length > 11 ? numeric : numeric * 1000;
    return Number.isNaN(new Date(ms).getTime()) ? null : ms;
  }
  const parsed = Date.parse(text);
  return Number.isNaN(parsed) ? null : parsed;
}

type BatchRow = { input: string; ms: number | null; iso: string | null };

/** The batch converter's rows as CSV, each pasted input quoted (inner quotes doubled). */
export function batchCsv(rows: readonly BatchRow[]): string {
  return [
    'input,iso,unix_seconds',
    ...rows.map(
      (row) =>
        `"${row.input.replace(/"/g, '""')}",${row.iso ?? ''},${row.ms !== null ? Math.floor(row.ms / 1000) : ''}`,
    ),
  ].join('\n');
}

export type DurationBreakdown = {
  years: number;
  months: number;
  days: number;
  hours: number;
  minutes: number;
  seconds: number;
  totalDays: number;
  totalHours: number;
  totalMinutes: number;
  negative: boolean;
};

// Adds `months` calendar months to `date` on the local wall clock (the age
// inputs are local times), clamping the day-of-month to the target month's
// length (so Jan 31 + 1 month lands on Feb 28/29, not overflowing into March).
function addMonthsClamped(date: Date, months: number): Date {
  const year = date.getFullYear();
  const month = date.getMonth() + months;
  const daysInTargetMonth = new Date(year, month + 1, 0).getDate();
  const day = Math.min(date.getDate(), daysInTargetMonth);
  const result = new Date(date);
  result.setFullYear(year, month, day);
  return result;
}

// Calendar-aware breakdown (like an age calculator): years/months step
// through actual calendar units (so "1 month" always means "the same day
// next month"), then days/hours/minutes/seconds are a true, always-
// non-negative elapsed-time remainder from that point — never estimated
// from a fixed day-count, which is what let month-end dates (e.g. Jan 31)
// produce a negative day count when the intervening month was February.
export function computeDuration(fromMs: number, toMs: number): DurationBreakdown {
  const negative = toMs < fromMs;
  const start = new Date(Math.min(fromMs, toMs));
  const end = new Date(Math.max(fromMs, toMs));

  let totalMonths =
    (end.getFullYear() - start.getFullYear()) * 12 + (end.getMonth() - start.getMonth());
  if (addMonthsClamped(start, totalMonths).getTime() > end.getTime()) totalMonths -= 1;
  const anchor = addMonthsClamped(start, totalMonths);

  let remainderMs = end.getTime() - anchor.getTime();
  const days = Math.floor(remainderMs / DAY_MS);
  remainderMs -= days * DAY_MS;
  const hours = Math.floor(remainderMs / 3600000);
  remainderMs -= hours * 3600000;
  const minutes = Math.floor(remainderMs / 60000);
  remainderMs -= minutes * 60000;
  const seconds = Math.floor(remainderMs / 1000);

  const years = Math.floor(totalMonths / 12);
  const months = totalMonths % 12;

  const totalMs = Math.abs(toMs - fromMs);
  return {
    years,
    months,
    days,
    hours,
    minutes,
    seconds,
    totalDays: Math.floor(totalMs / DAY_MS),
    totalHours: Math.floor(totalMs / 3600000),
    totalMinutes: Math.floor(totalMs / 60000),
    negative,
  };
}

export type BusinessDaysResult = {
  businessDays: number;
  weekendDays: number;
  holidayCount: number;
  totalDays: number;
};

// Counts weekdays in [start, end), excluding weekends and any date present in
// `holidays` (as "YYYY-MM-DD" UTC-keyed strings). Order-independent.
export function countBusinessDays(
  startMs: number,
  endMs: number,
  holidays: ReadonlySet<string>,
): BusinessDaysResult {
  const from = Math.min(startMs, endMs);
  const to = Math.max(startMs, endMs);
  let businessDays = 0;
  let weekendDays = 0;
  let holidayCount = 0;
  let totalDays = 0;
  const cursor = new Date(from);
  cursor.setUTCHours(0, 0, 0, 0);
  const endDate = new Date(to);
  endDate.setUTCHours(0, 0, 0, 0);
  while (cursor.getTime() < endDate.getTime()) {
    totalDays += 1;
    const day = cursor.getUTCDay();
    const key = cursor.toISOString().slice(0, 10);
    if (day === 0 || day === 6) weekendDays += 1;
    else if (holidays.has(key)) holidayCount += 1;
    else businessDays += 1;
    cursor.setUTCDate(cursor.getUTCDate() + 1);
  }
  return { businessDays, weekendDays, holidayCount, totalDays };
}

export type OverlapHour = { hourUtc: number; zoneHours: number[]; allInWindow: boolean };

// For each of the 24 UTC hours of the day containing `dayMoment`, reports the
// local hour-of-day in each zone and whether every zone is simultaneously
// within [workStart, workEnd) — the "good meeting time" signal.
export function computeOverlap(
  zoneIds: string[],
  dayMoment: number,
  workStart: number,
  workEnd: number,
): OverlapHour[] {
  const dayStart = new Date(dayMoment);
  dayStart.setUTCHours(0, 0, 0, 0);
  const slots: OverlapHour[] = [];
  for (let hourUtc = 0; hourUtc < 24; hourUtc += 1) {
    const instant = dayStart.getTime() + hourUtc * 3600000;
    const zoneHours = zoneIds.map((zoneId) => {
      const hourPart = new Intl.DateTimeFormat('en-US', {
        timeZone: zoneId,
        hour: 'numeric',
        hourCycle: 'h23',
      })
        .formatToParts(new Date(instant))
        .find((part) => part.type === 'hour')?.value;
      return hourPart ? Number(hourPart) : 0;
    });
    const allInWindow =
      zoneIds.length > 0 && zoneHours.every((hour) => hour >= workStart && hour < workEnd);
    slots.push({ hourUtc, zoneHours, allInWindow });
  }
  return slots;
}

// Synthesizes a short two-tone chime via WebAudio — no external asset, so it
// always loads instantly and never 404s. Returns false when audio is unavailable.
export function playChime(): boolean {
  try {
    const AudioContextClass =
      window.AudioContext ??
      (window as typeof window & { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!AudioContextClass) return false;
    const ctx = new AudioContextClass();
    const now = ctx.currentTime;
    [880, 1320].forEach((frequency, index) => {
      const oscillator = ctx.createOscillator();
      const gain = ctx.createGain();
      oscillator.type = 'sine';
      oscillator.frequency.value = frequency;
      const start = now + index * 0.16;
      gain.gain.setValueAtTime(0, start);
      gain.gain.linearRampToValueAtTime(0.2, start + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.001, start + 0.3);
      oscillator.connect(gain);
      gain.connect(ctx.destination);
      oscillator.start(start);
      oscillator.stop(start + 0.32);
    });
    window.setTimeout(() => void ctx.close(), 900);
    return true;
  } catch {
    return false;
  }
}
