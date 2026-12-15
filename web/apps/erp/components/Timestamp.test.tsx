/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { formatDate, formatDateTime, formatTime } from '@erp/kit/format';
import { dayLongLabel } from '@erp/kit/days';
import { RefreshButton, UpdatedAt } from './RefreshButton';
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

describe('Timestamp', () => {
  it('puts the machine value in dateTime and the full date and time in the tooltip', () => {
    const at = '2026-11-18T09:30:00Z';
    for (const [show, text] of [
      ['datetime', formatDateTime(at)],
      ['date', formatDate(at)],
      ['time', formatTime(at)],
    ] as const) {
      const { container, unmount } = render(<Timestamp value={at} show={show} />);
      expect(time(container)?.getAttribute('dateTime')).toBe('2026-11-18T09:30:00.000Z');
      expect(time(container)?.getAttribute('title')).toBe(formatDateTime(at));
      expect(time(container)?.textContent).toBe(text);
      unmount();
    }
  });

  it('shows a relative time within a week and the date and time beyond it', () => {
    const recent = render(<Timestamp value={NOW - 5 * 60_000} show="relative" />);
    expect(time(recent.container)?.textContent).toBe(
      new Intl.RelativeTimeFormat(undefined, { numeric: 'auto', style: 'short' }).format(
        -5,
        'minute',
      ),
    );
    recent.unmount();
    const old = NOW - 30 * 86_400_000;
    const { container } = render(<Timestamp value={new Date(old)} show="relative" />);
    expect(time(container)?.textContent).toBe(formatDateTime(old));
  });

  it('keeps a calendar day as the day, with the weekday in its tooltip', () => {
    const { container } = render(<Timestamp value="2026-03-05" show="relative" />);
    expect(time(container)?.getAttribute('dateTime')).toBe('2026-03-05');
    expect(time(container)?.getAttribute('title')).toBe(dayLongLabel('2026-03-05'));
    expect(time(container)?.textContent).toBe(formatDate('2026-03-05'));
  });

  it('renders nothing for a value that is not a date', () => {
    const { container } = render(<Timestamp value="not a date" />);
    expect(container.innerHTML).toBe('');
  });
});

describe('UpdatedAt and RefreshButton', () => {
  const minutesAgo = (n: number) =>
    new Intl.RelativeTimeFormat(undefined, { numeric: 'auto', style: 'short' }).format(
      -n,
      'minute',
    );

  it('says when the data was read and keeps the wording current', () => {
    render(<UpdatedAt at={NOW - 5 * 60_000} />);
    expect(screen.getByText(/^Updated/).textContent).toBe(`Updated ${minutesAgo(5)}`);
    act(() => vi.advanceTimersByTime(60_000));
    expect(screen.getByText(/^Updated/).textContent).toBe(`Updated ${minutesAgo(6)}`);
  });

  it('renders nothing before the first read', () => {
    const { container } = render(<UpdatedAt at={null} />);
    expect(container.innerHTML).toBe('');
  });

  it('shows the freshness beside the button only when given a time', () => {
    const reload = vi.fn();
    const plain = render(<RefreshButton loading={false} onClick={reload} />);
    expect(plain.container.textContent).toBe('Refresh');
    plain.unmount();
    render(<RefreshButton loading onClick={reload} updatedAt={NOW} />);
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    const button = screen.getByRole('button', { name: 'Refresh' });
    expect(button.getAttribute('aria-busy')).toBe('true');
    fireEvent.click(button);
    expect(reload).toHaveBeenCalledTimes(1);
  });
});
