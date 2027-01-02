// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { dayLongLabel } from '@erp/kit/days';
import { formatTime } from '@erp/kit/format';

const at = (time: string) => new Date(`2026-12-01T${time}:00`).toISOString();

const fixtures: Record<string, unknown> = {
  'entity:TableLayout:floor': {
    items: [
      { id: 'l1', name: 'Terrace', area: 'Outside', table_count: 2, seat_capacity: 4 },
      { id: 'l2', name: 'Cellar', table_count: 3, seat_capacity: 6, status: 'inactive' },
    ],
    total: 2,
  },
  'entity:Reservation:floor': {
    items: [
      {
        id: 'r1',
        name: 'Ada',
        status: 'confirmed',
        party_size: 2,
        table_layout_id: 'l1',
        reservation_time: at('19:00'),
      },
      {
        id: 'r2',
        name: 'Grace',
        status: 'cancelled',
        party_size: 4,
        table_layout_id: 'l1',
        reservation_time: at('20:00'),
      },
    ],
    total: 2,
    truncated: false,
  },
};

const failing = {
  bookings: false,
  layoutsPending: false,
  bookingsStale: false,
  layoutsStale: false,
  bookingsPending: false,
  bookingsRetrying: false,
};

const AWAY = 'The server is away.';

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    !key
      ? { data: undefined, loading: false, error: null, reload: vi.fn() }
      : failing.layoutsStale && key.startsWith('entity:TableLayout:floor')
        ? {
            data: fixtures['entity:TableLayout:floor'],
            loading: false,
            error: AWAY,
            lastError: AWAY,
            reload: vi.fn(),
          }
        : failing.bookingsPending && key.startsWith('entity:Reservation:floor')
          ? { data: undefined, loading: true, error: null, reload: vi.fn() }
          : (failing.bookingsStale || failing.bookingsRetrying) &&
              key.startsWith('entity:Reservation:floor')
            ? {
                data: fixtures['entity:Reservation:floor'],
                loading: failing.bookingsRetrying,
                error: failing.bookingsRetrying ? null : AWAY,
                lastError: AWAY,
                reload: vi.fn(),
              }
            : failing.bookings && key.startsWith('entity:Reservation:floor')
              ? { data: undefined, loading: false, error: AWAY, lastError: AWAY, reload: vi.fn() }
              : failing.layoutsPending && key.startsWith('entity:TableLayout:floor')
                ? { data: undefined, loading: true, error: null, reload: vi.fn() }
                : {
                    data: Object.entries(fixtures).find(([prefix]) => key.startsWith(prefix))?.[1],
                    loading: false,
                    error: null,
                    reload: vi.fn(),
                    updatedAt: Date.now(),
                  },
}));
const denied = new Set<string>();
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map([['l1', 'Terrace']]),
}));
vi.mock('@erp/components/QuickActionSheet', () => ({ QuickActionSheet: () => null }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import FloorPage from './FloorPage';

afterEach(() => {
  cleanup();
  denied.clear();
  failing.bookings = false;
  failing.layoutsPending = false;
  failing.bookingsStale = false;
  failing.layoutsStale = false;
  failing.bookingsPending = false;
  failing.bookingsRetrying = false;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Address() {
  const location = useLocation();
  return <output aria-label="Address">{location.search}</output>;
}

const address = () => screen.getByRole('status', { name: 'Address' }).textContent ?? '';

function renderFloor(query = '') {
  render(
    <MemoryRouter initialEntries={[`/erp/reservations?date=2026-12-01&at=19:00${query}`]}>
      <FloorPage />
      <Address />
    </MemoryRouter>,
  );
}

describe('FloorPage', () => {
  it('blocks waitlist seating on stale and partial reads until the floor is complete', () => {
    const original = fixtures['entity:Reservation:floor'];
    const page = {
      items: [
        {
          id: 'w1',
          name: 'Ada',
          status: 'pending',
          party_size: 2,
          reservation_time: new Date().toISOString(),
        },
      ],
      total: 1,
      truncated: false,
    };
    const floor = (
      <MemoryRouter initialEntries={['/erp/reservations']}>
        <FloorPage />
      </MemoryRouter>
    );
    try {
      fixtures['entity:Reservation:floor'] = page;
      failing.bookingsStale = true;
      const { rerender } = render(floor);
      const seat = () =>
        within(screen.getByRole('region', { name: /^Waitlist/ })).getByRole('button', {
          name: 'Seat',
        });
      expect(seat()).toHaveProperty('disabled', true);
      failing.bookingsStale = false;
      fixtures['entity:Reservation:floor'] = { ...page, total: 700, truncated: true };
      rerender(
        <MemoryRouter initialEntries={['/erp/reservations']}>
          <FloorPage />
        </MemoryRouter>,
      );
      expect(seat()).toHaveProperty('disabled', true);
      fixtures['entity:Reservation:floor'] = page;
      rerender(
        <MemoryRouter initialEntries={['/erp/reservations']}>
          <FloorPage />
        </MemoryRouter>,
      );
      expect(seat()).toHaveProperty('disabled', false);
    } finally {
      fixtures['entity:Reservation:floor'] = original;
    }
  });

  it('finds available tables that fit the party and can restore all layouts', () => {
    renderFloor();
    const seats = screen.getByRole('spinbutton', { name: 'Seats needed' });
    const floor = within(screen.getByRole('region', { name: 'Floor' }));
    fireEvent.change(seats, { target: { value: '4' } });
    expect(floor.getAllByRole('article')).toHaveLength(1);
    expect(floor.getByRole('article', { name: /Terrace/ })).toBeTruthy();
    fireEvent.change(seats, { target: { value: '5' } });
    expect(floor.getByText('No free table fits a party of 5.')).toBeTruthy();
    fireEvent.click(floor.getByRole('button', { name: 'Clear party size' }));
    expect(floor.getAllByRole('article')).toHaveLength(2);
  });

  it('filters day bookings and offers a report only for matching bookings', () => {
    renderFloor();
    const day = within(screen.getByRole('region', { name: /^Booked this day/ }));
    const filter = day.getByRole('combobox', { name: 'Booking filter' });
    fireEvent.change(filter, { target: { value: 'confirmed' } });
    expect(day.getByText('Ada')).toBeTruthy();
    expect(day.queryByText('Grace')).toBeNull();
    const download = day.getByRole('button', { name: /Download bookings/ });
    expect(download).toHaveProperty('disabled', false);
    fireEvent.change(filter, { target: { value: 'unassigned' } });
    expect(download).toHaveProperty('disabled', true);
    fireEvent.click(day.getByRole('button', { name: 'Clear filters' }));
    expect(day.getByText('Grace')).toBeTruthy();
  });

  it('lists deposits held for guests who are not coming, whatever day is shown', () => {
    renderFloor();
    expect(screen.queryByRole('region', { name: /^Deposits to return or keep/ })).toBeNull();
    cleanup();
    fixtures['entity:Reservation:deposits-waiting'] = {
      items: [
        {
          id: 'old',
          name: 'Omar',
          status: 'no_show',
          party_size: 8,
          reservation_time: '2026-11-20T19:00:00Z',
          deposit_status: 'held',
          deposit_amount: 120,
        },
      ],
      total: 1,
    };
    renderFloor();
    delete fixtures['entity:Reservation:deposits-waiting'];
    fireEvent.click(screen.getByRole('button', { name: /Omar.*party of 8.*\$120\.00/ }));
    expect(screen.getByRole('dialog', { name: /Omar/ })).toBeTruthy();
  });

  it('shows each layout as tables, or as one row per layout', () => {
    renderFloor();
    const floor = screen.getByRole('region', { name: 'Floor' });
    expect(
      within(floor).getByRole('article', { name: 'Terrace: 1 of 2 tables free' }),
    ).toBeTruthy();
    expect(within(floor).getByRole('button', { name: /Table 1: Ada, party of 2/ })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = within(floor).getByRole('table');
    expect(within(table).getByRole('rowheader', { name: /Terrace/ })).toBeTruthy();
    expect(within(table).getByRole('rowheader', { name: /Cellar/ })).toBeTruthy();
  });

  it('hides inactive layouts and closed bookings on request', () => {
    renderFloor();
    const floor = screen.getByRole('region', { name: 'Floor' });
    expect(within(floor).getAllByRole('article')).toHaveLength(2);
    fireEvent.click(screen.getByRole('switch', { name: 'Inactive layouts' }));
    expect(within(floor).getAllByRole('article')).toHaveLength(1);

    const bookings = () => screen.getByRole('list', { name: 'Bookings this day' });
    expect(within(bookings()).getAllByRole('listitem')).toHaveLength(2);
    fireEvent.click(screen.getByRole('switch', { name: 'Cancelled & no-shows' }));
    expect(within(bookings()).getAllByRole('listitem')).toHaveLength(1);
  });

  it('links layouts in the list only for viewers who may open them', () => {
    denied.add('table_layouts:view');
    renderFloor();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = within(screen.getByRole('region', { name: 'Floor' })).getByRole('table');
    expect(within(table).getByRole('rowheader', { name: /Terrace/ })).toBeTruthy();
    expect(within(table).queryAllByRole('link')).toHaveLength(0);
  });

  it('raises one alert when the bookings fail, and the day list stays quiet', () => {
    failing.bookings = true;
    renderFloor();
    const alerts = screen.getAllByRole('alert');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]?.textContent).toContain('Could not load the floor');
    const day = screen.getByRole('region', { name: /^Booked this day/ });
    expect(within(day).getByRole('status').textContent).toContain('Could not load the bookings');
    expect(within(day).getByRole('button', { name: 'Try again' })).toBeTruthy();
  });

  it('raises the bookings failure while the layouts are still on their way', () => {
    failing.bookings = true;
    failing.layoutsPending = true;
    renderFloor();
    const floor = screen.getByRole('region', { name: 'Floor' });
    expect(within(floor).getByRole('alert').textContent).toContain('Could not load the floor');
    expect(within(floor).queryByRole('status', { name: 'Loading the floor' })).toBeNull();
  });

  it('loads the next day quietly when only an earlier layouts refresh failed', () => {
    failing.layoutsStale = true;
    failing.bookingsPending = true;
    renderFloor();
    expect(screen.queryByRole('alert')).toBeNull();
    const floor = screen.getByRole('region', { name: 'Floor' });
    expect(within(floor).getByRole('status', { name: 'Loading the floor' })).toBeTruthy();
    expect(
      screen.getByText('Could not load the floor. The server is away.').closest('[role="status"]'),
    ).toBeTruthy();
  });

  it('keeps the floor when a later read fails, noting it quietly without taking focus', () => {
    failing.bookingsStale = true;
    renderFloor();
    expect(screen.queryByRole('alert')).toBeNull();
    const status = screen
      .getByText('Could not load the floor. The server is away.')
      .closest('[role="status"]');
    expect(status).toBeTruthy();
    expect(status?.contains(document.activeElement)).toBe(false);
    expect(within(status as HTMLElement).getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.getByLabelText('Floor figures')).toBeTruthy();
    expect(screen.getAllByRole('article')).toHaveLength(2);
  });

  it('keeps the quiet failure and its focused retry while the bookings are read again', () => {
    failing.bookingsStale = true;
    const { rerender } = render(
      <MemoryRouter initialEntries={['/erp/reservations?date=2026-12-01&at=19:00']}>
        <FloorPage />
      </MemoryRouter>,
    );
    const status = screen.getByText(`Could not load the floor. ${AWAY}`).closest('[role="status"]');
    const retry = within(status as HTMLElement).getByRole('button', { name: 'Try again' });
    act(() => retry.focus());

    failing.bookingsStale = false;
    failing.bookingsRetrying = true;
    rerender(
      <MemoryRouter initialEntries={['/erp/reservations?date=2026-12-01&at=19:00']}>
        <FloorPage />
      </MemoryRouter>,
    );
    expect(screen.getByText(`Could not load the floor. ${AWAY}`)).toBeTruthy();
    expect(retry.isConnected).toBe(true);
    expect(document.activeElement).toBe(retry);
  });

  it('finds a booking by guest, and folds the day list on its own', () => {
    renderFloor();
    expect(screen.getByRole('region', { name: /^Booked this day/ })).toBeTruthy();
    const bookings = () => screen.getByRole('list', { name: 'Bookings this day' });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a booking' }), {
      target: { value: 'grace' },
    });
    expect(within(bookings()).getAllByRole('listitem')).toHaveLength(1);
    expect(within(bookings()).getByText('Grace')).toBeTruthy();

    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a booking' }), {
      target: { value: 'nobody' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(within(bookings()).getAllByRole('listitem')).toHaveLength(2);

    fireEvent.click(screen.getByRole('button', { name: /^Booked this day/ }));
    expect(screen.queryByRole('list', { name: 'Bookings this day' })).toBeNull();
  });

  it('keeps the booking search in the address, and offers to clear one that finds nobody', () => {
    renderFloor('&q=grace');
    const bookings = () => screen.getByRole('list', { name: 'Bookings this day' });
    expect(within(bookings()).getAllByRole('listitem')).toHaveLength(1);

    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a booking' }), {
      target: { value: 'nobody' },
    });
    const day = screen.getByRole('region', { name: /^Booked this day/ });
    expect(within(day).getByText('No booking matches “nobody”.')).toBeTruthy();
    expect(within(day).getByText('Try a guest name, a phone number or a table.')).toBeTruthy();
    fireEvent.click(within(day).getByRole('button', { name: 'Clear search' }));
    expect(within(bookings()).getAllByRole('listitem')).toHaveLength(2);
    expect(document.activeElement).toBe(screen.getByRole('searchbox', { name: 'Find a booking' }));
    expect(address()).not.toContain('q=');
  });

  it('writes the booking search to the address once typing rests, and prints it', async () => {
    renderFloor();
    const bar = screen.getByRole('group', { name: 'Booking search' });
    expect(bar.getAttribute('data-print')).toBe('hide');
    const search = screen.getByRole('searchbox', { name: 'Find a booking' });
    fireEvent.change(search, { target: { value: 'ada' } });
    expect(
      within(screen.getByRole('list', { name: 'Bookings this day' })).getByText('Ada'),
    ).toBeTruthy();
    expect(address()).not.toContain('q=');
    await waitFor(() => expect(address()).toContain('q=ada'));
    expect(bar.getAttribute('data-print')).toBe('params');
    expect(search.closest('[data-print-text]')?.getAttribute('data-print-text')).toBe(
      'Bookings matching: “ada”',
    );
    expect(screen.queryByText(/^Bookings matching/)).toBeNull();
  });

  it('picks a time on the floor, then steps the day with , and . back to its default time', async () => {
    render(
      <MemoryRouter initialEntries={['/erp/reservations?date=2020-01-06']}>
        <FloorPage />
        <Address />
      </MemoryRouter>,
    );
    const time = screen.getByLabelText<HTMLInputElement>('At');
    expect(time.value).toBe('19:00');
    fireEvent.change(time, { target: { value: '20:30' } });
    expect(time.value).toBe('20:30');
    expect(address()).not.toContain('at=');
    await waitFor(() => expect(address()).toContain('at=20%3A30'));
    expect(
      screen.getByText(`Free and booked tables at ${formatTime(new Date('2020-01-06T20:30:00'))}.`),
    ).toBeTruthy();

    expect(screen.getByRole('button', { name: 'Next day' }).getAttribute('aria-keyshortcuts')).toBe(
      '.',
    );
    fireEvent.keyDown(document.body, { key: '.' });
    expect(address()).toContain('date=2020-01-07');
    expect(address()).not.toContain('at=');
    expect(time.value).toBe('19:00');
    fireEvent.keyDown(document.body, { key: ',' });
    expect(address()).toContain('date=2020-01-06');
  });

  it('books with n, says when the floor was read, and prints the day and time shown', () => {
    renderFloor();
    const create = screen.getByRole('link', { name: 'New reservation' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    const options = screen.getByRole('group', { name: 'Floor options' });
    expect(options.getAttribute('data-print')).toBe('params');
    expect(within(options).getByText(dayLongLabel('2026-12-01'))).toBeTruthy();
    expect(within(options).getByLabelText<HTMLInputElement>('At').value).toBe('19:00');
  });

  it('shows a restricted permission message when tablelayouts:view is denied', () => {
    denied.add('tablelayouts:view');
    renderFloor();
    expect(screen.queryByRole('article')).toBeNull();
    expect(screen.getByText('Table layouts are restricted')).toBeTruthy();
  });
});
