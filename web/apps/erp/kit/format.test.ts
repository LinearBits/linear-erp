import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { dayShortLabel } from './days';
import {
  currencyMinorUnits,
  formatAge,
  formatChange,
  formatDate,
  formatDateTime,
  formatList,
  formatMinorUnits,
  formatMoney,
  formatMoneyTotal,
  formatPercent,
  formatTime,
  formatWeekday,
  hourLabel,
  monthLabel,
  oldestRead,
  readTimeOf,
  showingOf,
} from './format';

const INSTANT = '2026-11-18T14:05:00Z';
const local = new Date(INSTANT);

describe('date and time formatters', () => {
  it('formats an instant in the viewer zone and locale', () => {
    expect(formatDateTime(INSTANT)).toBe(
      new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(local),
    );
    expect(formatTime(INSTANT)).toBe(
      new Intl.DateTimeFormat(undefined, { timeStyle: 'short' }).format(local),
    );
    expect(formatDate(INSTANT)).toBe(
      new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(local),
    );
    expect(formatDateTime(local.getTime())).toBe(formatDateTime(local));
  });

  it('keeps a calendar day the same day and without a time', () => {
    const day = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeZone: 'UTC' }).format(
      new Date('2026-03-05T00:00:00Z'),
    );
    expect(formatDate('2026-03-05')).toBe(day);
    expect(formatDateTime('2026-03-05')).toBe(day);
    expect(formatTime('2026-03-05')).toBe('');
  });

  it('returns an empty string for anything that is not a date', () => {
    for (const value of [null, undefined, '', '  ', 'soon', Number.NaN, {}, new Date('x')]) {
      expect(formatDateTime(value)).toBe('');
      expect(formatTime(value)).toBe('');
      expect(formatDate(value)).toBe('');
    }
  });

  it('does not roll an impossible day into the next month', () => {
    for (const value of ['2026-02-30', '2026-02-30T10:00:00Z', '2026-04-31T00:00:00.000Z']) {
      expect(formatDateTime(value)).toBe('');
      expect(formatTime(value)).toBe('');
      expect(formatDate(value)).toBe('');
    }
  });
});

describe('formatList', () => {
  it('joins names for a sentence and skips blanks', () => {
    expect(formatList(['Ana', ' ', 'Bo', 'Cy'])).toBe(
      new Intl.ListFormat(undefined, { type: 'conjunction' }).format(['Ana', 'Bo', 'Cy']),
    );
    expect(formatList(['Ana', 'Bo'], 'or')).toBe(
      new Intl.ListFormat(undefined, { type: 'disjunction' }).format(['Ana', 'Bo']),
    );
    expect(formatList([])).toBe('');
  });
});

describe('showingOf', () => {
  it('says how much of a longer list is shown, and the plain count otherwise', () => {
    expect(showingOf(20, 1340, 'invoice')).toBe('Showing 20 of 1,340 invoices');
    expect(showingOf(3, 3, 'entry', 'entries')).toBe('3 entries');
    expect(showingOf(5, 1, 'member')).toBe('1 member');
  });
});

describe('date and time options', () => {
  const dtf = (options: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(undefined, options);

  it('adds seconds on request', () => {
    const at = '2026-11-18T14:05:09Z';
    expect(formatTime(at, { seconds: true })).toBe(
      dtf({ timeStyle: 'medium' }).format(new Date(at)),
    );
    expect(formatDateTime(at, { seconds: true })).toBe(
      dtf({ dateStyle: 'medium', timeStyle: 'medium' }).format(new Date(at)),
    );
    expect(formatTime(at, { seconds: false })).toBe(formatTime(at));
  });

  it('reads an instant on the clock of a given zone, or the viewer’s when the zone is unknown', () => {
    const at = '2026-11-18T23:30:00Z';
    expect(formatTime(at, { timeZone: 'Asia/Tokyo' })).toBe(
      dtf({ timeStyle: 'short', timeZone: 'Asia/Tokyo' }).format(new Date(at)),
    );
    expect(formatDateTime(at, { timeZone: 'America/Los_Angeles', seconds: true })).toBe(
      dtf({ dateStyle: 'medium', timeStyle: 'medium', timeZone: 'America/Los_Angeles' }).format(
        new Date(at),
      ),
    );
    expect(formatDate(at, { timeZone: 'Asia/Tokyo' })).toBe(
      dtf({ dateStyle: 'medium', timeZone: 'Asia/Tokyo' }).format(new Date(at)),
    );
    expect(formatTime(at, { timeZone: 'Mars/Base' })).toBe(formatTime(at));
    expect(formatTime(at, { timeZone: '' })).toBe(formatTime(at));
  });

  it('leaves the year out on request, keeping a calendar day on its day', () => {
    expect(formatDate(INSTANT, { year: false })).toBe(
      dtf({ month: 'short', day: 'numeric' }).format(local),
    );
    expect(formatDate('2026-11-30', { year: false })).toBe(dayShortLabel('2026-11-30'));
    expect(formatDate('2026-11-30', { year: true, timeZone: 'Asia/Tokyo' })).toBe(
      formatDate('2026-11-30'),
    );
    expect(formatDate('soon', { year: false })).toBe('');
  });

  it('reads on a 24-hour clock on request, in any zone', () => {
    const late = '2026-11-30T00:05:09Z';
    expect(formatTime(late, { hourCycle: 'h23', timeZone: 'UTC' })).toBe(
      dtf({ timeStyle: 'short', hourCycle: 'h23', timeZone: 'UTC' }).format(new Date(late)),
    );
    expect(formatTime(late, { hourCycle: 'h23', seconds: true })).toBe(
      dtf({ timeStyle: 'medium', hourCycle: 'h23' }).format(new Date(late)),
    );
    expect(formatDateTime(late, { hourCycle: 'h23', timeZone: 'Asia/Tokyo' })).toBe(
      dtf({
        dateStyle: 'medium',
        timeStyle: 'short',
        hourCycle: 'h23',
        timeZone: 'Asia/Tokyo',
      }).format(new Date(late)),
    );
    expect(formatTime(late, { hourCycle: undefined })).toBe(formatTime(late));
    expect(formatDateTime('2026-11-30', { hourCycle: 'h23' })).toBe(formatDate('2026-11-30'));
  });

  it('names the weekday on request, for an instant in its zone and for a calendar day', () => {
    const late = '2026-11-30T23:30:00Z';
    expect(formatDate(late, { year: false, weekday: 'short' })).toBe(
      dtf({ weekday: 'short', month: 'short', day: 'numeric' }).format(new Date(late)),
    );
    expect(formatDate(late, { year: false, weekday: 'short', timeZone: 'Asia/Tokyo' })).toBe(
      dtf({ weekday: 'short', month: 'short', day: 'numeric', timeZone: 'Asia/Tokyo' }).format(
        new Date(late),
      ),
    );
    expect(formatDate(late, { weekday: 'long', timeZone: 'UTC' })).toBe(
      dtf({
        weekday: 'long',
        month: 'short',
        day: 'numeric',
        year: 'numeric',
        timeZone: 'UTC',
      }).format(new Date(late)),
    );
    const tuesday = new Date('2026-12-01T00:00:00Z');
    expect(
      formatDate('2026-12-01', { year: false, weekday: 'short', timeZone: 'Asia/Tokyo' }),
    ).toBe(
      dtf({ weekday: 'short', month: 'short', day: 'numeric', timeZone: 'UTC' }).format(tuesday),
    );
    expect(formatDate('2026-02-30', { weekday: 'short' })).toBe('');
    expect(formatDate('soon', { weekday: 'short' })).toBe('');
  });
});

describe('formatWeekday', () => {
  it('names the weekday of a calendar day or an instant', () => {
    const utc = (options: Intl.DateTimeFormatOptions) =>
      new Intl.DateTimeFormat(undefined, { ...options, timeZone: 'UTC' });
    const monday = new Date('2026-11-23T00:00:00Z');
    expect(formatWeekday('2026-11-23')).toBe(utc({ weekday: 'long' }).format(monday));
    expect(formatWeekday('2026-11-23', 'short')).toBe(utc({ weekday: 'short' }).format(monday));
    expect(formatWeekday(INSTANT)).toBe(
      new Intl.DateTimeFormat(undefined, { weekday: 'long' }).format(local),
    );
    expect(formatWeekday('soon')).toBe('');
  });

  it('gives a narrow weekday for a calendar day, and reads an instant in a given zone', () => {
    const utc = (options: Intl.DateTimeFormatOptions) =>
      new Intl.DateTimeFormat(undefined, { ...options, timeZone: 'UTC' });
    expect(formatWeekday('2026-12-01', 'narrow')).toBe(
      utc({ weekday: 'narrow' }).format(new Date('2026-12-01T00:00:00Z')),
    );
    const late = '2026-11-30T23:30:00Z';
    expect(formatWeekday(late, 'short', { timeZone: 'Asia/Tokyo' })).toBe(
      new Intl.DateTimeFormat(undefined, { weekday: 'short', timeZone: 'Asia/Tokyo' }).format(
        new Date(late),
      ),
    );
    expect(formatWeekday('2026-12-01', 'long', { timeZone: 'Asia/Tokyo' })).toBe(
      formatWeekday('2026-12-01'),
    );
  });
});

describe('monthLabel', () => {
  const utc = (options: Intl.DateTimeFormatOptions) =>
    new Intl.DateTimeFormat(undefined, { ...options, timeZone: 'UTC' }).format(
      new Date('2026-11-01T00:00:00Z'),
    );

  it('labels a calendar month or day in three styles without shifting zone', () => {
    expect(monthLabel('2026-11')).toBe(utc({ month: 'short', year: 'numeric' }));
    expect(monthLabel('2026-11', 'long')).toBe(utc({ month: 'long', year: 'numeric' }));
    expect(monthLabel('2026-11', 'axis')).toBe(utc({ month: 'short' }));
    expect(monthLabel('2026-11-30', 'long')).toBe(monthLabel('2026-11', 'long'));
    expect(monthLabel('2026-11-01', 'short')).toBe(monthLabel('2026-11'));
  });

  it('labels a month with a two-digit year for a multi-year axis, or by its name alone', () => {
    expect(monthLabel('2026-11', 'axisYear')).toBe(utc({ month: 'short', year: '2-digit' }));
    expect(monthLabel('2026-11-30', 'axisYear')).toBe(monthLabel('2026-11', 'axisYear'));
    expect(monthLabel('2026-11', 'name')).toBe(utc({ month: 'long' }));
    expect(monthLabel(INSTANT, 'axisYear')).toBe(
      new Intl.DateTimeFormat(undefined, { month: 'short', year: '2-digit' }).format(local),
    );
    expect(monthLabel(INSTANT, 'name')).toBe(
      new Intl.DateTimeFormat(undefined, { month: 'long' }).format(local),
    );
    expect(monthLabel('2026-13', 'name')).toBe('');
  });

  it('reads an instant in the viewer zone', () => {
    expect(monthLabel(INSTANT, 'long')).toBe(
      new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' }).format(local),
    );
    expect(monthLabel(local.getTime(), 'axis')).toBe(
      new Intl.DateTimeFormat(undefined, { month: 'short' }).format(local),
    );
  });

  it('returns an empty string for anything that is not a month', () => {
    for (const value of ['2026-13', '2026-00', '2026-02-30', '', 'soon', null, Number.NaN]) {
      expect(monthLabel(value)).toBe('');
    }
  });
});

describe('hourLabel', () => {
  it('labels an hour of the day in the viewer locale', () => {
    const hour = (h: number) =>
      new Intl.DateTimeFormat(undefined, { hour: 'numeric', timeZone: 'UTC' }).format(
        new Date(Date.UTC(2026, 0, 1, h)),
      );
    expect(hourLabel(9)).toBe(hour(9));
    expect(hourLabel(0)).toBe(hour(0));
    expect(hourLabel(23)).toBe(hour(23));
    for (const bad of [-1, 24, 1.5, Number.NaN]) expect(hourLabel(bad)).toBe('');
  });
});

describe('formatAge', () => {
  const NOW = Date.parse('2026-11-30T12:00:00Z');
  const unit = (n: number, u: 'minute' | 'hour' | 'day') =>
    new Intl.NumberFormat(undefined, { style: 'unit', unit: u, unitDisplay: 'short' }).format(n);

  it('gives a compact age with no cutoff', () => {
    expect(formatAge(NOW - 20_000, NOW)).toBe(unit(1, 'minute'));
    expect(formatAge(NOW - 12 * 60_000, NOW)).toBe(unit(12, 'minute'));
    expect(formatAge(NOW - 5 * 3_600_000, NOW)).toBe(unit(5, 'hour'));
    expect(formatAge(NOW - 47 * 3_600_000, NOW)).toBe(unit(47, 'hour'));
    expect(formatAge(new Date(NOW - 12 * 86_400_000).toISOString(), NOW)).toBe(unit(12, 'day'));
    expect(formatAge(NOW - 400 * 86_400_000, NOW)).toBe(unit(400, 'day'));
  });

  it('counts a future time as now and returns an empty string for a non-date', () => {
    expect(formatAge(NOW + 3_600_000, NOW)).toBe(unit(1, 'minute'));
    expect(formatAge('soon', NOW)).toBe('');
    expect(formatAge(null, NOW)).toBe('');
  });
});

describe('oldestRead', () => {
  it('is null until every read has landed, then the oldest', () => {
    expect(oldestRead()).toBeNull();
    expect(oldestRead(null)).toBeNull();
    expect(oldestRead(300, undefined, 100)).toBeNull();
    expect(oldestRead(300, Number.NaN)).toBeNull();
    expect(oldestRead(300, 100, 200)).toBe(100);
    expect(oldestRead(0, 5)).toBe(0);
  });

  it('skips reads that do not apply, and is null when none does', () => {
    expect(oldestRead(300, false, 100)).toBe(100);
    expect(oldestRead(300, false, null)).toBeNull();
    expect(oldestRead(false, false)).toBeNull();
  });
});

describe('readTimeOf', () => {
  it('gives a landed read’s time, skips one that can never land, and waits for the rest', () => {
    expect(readTimeOf({ updatedAt: 100, loading: true, error: null })).toBe(100);
    expect(readTimeOf({ updatedAt: 100, error: 'forbidden', errorStatus: 403 })).toBe(100);
    expect(readTimeOf({ updatedAt: null, loading: false, error: 'no', errorStatus: 403 })).toBe(
      false,
    );
    expect(readTimeOf({ updatedAt: null, loading: false, error: 'no', errorStatus: 401 })).toBe(
      false,
    );
    expect(readTimeOf({ updatedAt: null, loading: false, error: null, errorStatus: null })).toBe(
      false,
    );
    expect(readTimeOf({ updatedAt: null, loading: true, error: null })).toBeNull();
    expect(readTimeOf({ updatedAt: null, loading: false, error: 'down', errorStatus: 503 })).toBe(
      null,
    );
    expect(readTimeOf({ updatedAt: null, loading: false, error: 'offline' })).toBeNull();
  });

  it('keeps skipping a refused read while a reload of it is in flight', () => {
    const reloading = { updatedAt: null, loading: true, error: null, errorStatus: null };
    expect(readTimeOf({ ...reloading, lastErrorStatus: 403 })).toBe(false);
    expect(readTimeOf({ ...reloading, lastErrorStatus: 401 })).toBe(false);
    expect(readTimeOf({ ...reloading, lastErrorStatus: 503 })).toBeNull();
    expect(readTimeOf({ ...reloading, lastErrorStatus: null })).toBeNull();
  });

  it('lets a refused read leave “Updated” to the others', () => {
    const refused = { updatedAt: null, loading: false, error: 'no', errorStatus: 403 };
    const broken = { updatedAt: null, loading: false, error: 'down', errorStatus: 500 };
    expect(oldestRead(readTimeOf({ updatedAt: 200 }), readTimeOf(refused))).toBe(200);
    expect(oldestRead(readTimeOf({ updatedAt: 200 }), readTimeOf(broken))).toBeNull();
  });
});

describe('formatList options', () => {
  it('joins with no word as a unit list', () => {
    expect(formatList(['Ana', 'Bo', 'Cy'], 'unit')).toBe(
      new Intl.ListFormat(undefined, { type: 'unit' }).format(['Ana', 'Bo', 'Cy']),
    );
  });

  it('joins in a given language and falls back to the viewer’s for an invalid one', () => {
    expect(formatList(['Ana', 'Bo'], 'and', 'ar')).toBe(
      new Intl.ListFormat('ar', { type: 'conjunction' }).format(['Ana', 'Bo']),
    );
    expect(formatList(['Ana', 'Bo'], 'or', 'not a locale!')).toBe(formatList(['Ana', 'Bo'], 'or'));
  });
});

describe('number format caching', () => {
  const Original = Intl.NumberFormat;
  let built = 0;
  class Counting extends Original {
    constructor(...args: ConstructorParameters<typeof Original>) {
      super(...args);
      built += 1;
    }
  }

  beforeEach(() => {
    built = 0;
    Object.defineProperty(Intl, 'NumberFormat', { value: Counting, configurable: true });
  });

  afterEach(() => {
    Object.defineProperty(Intl, 'NumberFormat', { value: Original, configurable: true });
  });

  it('builds one percent format per digits value', () => {
    expect(formatPercent(12.34567, 4)).toBe(
      `${new Original(undefined, { maximumFractionDigits: 4 }).format(12.34567)}%`,
    );
    formatPercent(1.5, 4);
    formatPercent(99, 4);
    expect(built).toBe(1);
  });

  it('builds one money format per currency and notation', () => {
    expect(formatMoney(1234.5, 'JPY')).toBe(
      new Original(undefined, {
        style: 'currency',
        currency: 'JPY',
        maximumFractionDigits: 0,
        minimumFractionDigits: 0,
      }).format(1234.5),
    );
    formatMoney(99, 'JPY');
    formatMoney(Number.NaN, 'JPY');
    expect(built).toBe(1);
    formatMoney(99, 'JPY', true);
    expect(built).toBe(2);
  });
});

describe('formatMoney precision', () => {
  it('knows the minor units of each currency', () => {
    expect(currencyMinorUnits('JPY')).toBe(0);
    expect(currencyMinorUnits(' kwd ')).toBe(3);
    expect(currencyMinorUnits('CLF')).toBe(4);
    expect(currencyMinorUnits('EGP')).toBe(2);
    expect(currencyMinorUnits(undefined)).toBe(2);
  });

  it('writes whole-unit currencies without decimals', () => {
    const jpy = new Intl.NumberFormat(undefined, { style: 'currency', currency: 'JPY' });
    expect(formatMoney(1234, 'JPY')).toBe(jpy.format(1234));
    expect(formatMoney(1234, 'JPY')).not.toMatch(/[.,]00/);
  });

  it('totals a column with the minor units of its cells', () => {
    expect(formatMoneyTotal(1234.567, 'IQD')).toBe(formatMoney(1234.567, 'IQD'));
    expect(formatMoneyTotal(1234.5, 'LBP')).toBe(formatMoney(1234.5, 'LBP'));
    expect(formatMoneyTotal(1234.5, 'USD')).toBe(formatMoney(1234.5, 'USD'));
  });

  it('reads plan prices in the minor units of their currency', () => {
    expect(formatMinorUnits(1999, 'usd')).toBe(formatMoney(19.99, 'USD'));
    expect(formatMinorUnits(1500, 'JPY')).toBe(formatMoney(1500, 'JPY'));
    expect(formatMinorUnits(1500, 'KWD')).toBe(formatMoney(1.5, 'KWD'));
  });

  it('shows a dash for a change that is not a number', () => {
    expect(formatChange(Number.POSITIVE_INFINITY)).toBe('—');
    expect(formatChange(Number.NaN)).toBe('—');
    expect(formatChange(12.5)).toMatch(/12\.5%|12,5%/);
  });

  it('keeps the minor units of three-decimal currencies', () => {
    const kwd = new Intl.NumberFormat(undefined, { style: 'currency', currency: 'KWD' });
    expect(kwd.resolvedOptions().maximumFractionDigits).toBe(3);
    expect(formatMoney(1.234, 'KWD')).toBe(kwd.format(1.234));
    expect(formatMoney(1.5, 'KWD')).toBe(kwd.format(1.5));
    expect(formatMoney(1.239, 'USD')).toBe(
      new Intl.NumberFormat(undefined, { style: 'currency', currency: 'USD' }).format(1.24),
    );
  });
});
