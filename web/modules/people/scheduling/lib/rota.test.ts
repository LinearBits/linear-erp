import { describe, expect, it } from 'vitest';
import {
  buildRota,
  dayCoverage,
  hourlyCoverage,
  hoursLabel,
  overlappingShifts,
  peakHour,
  schedulesInWeek,
  shiftHours,
  shiftsStartingIn,
  sortRota,
  weekDays,
  weekStart,
} from './rota';

const iso = (d: number, h: number, m = 0) => new Date(2026, 10, d, h, m).toISOString();

const shifts = [
  {
    id: 's1',
    employee_id: 'amira',
    shift_start: iso(23, 9),
    shift_end: iso(23, 17),
    status: 'published',
  },
  {
    id: 's2',
    employee_id: 'amira',
    shift_start: iso(23, 16),
    shift_end: iso(23, 20),
    status: 'draft',
  },
  {
    id: 's3',
    employee_id: 'omar',
    shift_start: iso(24, 9),
    shift_end: iso(24, 13),
    status: 'published',
  },
  {
    id: 's4',
    employee_id: 'omar',
    shift_start: iso(24, 10),
    shift_end: iso(24, 12),
    status: 'cancelled',
  },
  {
    id: 's5',
    employee_id: 'amira',
    shift_start: iso(30, 9),
    shift_end: iso(30, 17),
    status: 'draft',
  },
];

describe('week rota', () => {
  it('runs a week from Sunday', () => {
    const start = weekStart(new Date(2026, 10, 26, 13));
    expect(start).toEqual(new Date(2026, 10, 22));
    expect(weekDays(start)).toEqual([
      '2026-11-22',
      '2026-11-23',
      '2026-11-24',
      '2026-11-25',
      '2026-11-26',
      '2026-11-27',
      '2026-11-28',
    ]);
  });

  it('measures shifts', () => {
    expect(shiftHours(shifts[0]!)).toBe(8);
    expect(shiftHours({ shift_start: iso(23, 9), shift_end: iso(23, 8) })).toBe(0);
    expect(hoursLabel(7.5)).toMatch(/7[.,]5 h/);
  });

  it('flags overlapping live shifts of one person, not cancelled ones', () => {
    expect([...overlappingShifts(shifts)].sort()).toEqual(['s1', 's2']);
  });

  it('does not count missing or reversed end times as overlaps', () => {
    const shift = shifts[0]!;
    const inside = { ...shift, shift_start: shifts[1]!['shift_start'] };
    expect(
      overlappingShifts([
        shift,
        { ...inside, id: 'missing', shift_end: null },
        { ...inside, id: 'reversed', shift_end: shift['shift_start'] },
      ]).size,
    ).toBe(0);
  });

  it('lays the week out per person and day', () => {
    const days = weekDays(weekStart(new Date(2026, 10, 23)));
    const rows = buildRota(shifts, days);
    const amira = rows.find((r) => r.employeeId === 'amira')!;
    expect(amira.days.get('2026-11-23')?.map((s) => s.id)).toEqual(['s1', 's2']);
    expect(amira.hours).toBe(12);
    // The shift on the 30th is next week.
    expect(amira.shifts).toBe(2);
    const omar = rows.find((r) => r.employeeId === 'omar')!;
    expect(omar.hours).toBe(4);
    expect(omar.shifts).toBe(1);
    const cover = dayCoverage(rows, days);
    expect(cover.find((c) => c.day === '2026-11-23')).toEqual({
      day: '2026-11-23',
      people: 1,
      hours: 12,
    });
    expect(cover.find((c) => c.day === '2026-11-24')).toEqual({
      day: '2026-11-24',
      people: 1,
      hours: 4,
    });
  });

  it('picks the schedules that touch the week', () => {
    const schedules = [
      { id: 'a', start_date: '2026-11-15', end_date: '2026-11-22' },
      { id: 'b', start_date: '2026-11-29', end_date: '2026-12-05' },
      { id: 'c', start_date: '2026-11-01', end_date: '2026-11-30' },
      { id: 'd', start_date: '2026-11-01', end_date: '2026-11-21' },
    ];
    expect(schedulesInWeek(schedules, '2026-11-22', '2026-11-28').map((s) => s.id)).toEqual([
      'a',
      'c',
    ]);
  });

  it('counts people on shift per local hour, splitting shifts across midnight', () => {
    const days = ['2026-11-23', '2026-11-24'];
    const cover = hourlyCoverage(
      [
        ...shifts,
        {
          id: 'night',
          employee_id: 'lina',
          shift_start: iso(23, 22),
          shift_end: iso(24, 2),
          status: 'published',
        },
        {
          id: 'part',
          employee_id: 'sara',
          shift_start: iso(24, 9, 30),
          shift_end: iso(24, 10, 15),
          status: 'published',
        },
        { id: 'open', shift_start: iso(24, 12), shift_end: iso(24, 13), status: 'draft' },
      ],
      days,
    );
    const mon = cover[0]!.hours;
    const tue = cover[1]!.hours;
    // Amira's two overlapping shifts count her once.
    expect(mon.slice(8, 21)).toEqual([0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0]);
    expect(mon[22]).toBe(1);
    expect(mon[23]).toBe(1);
    expect(tue.slice(0, 3)).toEqual([1, 1, 0]);
    // Omar 9–13 and Sara 9:30–10:15; the cancelled shift is left out.
    expect(tue.slice(9, 14)).toEqual([2, 2, 1, 2, 0]);
    expect(peakHour(cover)).toEqual({ day: '2026-11-24', hour: 9, people: 2 });
    expect(peakHour(hourlyCoverage([], days))).toBeNull();
  });

  it('orders the rota by name or busiest first', () => {
    const rows = buildRota(shifts, weekDays(weekStart(new Date(2026, 10, 23))));
    const names: Record<string, string> = { amira: 'Zainab', omar: 'Bilal' };
    const nameOf = (id: string) => names[id] ?? id;
    expect(sortRota(rows, nameOf).map((r) => r.employeeId)).toEqual(['omar', 'amira']);
    expect(sortRota(rows, nameOf, 'hours').map((r) => r.employeeId)).toEqual(['amira', 'omar']);
  });

  it('counts the shifts that start in the week, cancelled ones too', () => {
    const days = weekDays(new Date(2026, 10, 22));
    expect(shiftsStartingIn(shifts, days)).toBe(4);
    expect(shiftsStartingIn(shifts, ['2026-11-30'])).toBe(1);
    expect(shiftsStartingIn([{ id: 'x' }], days)).toBe(0);
  });
});
