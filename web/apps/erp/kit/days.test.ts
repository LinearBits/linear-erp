import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  dayOfMonthLabel,
  dayRangeLabel,
  dayShortLabel,
  dayWeekdayLabel,
  daysBetween,
  isIsoDay,
  isoDayOf,
  fieldDayOf,
  localDayOf,
  localDayStart,
  localHourOf,
  localIsoDay,
  monthEnd,
  monthStart,
  setCompanyTimeZone,
  weekStartOf,
  dayOfInstant,
} from './days';

describe('local days', () => {
  it("starts a day at the viewer's midnight and puts a late timestamp on the viewer's day", () => {
    expect(localDayStart('2026-03-10')).toBe(new Date(2026, 2, 10).toISOString());
    expect(localDayOf(new Date(2026, 2, 10, 23, 30).toISOString())).toBe('2026-03-10');
    expect(localDayOf(new Date(2026, 2, 10, 0, 15).toISOString())).toBe('2026-03-10');
  });

  it('keeps a bare calendar day as written and refuses what is not a date', () => {
    expect(localDayOf('2026-03-10')).toBe('2026-03-10');
    expect(localDayOf('not a date')).toBeNull();
    expect(localDayOf(5)).toBeNull();
  });
});

describe('company days', () => {
  afterEach(() => setCompanyTimeZone(undefined));

  it("keeps today and a day's bounds on the company's time zone", () => {
    setCompanyTimeZone('Asia/Tokyo');
    expect(localIsoDay(new Date('2026-03-10T16:30:00Z'))).toBe('2026-03-11');
    expect(localDayOf('2026-03-10T16:30:00Z')).toBe('2026-03-11');
    expect(localDayOf('2026-03-10T14:59:59Z')).toBe('2026-03-10');
    expect(localDayOf('2026-03-10')).toBe('2026-03-10');
    expect(localDayStart('2026-03-11')).toBe('2026-03-10T15:00:00.000Z');
  });

  it('reads a date field as the server does: a written day stays, an instant is the company day', () => {
    setCompanyTimeZone('Africa/Cairo');
    expect(fieldDayOf('2026-12-22')).toBe('2026-12-22');
    expect(fieldDayOf('2026-12-22T00:00:00Z')).toBe('2026-12-22');
    expect(fieldDayOf('2026-12-22T02:00:00+02:00')).toBe('2026-12-22');
    expect(fieldDayOf('2026-12-21T22:00:00Z')).toBe('2026-12-22');
    expect(fieldDayOf('2026-12-22T23:13:06Z')).toBe('2026-12-23');
    setCompanyTimeZone('America/Chicago');
    expect(fieldDayOf('2026-12-22T00:00:00Z')).toBe('2026-12-22');
    expect(fieldDayOf('2026-12-22T06:00:00Z')).toBe('2026-12-22');
    expect(fieldDayOf('2026-02-30T00:00:00Z')).toBeNull();
    expect(fieldDayOf(5)).toBeNull();
  });

  it('starts a day at the zone midnight on both sides of a clock change', () => {
    setCompanyTimeZone('America/New_York');
    expect(localDayStart('2026-03-08')).toBe('2026-03-08T05:00:00.000Z');
    expect(localDayStart('2026-03-09')).toBe('2026-03-09T04:00:00.000Z');
    expect(localDayStart('2026-11-01')).toBe('2026-11-01T04:00:00.000Z');
    expect(localDayStart('2026-11-02')).toBe('2026-11-02T05:00:00.000Z');
  });

  it.each([
    ['America/Havana', '2026-03-08', '2026-03-08T05:00:00.000Z'],
    ['America/Santiago', '2026-09-06', '2026-09-06T04:00:00.000Z'],
    ['Atlantic/Azores', '2026-03-29', '2026-03-29T01:00:00.000Z'],
    ['Asia/Beirut', '2026-03-29', '2026-03-28T22:00:00.000Z'],
    ['Africa/Cairo', '2026-04-24', '2026-04-23T22:00:00.000Z'],
    ['Asia/Gaza', '2026-03-28', '2026-03-27T22:00:00.000Z'],
    ['America/Nuuk', '2026-03-29', '2026-03-29T01:00:00.000Z'],
    ['Asia/Kathmandu', '2026-03-10', '2026-03-09T18:15:00.000Z'],
    ['Australia/Lord_Howe', '2026-04-05', '2026-04-04T13:00:00.000Z'],
    ['Pacific/Chatham', '2026-09-27', '2026-09-26T11:15:00.000Z'],
    ['America/St_Johns', '2026-03-08', '2026-03-08T03:30:00.000Z'],
    ['America/Santiago', '2026-04-05', '2026-04-05T04:00:00.000Z'],
    ['Pacific/Kiritimati', '2026-03-10', '2026-03-09T10:00:00.000Z'],
    ['Pacific/Pago_Pago', '2026-03-10', '2026-03-10T11:00:00.000Z'],
    ['UTC', '2026-03-29', '2026-03-29T00:00:00.000Z'],
  ])('starts %s %s at its first instant, even where midnight is skipped', (zone, day, start) => {
    setCompanyTimeZone(zone);
    expect(localDayStart(day)).toBe(start);
    expect(localIsoDay(new Date(start))).toBe(day);
    expect(localIsoDay(new Date(Date.parse(start) - 1))).not.toBe(day);
  });

  it.each([
    ['Pacific/Pago_Pago', '2026-11-30'],
    ['Pacific/Kiritimati', '2026-12-01'],
  ])("reads today on the company's calendar in %s", (zone, today) => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-01T05:00:00Z'));
    setCompanyTimeZone(zone);
    expect(localIsoDay()).toBe(today);
    vi.useRealTimers();
  });

  it('names the hour an instant falls in and when that hour began', () => {
    setCompanyTimeZone('Asia/Kathmandu');
    const { hour, start } = localHourOf(new Date('2026-03-10T16:30:45.500Z'));
    expect(hour).toBe(22);
    expect(start.toISOString()).toBe('2026-03-10T16:15:00.000Z');
    setCompanyTimeZone(undefined);
    const local = new Date(2026, 2, 10, 9, 40, 12);
    expect(localHourOf(local)).toEqual({ hour: 9, start: new Date(2026, 2, 10, 9) });
  });

  it("falls back to the browser's zone for none or an unknown one", () => {
    setCompanyTimeZone('Mars/Olympus_Mons');
    expect(localDayStart('2026-03-10')).toBe(new Date(2026, 2, 10).toISOString());
    expect(localIsoDay(new Date(2026, 2, 10, 23, 30))).toBe('2026-03-10');
  });
});

describe('day arithmetic on strings', () => {
  it('finds the month and the week a day is in without a clock', () => {
    expect(monthStart('2026-12-07')).toBe('2026-12-01');
    expect(monthEnd('2026-12-07')).toBe('2026-12-31');
    expect(monthEnd('2028-02-10')).toBe('2028-02-29');
    // 2026-12-07 is a Monday.
    expect(weekStartOf('2026-12-07')).toBe('2026-12-06');
    expect(weekStartOf('2026-12-06')).toBe('2026-12-06');
    expect(weekStartOf('2027-01-01')).toBe('2026-12-27');
  });
});

describe('isIsoDay', () => {
  it('accepts real calendar days only, not ones Date rolls into the next month', () => {
    expect(isIsoDay('2026-02-28')).toBe(true);
    expect(isIsoDay('2028-02-29')).toBe(true);
    expect(isIsoDay('2026-02-29')).toBe(false);
    expect(isIsoDay('2026-02-30')).toBe(false);
    expect(isIsoDay('2026-02-31')).toBe(false);
    expect(isIsoDay('2026-04-31')).toBe(false);
    expect(isIsoDay('2026-13-01')).toBe(false);
    expect(isIsoDay('2026-2-01')).toBe(false);
    expect(isIsoDay(20260201)).toBe(false);
  });

  it('keeps impossible days out of the helpers built on it', () => {
    expect(isoDayOf('2026-02-31T09:00:00Z')).toBeNull();
    expect(isoDayOf('2026-02-27T09:00:00Z')).toBe('2026-02-27');
    expect(daysBetween('2026-02-30', '2026-03-02')).toEqual([]);
    expect(daysBetween('2026-02-27', '2026-03-01')).toEqual([
      '2026-02-27',
      '2026-02-28',
      '2026-03-01',
    ]);
  });
});

const utc = (options: Intl.DateTimeFormatOptions) =>
  new Intl.DateTimeFormat(undefined, { ...options, timeZone: 'UTC' });
const at = (day: string) => new Date(`${day}T00:00:00Z`);

describe('one-day labels', () => {
  it('gives the day without its year', () => {
    expect(dayShortLabel('2026-11-30')).toBe(
      utc({ month: 'short', day: 'numeric' }).format(at('2026-11-30')),
    );
    expect(dayShortLabel('2026-11-30')).toBe(dayRangeLabel('2026-11-30', '2026-11-30'));
    expect(dayShortLabel('2026-02-30')).toBe('');
  });

  it('gives the weekday and day of the month for a week grid', () => {
    expect(dayWeekdayLabel('2026-11-22')).toBe(
      utc({ weekday: 'short', day: 'numeric' }).format(at('2026-11-22')),
    );
    expect(dayWeekdayLabel('soon')).toBe('');
  });

  it('gives the day of the month in the viewer’s digits, on the calendar day', () => {
    expect(dayOfMonthLabel('2026-12-01')).toBe(utc({ day: 'numeric' }).format(at('2026-12-01')));
    expect(dayOfMonthLabel('2026-12-31')).toBe(utc({ day: 'numeric' }).format(at('2026-12-31')));
    expect(dayOfMonthLabel('2026-02-30')).toBe('');
    expect(dayOfMonthLabel('soon')).toBe('');
  });
});

describe('dayRangeLabel years', () => {
  afterEach(() => vi.useRealTimers());
  const withYear = utc({ year: 'numeric', month: 'short', day: 'numeric' });

  it('keeps today’s yearless label by default', () => {
    const short = utc({ month: 'short', day: 'numeric' });
    expect(dayRangeLabel('2026-11-01', '2026-11-28')).toBe(
      `${short.format(at('2026-11-01'))} – ${short.format(at('2026-11-28'))}`,
    );
  });

  it('names the year on request', () => {
    expect(dayRangeLabel('2026-01-01', '2026-01-31', { year: true })).toBe(
      withYear.formatRange(at('2026-01-01'), at('2026-01-31')),
    );
    expect(dayRangeLabel('2025-12-01', '2026-01-31', { year: true })).toBe(
      withYear.formatRange(at('2025-12-01'), at('2026-01-31')),
    );
    expect(dayRangeLabel('2026-03-01', '2026-03-01', { year: true })).toBe(
      withYear.format(at('2026-03-01')),
    );
    expect(dayRangeLabel('2026-02-01', '2026-01-01', { year: true })).toBe(
      `${withYear.format(at('2026-02-01'))} – ${withYear.format(at('2026-01-01'))}`,
    );
    expect(dayRangeLabel('2026-02-30', '2026-03-01', { year: true })).toBe('');
  });

  it('names the year only outside the current year with auto', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 5, 15));
    expect(dayRangeLabel('2026-01-01', '2026-01-31', { year: 'auto' })).toBe(
      dayRangeLabel('2026-01-01', '2026-01-31'),
    );
    expect(dayRangeLabel('2026-12-01', '2027-01-31', { year: 'auto' })).toBe(
      withYear.formatRange(at('2026-12-01'), at('2027-01-31')),
    );
    expect(dayRangeLabel('2025-03-01', '2025-03-31', { year: 'auto' })).toBe(
      withYear.formatRange(at('2025-03-01'), at('2025-03-31')),
    );
  });
});

it('names the day a timestamp falls on where the company is, not where the server is', () => {
  setCompanyTimeZone('Africa/Cairo');
  expect(dayOfInstant('2026-12-22T20:43:54.124975-06:00')).toBe('2026-12-23');
  expect(dayOfInstant('2026-12-22T22:30:00Z')).toBe('2026-12-23');
  expect(dayOfInstant('2026-12-22')).toBe('2026-12-22');
  expect(dayOfInstant('soon')).toBeNull();
  expect(dayOfInstant(undefined)).toBeNull();
  setCompanyTimeZone(undefined);
});
