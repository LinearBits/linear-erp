import { afterEach, describe, expect, it } from 'vitest';
import { addDays, setCompanyTimeZone } from '@erp/kit/days';
import { hourlyCoverage, weekDays } from './rota';
import { anchorFrom, inView, scheduleName, scopeShifts, shiftSpan, statusOf } from './rotaView';

describe('rota view', () => {
  it('starts the week on the Sunday of the ?week= day, or this week', () => {
    expect(anchorFrom('2026-11-26')).toEqual(new Date(2026, 10, 22));
    expect(anchorFrom('not-a-day').getDay()).toBe(0);
    expect(anchorFrom(null).getDay()).toBe(0);
  });

  describe.each(['Pacific/Pago_Pago', 'Pacific/Kiritimati'])('on company days in %s', (zone) => {
    afterEach(() => {
      setCompanyTimeZone(undefined);
    });

    it('lays the week out Sunday to Saturday and steps a whole week either way', () => {
      setCompanyTimeZone(zone);
      const days = weekDays(anchorFrom('2026-12-07'));
      expect(days).toEqual([
        '2026-12-06',
        '2026-12-07',
        '2026-12-08',
        '2026-12-09',
        '2026-12-10',
        '2026-12-11',
        '2026-12-12',
      ]);
      expect(weekDays(anchorFrom(addDays(days[0]!, 7)))[0]).toBe('2026-12-13');
      expect(weekDays(anchorFrom(addDays(days[0]!, -7)))[0]).toBe('2026-11-29');
    });

    it('counts cover on the company day and hour a shift is worked', () => {
      setCompanyTimeZone(zone);
      const days = weekDays(anchorFrom('2026-12-07'));
      const [day, from] = zone === 'Pacific/Pago_Pago' ? ['2026-12-07', 14] : ['2026-12-08', 15];
      const cover = hourlyCoverage(
        [
          {
            id: 's1',
            employee_id: 'lina',
            shift_start: '2026-12-08T01:00:00Z',
            shift_end: '2026-12-08T03:00:00Z',
            status: 'published',
          },
        ],
        days,
      );
      const hours = cover.find((c) => c.day === day)!.hours;
      expect(hours.flatMap((n, hour) => (n ? [hour] : []))).toEqual([from, from + 1]);
      expect(cover.filter((c) => c.hours.some(Boolean))).toHaveLength(1);
    });
  });

  it('filters shifts by status view', () => {
    const cancelled = { id: 'c', status: 'Cancelled' };
    const draft = { id: 'd', status: 'draft' };
    expect(statusOf(cancelled)).toBe('cancelled');
    expect(inView(cancelled, 'live')).toBe(false);
    expect(inView(cancelled, 'all')).toBe(true);
    expect(inView(draft, 'live')).toBe(true);
    expect(inView(draft, 'draft')).toBe(true);
    expect(inView(draft, 'published')).toBe(false);
  });

  it('names schedules and spells out shift times', () => {
    expect(scheduleName({ id: 's', name: '  Weekend crew ' })).toBe('Weekend crew');
    expect(scheduleName({ id: 's', name: ' ' })).toBe('Schedule');
    expect(scheduleName(undefined)).toBe('Schedule');
    expect(shiftSpan({ id: 'x' })).toBe('—');
    const start = new Date(2026, 10, 23, 9).toISOString();
    expect(shiftSpan({ id: 'x', shift_start: start })).not.toContain('–');
    expect(
      shiftSpan({
        id: 'x',
        shift_start: start,
        shift_end: new Date(2026, 10, 23, 17).toISOString(),
      }),
    ).toContain('–');
  });

  it('scopes shifts to a schedule and a status view', () => {
    const shifts = [
      { id: 'a', schedule_id: 's1', status: 'published' },
      { id: 'b', schedule_id: 's1', status: 'cancelled' },
      { id: 'c', schedule_id: 's2', status: 'draft' },
    ];
    const ids = (scheduleId: string, view: Parameters<typeof scopeShifts>[2]) =>
      scopeShifts(shifts, scheduleId, view).map((s) => s.id);
    expect(ids('', 'live')).toEqual(['a', 'c']);
    expect(ids('s1', 'all')).toEqual(['a', 'b']);
    expect(ids('s2', 'published')).toEqual([]);
  });
});
