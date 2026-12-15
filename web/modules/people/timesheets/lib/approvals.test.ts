import { describe, expect, it } from 'vitest';
import {
  hoursBySheet,
  inWeek,
  matchesSheet,
  mondayOf,
  oldestWaitDays,
  sortQueue,
  sumHours,
  timesheetLink,
  toQueuedSheet,
  weekGroups,
  type QueuedSheet,
} from './approvals';

function sheet(id: string, start: string | null, submittedAt = ''): QueuedSheet {
  return { id, name: id, employeeId: 'e1', start, end: start, submittedAt };
}

describe('timesheet approvals', () => {
  it('finds the Monday of a week', () => {
    expect(mondayOf('2026-11-23')).toBe('2026-11-23');
    expect(mondayOf('2026-11-28')).toBe('2026-11-23');
    expect(mondayOf('2026-11-29')).toBe('2026-11-23');
    expect(mondayOf('2026-11-30')).toBe('2026-11-30');
  });

  it('reads a timesheet record', () => {
    expect(
      toQueuedSheet({ id: 's', name: ' W48 ', period_start: '2026-11-23T00:00:00Z' }),
    ).toMatchObject({ name: 'W48', start: '2026-11-23', end: null });
    expect(toQueuedSheet({})).toBeNull();
  });

  it('sums counted hours per timesheet', () => {
    const hours = hoursBySheet([
      { timesheet_id: 'a', hours: 8, status: 'active' },
      { timesheet_id: 'a', hours: '7.5' },
      { timesheet_id: 'a', hours: 4, status: 'voided' },
      { timesheet_id: 'b', hours: null },
      { timesheet_id: '', hours: 3 },
    ]);
    expect(hours.get('a')).toBe(15.5);
    expect(hours.get('b')).toBe(0);
    expect(hours.size).toBe(2);
  });

  it('counts a day with a manual entry once, as payroll pays it', () => {
    const entry = (id: string, sheet: string, day: string, hours: number, source: string) => ({
      id,
      timesheet_id: sheet,
      employee_id: 'e1',
      work_date: day,
      hours,
      source,
      status: 'active',
    });
    const hours = hoursBySheet([
      entry('a1', 'a', '2026-12-01', 8, 'attendance'),
      entry('m1', 'a', '2026-12-01T00:00:00Z', 6, 'manual'),
      entry('a2', 'a', '2026-12-02', 7.5, 'attendance'),
      entry('a3', 'b', '2026-12-03', 8, 'attendance'),
      entry('m3', 'b', '2026-12-03', 0, 'manual'),
    ]);
    expect(hours.get('a')).toBe(13.5);
    expect(hours.get('b')).toBe(0);
  });

  it('groups timesheets by week, newest first', () => {
    const sheets = [
      sheet('a', '2026-11-24'),
      sheet('b', '2026-11-23'),
      sheet('c', '2026-11-16'),
      sheet('d', null),
    ];
    expect(weekGroups(sheets)).toEqual([
      { week: '2026-11-23', count: 2 },
      { week: '2026-11-16', count: 1 },
      { week: '', count: 1 },
    ]);
    expect(sheets.filter((s) => inWeek(s, '2026-11-23')).map((s) => s.id)).toEqual(['a', 'b']);
    expect(sheets.filter((s) => inWeek(s, null))).toHaveLength(4);
  });

  it('counts days since the oldest submission', () => {
    const now = new Date('2026-11-28T12:00:00Z');
    expect(
      oldestWaitDays(
        [sheet('a', null, '2026-11-25T09:00:00Z'), sheet('b', null, '2026-11-27T09:00:00Z')],
        now,
      ),
    ).toBe(3);
    expect(oldestWaitDays([sheet('a', null)], now)).toBeNull();
  });

  it('matches a timesheet by employee or name', () => {
    const s = sheet('W48', null);
    expect(matchesSheet(s, 'Amira Hassan', '')).toBe(true);
    expect(matchesSheet(s, 'Amira Hassan', '  amira ')).toBe(true);
    expect(matchesSheet(s, 'Amira Hassan', 'w48')).toBe(true);
    expect(matchesSheet(s, 'Amira Hassan', 'omar')).toBe(false);
  });

  it('adds up the hours of the given timesheets', () => {
    const hours = new Map([
      ['a', 8],
      ['b', 7.5],
    ]);
    expect(sumHours([sheet('a', null), sheet('b', null), sheet('c', null)], hours)).toBe(15.5);
    expect(sumHours([], hours)).toBe(0);
  });

  it('sorts the queue by a column, keeping the queue order on ties', () => {
    const queue = [
      { ...sheet('a', '2026-11-30', '2026-12-01T09:00:00Z'), employeeId: 'e2' },
      { ...sheet('b', '2026-11-30', '2026-11-30T09:00:00Z'), employeeId: 'e1' },
      { ...sheet('c', '2026-11-23', '2026-11-24T09:00:00Z'), employeeId: 'e3' },
    ];
    const names = new Map([
      ['e1', 'Bo'],
      ['e2', 'Ana'],
      ['e3', 'Cy'],
    ]);
    const nameOf = (id: string) => names.get(id) ?? '';
    const hours = new Map([
      ['a', 8],
      ['b', 30],
    ]);
    const ids = (
      sort: Parameters<typeof sortQueue>[1],
      known: ReadonlyMap<string, number> | null = hours,
    ) => sortQueue(queue, sort, nameOf, known).map((s) => s.id);
    expect(ids('-period')).toEqual(['a', 'b', 'c']);
    expect(ids('period')).toEqual(['c', 'a', 'b']);
    expect(ids('employee')).toEqual(['a', 'b', 'c']);
    expect(ids('-employee')).toEqual(['c', 'b', 'a']);
    expect(ids('-hours')).toEqual(['b', 'a', 'c']);
    expect(ids('hours', null)).toEqual(['a', 'b', 'c']);
    expect(ids('submitted')).toEqual(['c', 'b', 'a']);
    expect(queue.map((s) => s.id)).toEqual(['a', 'b', 'c']);
  });

  it('links a timesheet to its record sheet', () => {
    expect(timesheetLink('t 1')).toBe('/erp/timesheets/timesheets?record=t%201');
  });

  it('sorts by the employee label the table shows, and puts a timesheet without a time last', () => {
    const queue = [
      { ...sheet('a', '2026-11-30'), employeeId: 'e9' },
      { ...sheet('b', '2026-11-30', '2026-11-30T09:00:00Z'), employeeId: 'e1' },
      { ...sheet('c', '2026-11-30', '2026-11-29T09:00:00Z'), employeeId: 'e2' },
    ];
    const names = new Map([
      ['e1', 'Ana'],
      ['e2', 'Zoe'],
    ]);
    const shown = (id: string) => names.get(id) ?? 'Employee';
    const ids = (sort: Parameters<typeof sortQueue>[1]) =>
      sortQueue(queue, sort, shown, null).map((s) => s.id);
    expect(ids('employee')).toEqual(['b', 'a', 'c']);
    expect(ids('submitted')).toEqual(['c', 'b', 'a']);
    expect(ids('-submitted')).toEqual(['b', 'c', 'a']);
  });
});
