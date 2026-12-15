// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { dayLongLabel } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { bucketByDay } from '../lib/calendar';
import { DayColumn, WeekView } from './CalendarViews';

afterEach(cleanup);

const at = (day: string, hour: number) => new Date(`${day}T00:00:00`).getTime() + hour * 3_600_000;
const iso = (day: string, hour: number) => new Date(at(day, hour)).toISOString();

const records: ErpRecord[] = [
  { id: 'a', name: 'Fitting', status: 'scheduled', appointment_start: iso('2026-12-01', 10) },
  { id: 'b', name: 'Haircut', status: 'confirmed', appointment_start: iso('2026-12-03', 14) },
];
const refs = new Map<string, string>();
const days = [
  '2026-11-29',
  '2026-11-30',
  '2026-12-01',
  '2026-12-02',
  '2026-12-03',
  '2026-12-04',
  '2026-12-05',
];

describe('DayColumn', () => {
  it('lists the working day, or only the booked hours with free slots off', () => {
    const day = records.slice(0, 1);
    const { rerender } = render(
      <DayColumn records={day} refs={refs} isToday={false} showFree onOpen={() => {}} />,
    );
    // 8:00 to 18:00 is eleven hours, plus the one booking inside 10:00.
    expect(
      within(screen.getByRole('list', { name: 'Day by hour' })).getAllByRole('listitem'),
    ).toHaveLength(12);

    rerender(
      <DayColumn records={day} refs={refs} isToday={false} showFree={false} onOpen={() => {}} />,
    );
    const hours = screen.getByRole('list', { name: 'Day by hour' });
    expect(within(hours).getByRole('button', { name: /Fitting/ })).toBeTruthy();
    expect(within(hours).getAllByRole('listitem')).toHaveLength(2);
  });

  it('says so when free slots are off and nothing is booked', () => {
    render(
      <DayColumn records={[]} refs={refs} isToday={false} showFree={false} onOpen={() => {}} />,
    );
    expect(screen.getByText(/No appointments to show/)).toBeTruthy();
  });
});

describe('WeekView', () => {
  const byDay = bucketByDay(records, 'appointment_start');

  it('keeps all seven columns, and drops free days from the agenda when asked', () => {
    const onOpenDay = vi.fn();
    const { rerender } = render(
      <WeekView
        days={days}
        byDay={byDay}
        refs={refs}
        today="2026-12-01"
        layout="columns"
        showFree={false}
        onOpen={() => {}}
        onOpenDay={onOpenDay}
      />,
    );
    const week = () => screen.getByRole('list', { name: 'Week' });
    expect(within(week()).getAllByRole('button', { name: /^Open / })).toHaveLength(7);

    rerender(
      <WeekView
        days={days}
        byDay={byDay}
        refs={refs}
        today="2026-12-01"
        layout="agenda"
        showFree={false}
        onOpen={() => {}}
        onOpenDay={onOpenDay}
      />,
    );
    const open = within(week()).getAllByRole('button', { name: /^Open / });
    expect(open).toHaveLength(2);
    fireEvent.click(open[1]!);
    expect(onOpenDay).toHaveBeenCalledWith('2026-12-03');
  });

  it("numbers each day by its calendar day in the viewer's digits", () => {
    render(
      <WeekView
        days={days}
        byDay={byDay}
        refs={refs}
        today="2026-12-01"
        layout="columns"
        showFree
        onOpen={() => {}}
        onOpenDay={() => {}}
      />,
    );
    const day = (date: string) =>
      screen.getByRole('button', { name: `Open ${dayLongLabel(date)}` });
    const digits = (n: number) =>
      new Intl.NumberFormat(undefined, { useGrouping: false }).format(n);
    expect(within(day('2026-11-29')).getByText(digits(29))).toBeTruthy();
    expect(within(day('2026-12-05')).getByText(digits(5))).toBeTruthy();
  });
});
