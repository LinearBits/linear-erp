// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { localIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { APPOINTMENT_FIELDS } from '../lib/statuses';

const at = (day: string, time: string) => new Date(`${day}T${time}:00`).toISOString();

const fixtures: Record<string, unknown> = {
  'entity:Appointment:calendar:': {
    items: [
      {
        id: 'a',
        name: 'Fitting',
        status: 'scheduled',
        appointment_start: at('2026-12-01', '10:00'),
      },
      { id: 'b', name: 'Trim', status: 'completed', appointment_start: at('2026-12-03', '15:00') },
    ],
    total: 2,
    truncated: false,
  },
  'entity:BookingService:': { items: [{ id: 's1', name: 'Haircut' }], total: 1 },
  'entity:Employee:': { items: [{ id: 'e1', full_name: 'Grace Hopper' }], total: 1 },
};

const failing = { appointments: false, stale: false, retrying: false, empty: false };
const AWAY = 'The server is away.';
const announce = vi.hoisted(() => vi.fn());
const loaders = new Map<string, (signal: AbortSignal) => Promise<unknown>>();

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(),
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string, load: (signal: AbortSignal) => Promise<unknown>) => {
    loaders.set(key, load);
    return (failing.stale || failing.retrying) && key.startsWith('entity:Appointment:calendar:')
      ? {
          data: fixtures['entity:Appointment:calendar:'],
          loading: failing.retrying,
          error: failing.retrying ? null : AWAY,
          lastError: AWAY,
          reload: vi.fn(),
        }
      : failing.appointments && key.startsWith('entity:Appointment:calendar:')
        ? { data: undefined, loading: false, error: AWAY, lastError: AWAY, reload: vi.fn() }
        : failing.empty && key.startsWith('entity:Appointment:calendar:')
          ? {
              data: { items: [], total: 0, truncated: false },
              loading: false,
              error: null,
              reload: vi.fn(),
            }
          : {
              data: Object.entries(fixtures).find(([prefix]) => key.startsWith(prefix))?.[1],
              loading: false,
              error: null,
              reload: vi.fn(),
              updatedAt: Date.now(),
            };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('@erp/components/QuickActionSheet', () => ({
  QuickActionSheet: ({
    record,
    children,
  }: {
    readonly record: { id: string } | null;
    readonly children?: ReactNode;
  }) => (record ? <div data-testid="quick-sheet">{children}</div> : null),
}));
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

import BookingsPage from './BookingsPage';

afterEach(() => {
  cleanup();
  failing.appointments = false;
  failing.stale = false;
  failing.retrying = false;
  failing.empty = false;
  announce.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderAt(url: string) {
  render(
    <MemoryRouter initialEntries={[url]}>
      <BookingsPage />
      <Search />
    </MemoryRouter>,
  );
}

function Search() {
  const location = useLocation();
  return <output aria-label="Address">{location.pathname + location.search}</output>;
}

const address = () => screen.getByRole('status', { name: 'Address' }).textContent ?? '';

describe('BookingsPage', () => {
  it('jumps to a chosen date while keeping week view and staff', () => {
    renderAt('/erp/bookings?view=week&date=2026-12-01&staff=e1');
    fireEvent.change(screen.getByLabelText('Jump to date'), { target: { value: '2027-01-23' } });
    expect(address()).toContain('date=2027-01-23');
    expect(address()).toContain('view=week');
    expect(address()).toContain('staff=e1');
    expect(screen.getByRole('list', { name: 'Week' })).toBeTruthy();
  });

  it('searches the calendar, then restores all appointments when the search clears', () => {
    renderAt('/erp/bookings?view=week&date=2026-12-01');
    const search = screen.getByRole('searchbox', { name: 'Search appointments' });
    fireEvent.change(search, { target: { value: ' FITTING ' } });
    const week = () => within(screen.getByRole('list', { name: 'Week' }));
    expect(week().getByRole('button', { name: /Fitting/ })).toBeTruthy();
    expect(week().queryByText('Trim')).toBeNull();
    expect(week().queryByText('Free')).toBeNull();
    expect(week().getAllByText('No matches')).toHaveLength(6);
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(week().getByText('Trim')).toBeTruthy();
  });

  it('isolates bookings awaiting confirmation and keeps the filter in the address', () => {
    renderAt('/erp/bookings?view=week&date=2026-12-01');
    const statuses = within(screen.getByRole('group', { name: 'Show appointments' }));
    fireEvent.click(statuses.getByRole('button', { name: /^To confirm/ }));
    expect(address()).toContain('show=unconfirmed');
    expect(screen.queryByText('Trim')).toBeNull();
    expect(screen.getByText('Fitting')).toBeTruthy();
    fireEvent.click(statuses.getByRole('button', { name: /^No-shows/ }));
    expect(address()).toContain('show=no_show');
    expect(screen.queryByText('Fitting')).toBeNull();
    expect(screen.queryByText('Free')).toBeNull();
  });

  it.each(['entity:BookingService:bookings-filter', 'entity:Employee:bookings-filter'])(
    'offers every record in the filter read as %s',
    async (key) => {
      vi.mocked(listEntities).mockImplementation(async (_entity, params) => {
        const { page = 1, size = 1 } = params ?? {};
        const items = Array.from({ length: 450 }, (_, i) => ({ id: `r${i}` })).slice(
          (page - 1) * size,
          page * size,
        );
        return { items, total: 450, page, size, hasMore: page * size < 450 };
      });
      renderAt('/erp/bookings');
      const read = (await loaders.get(key)?.(new AbortController().signal)) as {
        items: readonly unknown[];
      };
      expect(read.items).toHaveLength(450);
    },
  );

  it('lays the week out as columns or an agenda, and filters by status', () => {
    render(
      <MemoryRouter initialEntries={['/erp/bookings?view=week&date=2026-12-01']}>
        <BookingsPage />
      </MemoryRouter>,
    );
    const week = () => screen.getByRole('list', { name: 'Week' });
    const days = () => within(week()).getAllByRole('button', { name: /^Open / });
    expect(days()).toHaveLength(7);
    expect(screen.getByRole('combobox', { name: 'Staff' })).toBeTruthy();
    expect(screen.getByLabelText('Booking figures')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Agenda' }));
    fireEvent.click(screen.getByRole('switch', { name: 'Free slots' }));
    expect(days()).toHaveLength(2);

    const statuses = screen.getByRole('group', { name: 'Show appointments' });
    fireEvent.click(within(statuses).getByRole('button', { name: /^Open/ }));
    expect(days()).toHaveLength(1);
    expect(within(week()).getByRole('button', { name: /Fitting/ })).toBeTruthy();
  });

  it('brings every slot and status back when the day has nothing left to show', () => {
    renderAt('/erp/bookings?view=day&date=2026-12-01');
    const region = screen.getByRole('region', { name: /^Appointments/ });
    fireEvent.click(screen.getByRole('switch', { name: 'Free slots' }));
    const statuses = screen.getByRole('group', { name: 'Show appointments' });
    fireEvent.click(within(statuses).getByRole('button', { name: /^Done/ }));
    expect(within(region).getByText('No appointments to show')).toBeTruthy();

    fireEvent.click(within(region).getByRole('button', { name: 'Show everything' }));
    const hours = within(region).getByRole('list', { name: 'Day by hour' });
    expect(within(hours).getAllByRole('listitem').length).toBeGreaterThan(1);
    expect(screen.getByRole('switch', { name: 'Free slots' }).getAttribute('aria-checked')).toBe(
      'true',
    );
  });

  it('names the day figures after the day shown, not always today', () => {
    renderAt('/erp/bookings?view=day&date=2020-01-06');
    const figures = screen.getByLabelText('Booking figures');
    expect(within(figures).getByText('Appointments this day')).toBeTruthy();
    expect(within(figures).queryByText('Appointments today')).toBeNull();
    cleanup();

    renderAt('/erp/bookings?view=day');
    expect(
      within(screen.getByLabelText('Booking figures')).getByText('Appointments today'),
    ).toBeTruthy();
  });

  it('keeps a filter from the URL visible when its record is not in the list', () => {
    renderAt('/erp/bookings?view=day&date=2026-12-01&staff=e9&service=s1');
    const staff = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Staff' });
    expect(staff.value).toBe('e9');
    expect(staff.selectedOptions[0]?.textContent).toBe('Chosen staff');
    const service = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Service' });
    expect(service.selectedOptions[0]?.textContent).toBe('Haircut');
    expect(within(service).getAllByRole('option')).toHaveLength(2);
  });

  it('keeps the calendar when a later read fails, noting it quietly without taking focus', () => {
    failing.stale = true;
    renderAt('/erp/bookings?view=week&date=2026-12-01');
    expect(screen.queryByRole('alert')).toBeNull();
    const note = screen.getByText(/^Could not load appointments\. The server is away\./);
    const status = note.closest('[role="status"]');
    expect(status).toBeTruthy();
    expect(status?.contains(document.activeElement)).toBe(false);
    expect(within(status as HTMLElement).getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.getByRole('list', { name: 'Week' })).toBeTruthy();
  });

  it('keeps the quiet failure and its focused retry while the appointments are read again', () => {
    failing.stale = true;
    const tree = () => (
      <MemoryRouter initialEntries={['/erp/bookings?view=week&date=2026-12-01']}>
        <BookingsPage />
      </MemoryRouter>
    );
    const { rerender } = render(tree());
    const status = screen
      .getByText(`Could not load appointments. ${AWAY}`)
      .closest('[role="status"]');
    const retry = within(status as HTMLElement).getByRole('button', { name: 'Try again' });
    act(() => retry.focus());

    failing.stale = false;
    failing.retrying = true;
    rerender(tree());
    expect(screen.getByText(`Could not load appointments. ${AWAY}`)).toBeTruthy();
    expect(retry.isConnected).toBe(true);
    expect(document.activeElement).toBe(retry);
  });

  it('shows a retry in place of the calendar when the appointments fail to load', () => {
    failing.appointments = true;
    renderAt('/erp/bookings?view=week&date=2026-12-01');
    const region = screen.getByRole('region', { name: /^Appointments/ });
    expect(within(region).getByRole('alert').textContent).toContain('Could not load appointments');
    expect(within(region).getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.queryByRole('list', { name: 'Week' })).toBeNull();
    expect(screen.queryByLabelText('Booking figures')).toBeNull();
    const statuses = screen.getByRole('group', { name: 'Show appointments' });
    expect(within(statuses).getByRole('button', { name: 'All' })).toBeTruthy();
  });

  it('keeps the status view in the address, and prints the period with its filters', () => {
    renderAt('/erp/bookings?view=week&date=2026-12-01&show=open&staff=e1');
    const statuses = screen.getByRole('group', { name: 'Show appointments' });
    expect(
      within(statuses).getByRole('button', { name: /^Open/ }).getAttribute('aria-pressed'),
    ).toBe('true');
    expect(within(screen.getByRole('list', { name: 'Week' })).queryByText('Trim')).toBeNull();
    const options = screen.getByRole('group', { name: 'Calendar options' });
    expect(options.getAttribute('data-print')).toBe('params');
    const staff = within(options).getByRole<HTMLSelectElement>('combobox', { name: 'Staff' });
    expect(staff.selectedOptions[0]?.textContent).toBe('Grace Hopper');

    fireEvent.click(within(statuses).getByRole('button', { name: /^All/ }));
    expect(address()).not.toContain('show=');
    expect(address()).toContain('staff=e1');
  });

  it('steps the period with , and . and comes back with t, writing one clean address', () => {
    renderAt('/erp/bookings?view=week&date=2026-12-01&staff=e1');
    const next = screen.getByRole('button', { name: 'Next week' });
    expect(next.getAttribute('aria-keyshortcuts')).toBe('.');
    fireEvent.keyDown(document.body, { key: '.' });
    expect(address()).toContain('date=2026-12-08');
    expect(address()).toContain('view=week');
    expect(address()).toContain('staff=e1');
    fireEvent.keyDown(document.body, { key: ',' });
    fireEvent.keyDown(document.body, { key: ',' });
    expect(address()).toContain('date=2026-11-24');

    const views = screen.getByRole('group', { name: 'Calendar view' });
    fireEvent.click(within(views).getByRole('button', { name: 'Day' }));
    expect(address()).not.toContain('view=');
    expect(address()).toContain('date=2026-11-24');
    fireEvent.keyDown(document.body, { key: 't' });
    expect(address()).toContain(`date=${localIsoDay()}`);
  });

  it('offers to clear the filters when they hide every appointment, then the first-run state', () => {
    failing.empty = true;
    renderAt('/erp/bookings?view=week&date=2026-12-01&staff=e1&show=done');
    const region = screen.getByRole('region', { name: /^Appointments/ });
    expect(within(region).getByText('No matches')).toBeTruthy();
    expect(
      within(region).getByText('Try all staff and all services, or step to another week.'),
    ).toBeTruthy();
    expect(within(region).queryByText('No appointments this week')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Service' }), {
      target: { value: 's1' },
    });
    expect(announce).not.toHaveBeenCalledWith('0 appointments');

    fireEvent.click(within(region).getByRole('button', { name: 'Clear filters' }));
    expect(address()).not.toMatch(/staff=|show=/);
    const staff = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Staff' });
    expect(staff.value).toBe('');
    expect(document.activeElement).toBe(staff);
    expect(within(region).getByText('No appointments this week')).toBeTruthy();
    expect(within(region).getByRole('link', { name: 'New appointment' })).toBeTruthy();
  });

  it('announces how many appointments a staff filter leaves', () => {
    renderAt('/erp/bookings?view=week&date=2026-12-01');
    expect(announce).not.toHaveBeenCalled();
    fireEvent.change(screen.getByRole('combobox', { name: 'Staff' }), {
      target: { value: 'e1' },
    });
    expect(announce).toHaveBeenCalledWith('2 appointments');
  });

  it('creates with n, and says when the calendar was read', () => {
    renderAt('/erp/bookings?view=day&date=2026-12-01');
    const create = screen.getByRole('link', { name: 'New appointment' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(address()).toMatch(/appointments\?new=1$/);
  });

  it('shows what a cancelled appointment owes under the company’s rule', () => {
    expect(APPOINTMENT_FIELDS).toContain('cancellation_status');
    const cal = fixtures['entity:Appointment:calendar:'] as {
      items: Record<string, unknown>[];
    };
    const plain = cal.items;
    const cancelled = {
      id: 'c',
      name: 'Consult',
      status: 'cancelled',
      appointment_start: at('2026-12-01', '14:00'),
    };
    fixtures['bookings:cancellation:'] = {
      status: 'open',
      way: 'fee_invoice',
      billed: 0,
      keep: 60,
      give_back: 0,
      currency: 'USD',
    };
    try {
      cal.items = [...plain, cancelled];
      renderAt('/erp/bookings?view=day&date=2026-12-01');
      fireEvent.click(screen.getByRole('button', { name: /Consult/ }));
      expect(screen.queryByText(/asks a fee/)).toBeNull();
      cleanup();

      cal.items = [...plain, { ...cancelled, cancellation_status: 'open' }];
      renderAt('/erp/bookings?view=day&date=2026-12-01');
      fireEvent.click(screen.getByRole('button', { name: /Consult/ }));
      const sheet = screen.getByTestId('quick-sheet');
      expect(within(sheet).getByText(/asks a fee of/).textContent).toContain(
        formatMoney(60, 'USD'),
      );
    } finally {
      cal.items = plain;
      delete fixtures['bookings:cancellation:'];
    }
  });

  it('lists the cancellations and no-shows waiting for a decision', () => {
    fixtures['entity:Appointment:cancellations-waiting'] = {
      items: [
        {
          id: 'w1',
          name: 'Color',
          status: 'cancelled',
          appointment_start: at('2026-12-02', '14:00'),
        },
        {
          id: 'w2',
          name: 'Massage',
          status: 'no_show',
          appointment_start: at('2026-12-02', '16:00'),
        },
      ],
      total: 12,
    };
    try {
      renderAt('/erp/bookings?view=day&date=2026-12-01');
      const waiting = screen.getByRole('region', {
        name: /Cancellations and no-shows to charge or refund/,
      });
      expect(within(waiting).getByText('10 more')).toBeTruthy();
      expect(within(waiting).getByRole('button', { name: /Color.*Cancelled/ })).toBeTruthy();
      fireEvent.click(within(waiting).getByRole('button', { name: /Massage.*No-show/ }));
      const sheet = screen.getByRole('dialog', { name: /Massage/ });
      expect(within(sheet).getByText('No-show fee and refund')).toBeTruthy();
    } finally {
      delete fixtures['entity:Appointment:cancellations-waiting'];
    }
  });
});
