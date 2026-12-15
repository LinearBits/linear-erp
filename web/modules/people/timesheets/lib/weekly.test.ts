import { describe, expect, it } from 'vitest';
import {
  dayHoursError,
  hoursToLog,
  isSheetOpen,
  loggedEntries,
  sheetOptionLabel,
  sheetStatus,
  sheetStatusLabel,
  takesHours,
  totalHours,
  weekendDays,
  weekOf,
  withoutDays,
} from './weekly';

describe('weekly grid', () => {
  it('lays out the Monday-to-Sunday week of a day', () => {
    const week = weekOf('2026-12-03');
    expect(week.map((d) => d.date)).toEqual([
      '2026-11-30',
      '2026-12-01',
      '2026-12-02',
      '2026-12-03',
      '2026-12-04',
      '2026-12-05',
      '2026-12-06',
    ]);
    expect(week.map((d) => d.label)).toEqual(['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']);
    expect(week.filter((d) => d.weekend).map((d) => d.label)).toEqual(['Fri', 'Sat']);
    expect(weekOf('2026-12-06')[0]?.date).toBe('2026-11-30');
  });

  it('marks the company weekend when one is given', () => {
    const offDays = (names: readonly string[] | undefined) =>
      weekOf('2026-12-03', weekendDays(names))
        .filter((d) => d.weekend)
        .map((d) => d.label);
    expect(offDays(['sunday', 'Saturday', 'someday'])).toEqual(['Sat', 'Sun']);
    expect(offDays(undefined)).toEqual(['Fri', 'Sat']);
    expect(offDays([])).toEqual([]);
  });

  it('keeps only positive typed hours, in day order', () => {
    const week = weekOf('2026-11-30');
    const typed = {
      '2026-12-01': '7.5',
      '2026-11-30': '8',
      '2026-12-02': '0',
      '2026-12-03': '',
      '2026-12-04': 'abc',
      '2026-12-05': '-2',
    };
    expect(hoursToLog(typed, week)).toEqual([
      { date: '2026-11-30', hours: 8 },
      { date: '2026-12-01', hours: 7.5 },
    ]);
    expect(hoursToLog({ '2026-12-06': '4' }, week.slice(0, 5))).toEqual([]);
    expect(totalHours(hoursToLog(typed, week))).toBe(15.5);
  });

  it('lists logged entries, latest day first', () => {
    expect(
      loggedEntries([
        { id: 'a', work_date: '2026-11-30', hours: '8' },
        { id: 'b', work_date: '2026-12-02T00:00:00Z', hours: 6.5 },
        { id: 'c', hours: 'x' },
      ]),
    ).toEqual([
      { id: 'b', day: '2026-12-02', hours: 6.5, voided: false, superseded: false },
      { id: 'a', day: '2026-11-30', hours: 8, voided: false, superseded: false },
      { id: 'c', day: null, hours: 0, voided: false, superseded: false },
    ]);
  });

  it('leaves voided entries out of the total', () => {
    const rows = loggedEntries([
      { id: 'a', work_date: '2026-11-30', hours: 8, status: 'active' },
      { id: 'b', work_date: '2026-12-01', hours: 4, status: 'voided' },
    ]);
    expect(rows.find((r) => r.id === 'b')?.voided).toBe(true);
    expect(totalHours(rows)).toBe(8);
  });

  it('leaves the attendance entry of a day with a manual entry out of the total', () => {
    const rows = loggedEntries([
      { id: 'a', employee_id: 'e1', work_date: '2026-11-30', hours: 8, source: 'attendance' },
      { id: 'm', employee_id: 'e1', work_date: '2026-11-30', hours: 0, source: 'manual' },
      { id: 'b', employee_id: 'e1', work_date: '2026-12-01', hours: 7, source: 'attendance' },
    ]);
    expect(rows.find((r) => r.id === 'a')?.superseded).toBe(true);
    expect(rows.find((r) => r.id === 'm')?.superseded).toBe(false);
    expect(totalHours(rows)).toBe(7);
  });

  it('labels timesheets with a readable status and knows which still take hours', () => {
    expect(sheetOptionLabel({ id: 't1', name: 'Week 12', status: 'submitted' })).toBe(
      'Week 12 (Awaiting approval)',
    );
    expect(sheetOptionLabel({ id: 't2', status: 'rejected' })).toBe('t2 (Sent back)');
    expect(sheetOptionLabel({ id: 't3', name: 'Week 13', status: 'odd' })).toBe('Week 13 (odd)');
    expect(sheetOptionLabel({ id: 't5', name: 'Week 14', status: 'draft' }, 'Nadia Hassan')).toBe(
      'Nadia Hassan · Week 14 (Draft)',
    );
    expect(sheetStatusLabel('approved')).toBe('Approved');
    expect(sheetStatus({ id: 't4' })).toBe('draft');
    expect(sheetStatus(undefined)).toBe('draft');
    expect(isSheetOpen('draft')).toBe(true);
    expect(isSheetOpen('rejected')).toBe(true);
    expect(isSheetOpen('submitted')).toBe(false);
    expect(isSheetOpen('approved')).toBe(false);
    expect(isSheetOpen('archived')).toBe(false);
    expect(takesHours('draft')).toBe(true);
    expect(takesHours('rejected')).toBe(true);
    expect(takesHours('archived')).toBe(true);
    expect(takesHours('submitted')).toBe(false);
    expect(takesHours('approved')).toBe(false);
  });

  it('clears only the days just logged from the typed hours', () => {
    const typed = { '2026-11-30': '8', '2026-12-01': '7.5', '2026-12-05': '3' };
    expect(withoutDays(typed, ['2026-11-30'])).toEqual({ '2026-12-01': '7.5', '2026-12-05': '3' });
    expect(withoutDays(typed, new Set(['2026-12-01', '2026-12-09']))).toEqual({
      '2026-11-30': '8',
      '2026-12-05': '3',
    });
    expect(withoutDays(typed, [])).toEqual(typed);
    expect(typed).toEqual({ '2026-11-30': '8', '2026-12-01': '7.5', '2026-12-05': '3' });
  });

  it('explains typed hours outside a day', () => {
    expect(dayHoursError(undefined)).toBeNull();
    expect(dayHoursError(' ')).toBeNull();
    expect(dayHoursError('0')).toBeNull();
    expect(dayHoursError('7.5')).toBeNull();
    expect(dayHoursError('24')).toBeNull();
    expect(dayHoursError('24.25')).toBe('Enter 0–24 hours.');
    expect(dayHoursError('-1')).toBe('Enter 0–24 hours.');
  });
});
