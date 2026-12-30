import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { localDayStart, localIsoDay, setCompanyTimeZone } from '@erp/kit/days';
import {
  anchorFrom,
  bookingStats,
  bucketByDay,
  bucketByHour,
  calendarRange,
  canMarkNoShow,
  dayHours,
  durationLabel,
  inStatusView,
  shiftAnchor,
  startOfWeek,
} from './calendar';

const at = (y: number, m: number, d: number, h = 0, min = 0) => new Date(y, m - 1, d, h, min);

describe('bookings calendar', () => {
  it('starts a week on Sunday', () => {
    // 2026-11-26 is a Thursday.
    expect(startOfWeek(at(2026, 11, 26, 15))).toEqual(at(2026, 11, 22));
    expect(startOfWeek(at(2026, 11, 22, 9))).toEqual(at(2026, 11, 22));
  });

  it('spans a day or a week of local days', () => {
    const day = calendarRange(at(2026, 11, 26, 15), 'day');
    expect(day.days).toEqual(['2026-11-26']);
    expect(day.from).toEqual(at(2026, 11, 26));
    expect(day.to).toEqual(at(2026, 11, 27));
    const week = calendarRange(at(2026, 11, 26), 'week');
    expect(week.days).toEqual([
      '2026-11-22',
      '2026-11-23',
      '2026-11-24',
      '2026-11-25',
      '2026-11-26',
      '2026-11-27',
      '2026-11-28',
    ]);
    expect(week.to).toEqual(at(2026, 11, 29));
  });

  it('steps by a day or a week, across a month end', () => {
    expect(shiftAnchor(at(2026, 11, 30, 10), 'day', 1)).toEqual(at(2026, 12, 1));
    expect(shiftAnchor(at(2026, 11, 26), 'week', -1)).toEqual(at(2026, 11, 19));
  });

  it('buckets records by local day and hour, sorted by start', () => {
    const rows = [
      { id: 'b', appointment_start: at(2026, 11, 26, 14).toISOString() },
      { id: 'a', appointment_start: at(2026, 11, 26, 9, 30).toISOString() },
      { id: 'c', appointment_start: at(2026, 11, 27, 9).toISOString() },
      { id: 'x', appointment_start: 'not a date' },
    ];
    const days = bucketByDay(rows, 'appointment_start');
    expect(days.get('2026-11-26')?.map((r) => r.id)).toEqual(['a', 'b']);
    expect(days.get('2026-11-27')?.map((r) => r.id)).toEqual(['c']);
    const hours = bucketByHour(rows, 'appointment_start');
    expect(hours.get(9)?.map((r) => r.id)).toEqual(['a', 'c']);
  });

  it('widens the day view to fit early and late bookings', () => {
    expect(dayHours([], 'appointment_start')).toHaveLength(11);
    const hours = dayHours(
      [{ appointment_start: at(2026, 11, 26, 6).toISOString() }],
      'appointment_start',
    );
    expect(hours[0]).toBe(6);
    expect(hours.at(-1)).toBe(18);
  });

  it('labels durations', () => {
    const start = at(2026, 11, 26, 9).toISOString();
    expect(durationLabel(start, at(2026, 11, 26, 9, 45).toISOString())).toBe('45 min');
    expect(durationLabel(start, at(2026, 11, 26, 10).toISOString())).toBe('1 h');
    expect(durationLabel(start, at(2026, 11, 26, 10, 30).toISOString())).toBe('1 h 30 min');
    expect(durationLabel(start, undefined)).toBe('');
    expect(durationLabel(start, start)).toBe('');
  });

  it('allows a no-show only after the grace and from an open status', () => {
    const start = at(2026, 11, 26, 9);
    const record = { status: 'confirmed', appointment_start: start.toISOString() };
    expect(canMarkNoShow(record, at(2026, 11, 26, 9, 10))).toBe(false);
    expect(canMarkNoShow(record, at(2026, 11, 26, 9, 15))).toBe(true);
    expect(canMarkNoShow({ ...record, status: 'draft' }, at(2026, 11, 26, 12))).toBe(false);
    expect(canMarkNoShow({ status: 'scheduled' }, at(2026, 11, 26, 12))).toBe(false);
  });

  it('counts the period', () => {
    const now = at(2026, 11, 26, 12);
    const stats = bookingStats(
      [
        { status: 'confirmed', appointment_start: at(2026, 11, 26, 15).toISOString() },
        { status: 'scheduled', appointment_start: at(2026, 11, 26, 8).toISOString() },
        { status: 'completed', appointment_start: at(2026, 11, 26, 9).toISOString() },
        { status: 'completed', appointment_start: at(2026, 11, 26, 10).toISOString() },
        { status: 'no_show', appointment_start: at(2026, 11, 26, 11).toISOString() },
        { status: 'cancelled', appointment_start: at(2026, 11, 26, 16).toISOString() },
      ],
      now,
    );
    expect(stats).toMatchObject({
      total: 6,
      confirmed: 1,
      unconfirmed: 1,
      completed: 2,
      cancelled: 1,
      noShow: 1,
      upcoming: 1,
    });
    expect(stats.noShowRate).toBeCloseTo(1 / 3);
    expect(bookingStats([]).noShowRate).toBeNull();
  });

  it('anchors on the date param, else on today', () => {
    expect(anchorFrom('2026-02-28')).toEqual(at(2026, 2, 28));
    expect(anchorFrom('2026-2-28', at(2026, 12, 1, 15, 30))).toEqual(at(2026, 12, 1));
    expect(anchorFrom(null, at(2026, 12, 1, 9))).toEqual(at(2026, 12, 1));
  });

  it('splits appointments into open and settled', () => {
    const scheduled = { id: 'a', status: 'Scheduled' };
    const completed = { id: 'b', status: 'completed' };
    expect(inStatusView(scheduled, 'all')).toBe(true);
    expect(inStatusView(scheduled, 'open')).toBe(true);
    expect(inStatusView(completed, 'open')).toBe(false);
    expect(inStatusView(completed, 'done')).toBe(true);
    expect(inStatusView({ id: 'c' }, 'done')).toBe(true);
    expect(inStatusView(scheduled, 'unconfirmed')).toBe(true);
    expect(inStatusView({ id: 'd', status: 'draft' }, 'unconfirmed')).toBe(true);
    expect(inStatusView({ id: 'e', status: 'confirmed' }, 'unconfirmed')).toBe(false);
    expect(inStatusView({ id: 'f', status: 'no_show' }, 'no_show')).toBe(true);
    expect(inStatusView(completed, 'no_show')).toBe(false);
  });
});

describe.each(['Pacific/Pago_Pago', 'Pacific/Kiritimati'])(
  'bookings calendar on company days in %s',
  (zone) => {
    beforeEach(() => {
      setCompanyTimeZone(zone);
    });
    afterEach(() => {
      setCompanyTimeZone(undefined);
    });

    it('shows the day asked for and steps one day or one week at a time', () => {
      const anchor = anchorFrom('2026-12-07');
      expect(localIsoDay(anchor)).toBe('2026-12-07');
      expect(calendarRange(anchor, 'day').days).toEqual(['2026-12-07']);
      expect(localIsoDay(shiftAnchor(anchor, 'day', 1))).toBe('2026-12-08');
      expect(localIsoDay(shiftAnchor(anchor, 'day', -1))).toBe('2026-12-06');
      expect(localIsoDay(shiftAnchor(anchor, 'week', 1))).toBe('2026-12-14');
      expect(localIsoDay(startOfWeek(anchor))).toBe('2026-12-06');
    });

    it("bounds a week by the instants the company's days start", () => {
      const week = calendarRange(anchorFrom('2026-12-07'), 'week');
      expect(week.days[0]).toBe('2026-12-06');
      expect(week.days[6]).toBe('2026-12-12');
      expect(week.from.toISOString()).toBe(localDayStart('2026-12-06'));
      expect(week.to.toISOString()).toBe(localDayStart('2026-12-13'));
    });

    it('opens on the company today', () => {
      const now = new Date('2026-12-01T05:00:00Z');
      const today = zone === 'Pacific/Pago_Pago' ? '2026-11-30' : '2026-12-01';
      expect(calendarRange(anchorFrom(null, now), 'day').days).toEqual([today]);
    });

    it("files a booking under the hour of the company's clock", () => {
      const rows = [{ id: 'a', appointment_start: '2026-12-07T20:00:00Z' }];
      const hour = zone === 'Pacific/Pago_Pago' ? 9 : 10;
      expect([...bucketByHour(rows, 'appointment_start').keys()]).toEqual([hour]);
      const late = [{ appointment_start: '2026-12-08T09:00:00Z' }];
      const lateHour = zone === 'Pacific/Pago_Pago' ? 22 : 23;
      expect(dayHours(late, 'appointment_start').at(-1)).toBe(lateHour);
    });
  },
);
