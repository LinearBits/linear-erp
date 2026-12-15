import { describe, expect, it } from 'vitest';
import {
  attendanceGrid,
  clockedInAt,
  isWeekend,
  monthOf,
  toAttendance,
  visibleDays,
  weekendDays,
  workedHours,
} from './attendance';
import type { LeaveRow } from './people';

describe('toAttendance', () => {
  it('reads a record and defaults an unknown status to present', () => {
    expect(
      toAttendance({
        id: 'a1',
        employee_id: 'e1',
        work_date: '2026-11-02T00:00:00Z',
        status: 'LATE',
        clock_in: '2026-11-02T09:20:00Z',
      }),
    ).toEqual({
      id: 'a1',
      employeeId: 'e1',
      day: '2026-11-02',
      status: 'late',
      clockIn: '2026-11-02T09:20:00Z',
      clockOut: null,
    });
    expect(toAttendance({ id: 'a2', work_date: '2026-11-02', status: 'odd' })?.status).toBe(
      'present',
    );
    expect(toAttendance({ id: 'a3' })).toBeNull();
  });
});

describe('workedHours', () => {
  it('spans clock-in to clock-out and is 0 while open', () => {
    expect(workedHours({ clockIn: '2026-11-02T09:00:00Z', clockOut: '2026-11-02T17:30:00Z' })).toBe(
      8.5,
    );
    expect(workedHours({ clockIn: '2026-11-02T09:00:00Z', clockOut: null })).toBe(0);
    expect(workedHours({ clockIn: '2026-11-02T17:00:00Z', clockOut: '2026-11-02T09:00:00Z' })).toBe(
      0,
    );
  });
});

describe('clockedInAt', () => {
  const now = Date.parse('2026-11-03T01:00:00Z');
  const open = (id: string, employeeId: string, clockIn: string | null, clockOut?: string) => ({
    id,
    employeeId,
    day: '2026-11-02',
    status: 'present' as const,
    clockIn,
    clockOut: clockOut ?? null,
  });

  it('counts each person on an open shift, an overnight one included', () => {
    expect(
      clockedInAt(
        [
          open('a', 'e1', '2026-11-02T22:00:00Z'),
          open('b', 'e2', '2026-11-03T00:30:00Z'),
          open('c', 'e2', '2026-11-03T00:45:00Z'),
        ],
        now,
      ),
    ).toBe(2);
  });

  it('leaves out closed shifts, missed clock-outs and clock-ins still ahead', () => {
    expect(
      clockedInAt(
        [
          open('a', 'e1', '2026-11-02T09:00:00Z', '2026-11-02T17:00:00Z'),
          open('b', 'e2', '2026-11-01T22:00:00Z'),
          open('c', 'e3', '2026-11-03T02:00:00Z'),
          open('d', 'e4', null),
        ],
        now,
      ),
    ).toBe(0);
  });
});

describe('monthOf', () => {
  it('keeps a valid month and falls back to today', () => {
    expect(monthOf('2026-02', '2026-11-28')).toBe('2026-02');
    expect(monthOf('2026-13', '2026-11-28')).toBe('2026-11');
    expect(monthOf(null, '2026-11-28')).toBe('2026-11');
  });
});

describe('attendanceGrid', () => {
  const leave: LeaveRow = {
    id: 'l1',
    employeeId: 'e2',
    typeId: 't',
    start: '2026-11-03',
    end: '2026-11-04',
    days: 2,
    status: 'approved',
  };
  // Mon 2 Nov – Sun 8 Nov 2026
  const days = ['2026-11-02', '2026-11-03', '2026-11-04', '2026-11-05', '2026-11-06', '2026-11-07'];
  const grid = attendanceGrid({
    employeeIds: ['e1', 'e2'],
    days,
    records: [
      {
        id: 'a',
        employeeId: 'e1',
        day: '2026-11-02',
        status: 'present',
        clockIn: '2026-11-02T09:00:00Z',
        clockOut: '2026-11-02T17:00:00Z',
      },
      {
        id: 'b',
        employeeId: 'e1',
        day: '2026-11-03',
        status: 'late',
        clockIn: '2026-11-03T10:00:00Z',
        clockOut: '2026-11-03T17:00:00Z',
      },
      {
        id: 'c',
        employeeId: 'e2',
        day: '2026-11-02',
        status: 'absent',
        clockIn: null,
        clockOut: null,
      },
    ],
    leave: [leave],
    holidays: new Set(['2026-11-05']),
    today: '2026-11-05',
    weekend: weekendDays(['saturday', 'sunday']),
  });

  it('fills days from records, leave, holidays, weekends and the future', () => {
    expect(grid.rows[0]!.cells.map((c) => c.kind)).toEqual([
      'present',
      'late',
      'none',
      'holiday',
      'future',
      'weekend',
    ]);
    expect(grid.rows[1]!.cells.map((c) => c.kind)).toEqual([
      'absent',
      'leave',
      'leave',
      'holiday',
      'future',
      'weekend',
    ]);
  });

  it('counts per person and per day', () => {
    expect(grid.rows[0]).toMatchObject({ present: 2, late: 1, hours: 15, unrecorded: 1 });
    expect(grid.rows[1]).toMatchObject({ present: 0, absent: 1, leave: 2, unrecorded: 0 });
    expect(grid.inByDay.get('2026-11-02')).toBe(1);
    expect(grid.totals).toMatchObject({ present: 2, late: 1, absent: 1, leave: 2, hours: 15 });
  });

  it('counts a split shift as one day and excludes the break', () => {
    const day = days[0]!;
    const afternoon = {
      id: 'pm',
      employeeId: 'e1',
      day,
      status: 'present' as const,
      clockIn: day + 'T13:00:00Z',
      clockOut: day + 'T17:00:00Z',
    };
    const morning = {
      ...afternoon,
      id: 'am',
      status: 'late' as const,
      clockIn: day + 'T09:00:00Z',
      clockOut: day + 'T12:00:00Z',
    };
    const result = attendanceGrid({
      employeeIds: ['e1'],
      days: [day],
      records: [afternoon, morning],
      leave: [],
      holidays: new Set(),
      today: day,
    });
    expect(result.totals).toMatchObject({ present: 1, late: 1, hours: 7 });
    expect(result.inByDay.get(day)).toBe(1);
    expect(result.rows[0]!.cells[0]).toMatchObject({
      kind: 'late',
      hours: 7,
      records: [morning, afternoon],
    });
  });

  it('knows weekends', () => {
    expect(isWeekend('2026-11-07')).toBe(true);
    expect(isWeekend('2026-11-06')).toBe(true);
    expect(isWeekend('2026-11-08')).toBe(false);
  });

  it("takes the company weekend in place of the server's default, Friday and Saturday", () => {
    const weekend = weekendDays(['sunday', 'Saturday', 'someday']);
    expect([...weekend].sort()).toEqual([0, 6]);
    expect(isWeekend('2026-11-08', weekend)).toBe(true);
    expect(isWeekend('2026-11-06', weekend)).toBe(false);
    expect(isWeekend('2026-11-06', weekendDays(undefined))).toBe(true);
    expect(isWeekend('2026-11-08', weekendDays(undefined))).toBe(false);
    expect(isWeekend('2026-11-08', weekendDays([]))).toBe(false);
    // Thu 5 – Sun 8 Nov 2026
    const result = attendanceGrid({
      employeeIds: ['e1'],
      days: ['2026-11-05', '2026-11-06', '2026-11-07', '2026-11-08'],
      records: [],
      leave: [],
      holidays: new Set(),
      today: '2026-11-10',
      weekend,
    });
    expect(result.rows[0]!.cells.map((c) => c.kind)).toEqual([
      'none',
      'none',
      'weekend',
      'weekend',
    ]);
    expect(result.totals.unrecorded).toBe(2);
  });

  it('does not count the days before someone was hired as unrecorded', () => {
    // Mon 2 – Thu 5 Nov 2026, hired on the Wednesday.
    const result = attendanceGrid({
      employeeIds: ['e1'],
      days: ['2026-11-02', '2026-11-03', '2026-11-04', '2026-11-05'],
      records: [],
      leave: [],
      holidays: new Set(),
      today: '2026-11-10',
      hired: new Map([['e1', '2026-11-04']]),
    });
    expect(result.rows[0]!.cells.map((c) => c.kind)).toEqual([
      'before_hire',
      'before_hire',
      'none',
      'none',
    ]);
    expect(result.totals.unrecorded).toBe(2);
  });
});

describe('visibleDays', () => {
  // Fri 6 – Mon 9 Nov 2026
  const days = ['2026-11-06', '2026-11-07', '2026-11-08', '2026-11-09'];
  const grid = attendanceGrid({
    employeeIds: ['e1'],
    days,
    records: [
      {
        id: 'w',
        employeeId: 'e1',
        day: '2026-11-07',
        status: 'present',
        clockIn: '2026-11-07T09:00:00Z',
        clockOut: '2026-11-07T13:00:00Z',
      },
    ],
    leave: [],
    holidays: new Set(),
    today: '2026-11-10',
  });

  it('keeps every day while weekends show', () => {
    expect(visibleDays(days, grid.rows, true)).toEqual(days);
  });

  it('hides weekends except those with a clock record', () => {
    expect(visibleDays(days, grid.rows, false)).toEqual(['2026-11-07', '2026-11-08', '2026-11-09']);
    expect(visibleDays(days, [], false)).toEqual(['2026-11-08', '2026-11-09']);
  });

  it('hides the company weekend when one is given', () => {
    expect(visibleDays(days, [], false, weekendDays(['saturday', 'sunday']))).toEqual([
      '2026-11-06',
      '2026-11-09',
    ]);
  });
});
