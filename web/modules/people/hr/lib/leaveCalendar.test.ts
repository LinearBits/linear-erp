import { describe, expect, it } from 'vitest';
import {
  calendarRows,
  calendarWindow,
  holidaysInWindow,
  leaveDaysExport,
  offPerDay,
  shiftAnchor,
} from './leaveCalendar';
import type { LeaveRow } from './people';

function leave(id: string, employeeId: string, start: string, end: string, status = 'approved') {
  return { id, employeeId, typeId: 't', start, end, days: 1, status } satisfies LeaveRow;
}

describe('leave calendar', () => {
  it('spans a Monday-to-Sunday week or a calendar month', () => {
    const week = calendarWindow('2026-11-28', 'week'); // a Saturday
    expect([week.from, week.to, week.days.length]).toEqual(['2026-11-23', '2026-11-29', 7]);
    const month = calendarWindow('2026-02-14', 'month');
    expect([month.from, month.to, month.days.length]).toEqual(['2026-02-01', '2026-02-28', 28]);
    expect(shiftAnchor('2026-01-31', 'month', 1)).toBe('2026-02-01');
    expect(shiftAnchor('2026-11-28', 'week', -1)).toBe('2026-11-21');
  });

  it('puts each person with leave in the window on one row, approved over pending', () => {
    const window = calendarWindow('2026-11-23', 'week');
    const rows = calendarRows(
      [
        leave('a', 'e2', '2026-11-20', '2026-11-24'),
        leave('b', 'e1', '2026-11-25', '2026-11-26', 'pending'),
        leave('c', 'e1', '2026-11-26', '2026-11-26'),
        leave('far', 'e3', '2026-12-10', '2026-12-11'),
      ],
      window,
      (id) => ({ e1: 'Amy', e2: 'Bo' })[id] ?? id,
    );
    expect(rows.map((r) => r.name)).toEqual(['Amy', 'Bo']);
    expect(rows[0]?.daysOff).toBe(2);
    expect(rows[0]?.cells[3]?.leave?.id).toBe('c');
    expect(rows[1]?.daysOff).toBe(2);
    expect(offPerDay(rows, window)).toEqual([1, 1, 1, 1, 0, 0, 0]);
  });

  it('exports one day per visible cell, clipping requests and respecting approved precedence', () => {
    const window = calendarWindow('2026-11-23', 'week');
    const rows = calendarRows(
      [
        leave('p', 'e1', '2026-11-20', '2026-11-24', 'pending'),
        leave('a', 'e1', '2026-11-24', '2026-11-24'),
      ],
      window,
      () => 'Ada',
    );
    expect(
      leaveDaysExport(
        rows,
        () => 'Annual',
        (day) => day.endsWith('24'),
        new Map([['2026-11-24', 'Founders']]),
      ),
    ).toEqual([
      ['Ada', '2026-11-23', 'Annual', 'pending', 'Yes', ''],
      ['Ada', '2026-11-24', 'Annual', 'approved', 'No', 'Founders'],
    ]);
  });

  it('counts leave days as a request does, without the weekend and holidays', () => {
    const window = calendarWindow('2026-11-23', 'week');
    // Friday and Saturday off, and a holiday on the Wednesday.
    const dayOff = (day: string) => ['2026-11-25', '2026-11-27', '2026-11-28'].includes(day);
    const rows = calendarRows(
      [leave('a', 'e1', '2026-11-24', '2026-11-29')],
      window,
      (id) => id,
      dayOff,
    );
    expect(rows[0]?.cells.filter((cell) => cell.leave)).toHaveLength(6);
    expect(rows[0]?.daysOff).toBe(3);
    expect(offPerDay(rows, window, dayOff)).toEqual([0, 1, 0, 1, 0, 0, 1]);
  });

  it('places dated and yearly holidays, skipping 29 February in common years', () => {
    const window = calendarWindow('2027-02-10', 'month');
    const days = holidaysInWindow(
      [
        { date: '2027-02-05', name: 'Founders', repeatsYearly: false },
        { date: '2020-02-14', name: 'Fair', repeatsYearly: true },
        { date: '2024-02-29', name: 'Leap', repeatsYearly: true },
        { date: '2030-02-20', name: 'Later', repeatsYearly: true },
      ],
      window,
    );
    expect([...days.entries()]).toEqual([
      ['2027-02-05', 'Founders'],
      ['2027-02-14', 'Fair'],
    ]);
  });
});
