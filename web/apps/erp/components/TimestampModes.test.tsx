/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, render } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { dayLongLabel, dayShortLabel } from '@erp/kit/days';
import { formatAge, formatDate, formatDateTime, formatTime } from '@erp/kit/format';
import { Timestamp } from './Timestamp';

const NOW = Date.parse('2026-11-18T12:00:00Z');

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(NOW);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const time = (container: HTMLElement) => container.querySelector('time');

describe('Timestamp modes', () => {
  it('shows a short date without the year, for an instant or a calendar day', () => {
    const at = '2026-11-18T09:30:00Z';
    const instant = render(<Timestamp value={at} show="short" />);
    expect(time(instant.container)?.textContent).toBe(formatDate(at, { year: false }));
    expect(time(instant.container)?.getAttribute('title')).toBe(formatDateTime(at));
    instant.unmount();
    const { container } = render(<Timestamp value="2026-12-01" show="short" />);
    expect(time(container)?.textContent).toBe(dayShortLabel('2026-12-01'));
    expect(time(container)?.getAttribute('title')).toBe(dayLongLabel('2026-12-01'));
  });

  it('keeps a date field on its calendar day with show="day"', () => {
    const { container } = render(<Timestamp value="2026-11-30T00:00:00Z" show="day" />);
    expect(time(container)?.getAttribute('dateTime')).toBe('2026-11-30');
    expect(time(container)?.getAttribute('title')).toBe(dayLongLabel('2026-11-30'));
    expect(time(container)?.textContent).toBe(formatDate('2026-11-30'));
  });

  it('reads a value with no written day as a local date with show="day"', () => {
    const { container } = render(<Timestamp value={NOW} show="day" />);
    expect(time(container)?.textContent).toBe(formatDate(NOW));
  });

  it('adds seconds and reads on a zone clock on request', () => {
    const at = '2026-11-18T23:30:09Z';
    const timed = render(<Timestamp value={at} show="time" seconds timeZone="Asia/Tokyo" />);
    expect(time(timed.container)?.textContent).toBe(
      formatTime(at, { seconds: true, timeZone: 'Asia/Tokyo' }),
    );
    expect(time(timed.container)?.getAttribute('title')).toBe(
      formatDateTime(at, { seconds: true, timeZone: 'Asia/Tokyo' }),
    );
    expect(time(timed.container)?.getAttribute('dateTime')).toBe('2026-11-18T23:30:09.000Z');
    timed.unmount();
    const { container } = render(<Timestamp value={at} show="date" timeZone="Asia/Tokyo" />);
    expect(time(container)?.textContent).toBe(formatDate(at, { timeZone: 'Asia/Tokyo' }));
  });

  it('shows a compact age with no cutoff, kept current on the shared clock', () => {
    const old = render(<Timestamp value={NOW - 12 * 86_400_000} show="age" />);
    expect(time(old.container)?.textContent).toBe(formatAge(NOW - 12 * 86_400_000, NOW));
    old.unmount();
    const at = NOW - 59 * 60_000;
    const { container } = render(<Timestamp value={at} show="age" />);
    expect(time(container)?.textContent).toBe(formatAge(at, NOW));
    act(() => vi.advanceTimersByTime(2 * 60_000));
    expect(time(container)?.textContent).toBe(formatAge(at, NOW + 2 * 60_000));
  });

  it('renders nothing for an impossible day rather than rolling it into the next month', () => {
    const { container } = render(<Timestamp value="2026-02-31T00:00:00Z" show="day" />);
    expect(container.innerHTML).toBe('');
    const plain = render(<Timestamp value="2026-02-30T10:00:00Z" />);
    expect(plain.container.innerHTML).toBe('');
  });
});
