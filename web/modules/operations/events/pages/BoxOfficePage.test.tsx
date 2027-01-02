// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const EVENTS = 'entity:Event:box-office';
const failing = new Set<string>();
const refreshFailing = new Set<string>();
const reloads = new Map<string, ReturnType<typeof vi.fn>>();
const loads = new Map<string, (signal: AbortSignal) => unknown>();
const reloadOf = (key: string) => {
  const existing = reloads.get(key);
  if (existing) return existing;
  const fresh = vi.fn();
  reloads.set(key, fresh);
  return fresh;
};
const EVENT = {
  id: 'e1',
  name: 'Winter fair',
  venue: 'Hall A',
  starts_at: '2026-12-20T10:00:00Z',
  capacity: 100,
  status: 'published',
};
let answers: Record<string, unknown> = {};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null, load: (signal: AbortSignal) => unknown) => {
    if (key) loads.set(key, load);
    const failed = key !== null && failing.has(key);
    const stale = key !== null && refreshFailing.has(key);
    return {
      data: key && !failed ? (answers[key] ?? { items: [], total: 0 }) : undefined,
      error: failed || stale ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: key && !failed ? Date.now() - 60_000 : null,
      reload: key ? reloadOf(key) : vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { enabledModules: new Set(['events', 'ticketing']) } }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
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

import { callErpFunction, listEntities } from '@erp-platform/api/client';
import BoxOfficePage from './BoxOfficePage';

afterEach(() => {
  cleanup();
  failing.clear();
  refreshFailing.clear();
  reloads.clear();
  loads.clear();
  vi.mocked(listEntities).mockReset();
  vi.mocked(callErpFunction).mockReset();
  answers = {};
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

// announce() speaks through a live region outside the rendered tree, which a
// later test would otherwise find: only the notice on the page counts.
const ON_PAGE = { ignore: '[data-announcer], script, style' };

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function Back() {
  const navigate = useNavigate();
  return (
    <>
      <output data-testid="path">{useLocation().pathname}</output>
      <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
        Back
      </button>
    </>
  );
}

function renderBoxOffice(path = '/erp/events/box-office') {
  render(
    <MemoryRouter initialEntries={['/erp', path]} initialIndex={1}>
      <BoxOfficePage />
      <Search />
      <Back />
    </MemoryRouter>,
  );
}

function seedEvent() {
  answers[EVENTS] = { items: [EVENT], total: 1 };
  answers['entity:IssuedTicket:box-office:e1'] = {
    rows: [
      { id: 't1', status: 'checked_in', ticket_type_id: 'ga' },
      { id: 't2', status: 'issued', ticket_type_id: 'ga' },
    ],
    capped: false,
  };
  answers['entity:TicketType:box-office:e1'] = {
    items: [{ id: 'ga', name: 'General', quantity_available: 48, status: 'active' }],
    total: 1,
  };
  answers['entity:EventSession:box-office:e1'] = {
    items: [
      {
        id: 's1',
        event_id: 'e1',
        name: 'Opening talk',
        starts_at: '2026-11-01T10:00:00Z',
        ends_at: '2026-11-01T11:00:00Z',
        status: 'completed',
      },
    ],
    total: 1,
  };
}

describe('BoxOfficePage', () => {
  it('drops a pending lookup when the door switches events before its result arrives', async () => {
    seedEvent();
    answers[EVENTS] = { items: [EVENT, { ...EVENT, id: 'e2', name: 'Spring fair' }], total: 2 };
    let finish = () => {};
    vi.mocked(listEntities).mockReturnValueOnce(
      new Promise((resolve) => {
        finish = () =>
          resolve({
            items: [{ id: 't1', ticket_code: 'ABC123', event_id: 'e1', status: 'issued' }],
            total: 1,
            hasMore: false,
          });
      }),
    );
    renderBoxOffice('/erp/events/box-office?event=e1');
    fireEvent.change(screen.getByLabelText('Ticket code'), { target: { value: 'ABC123' } });
    fireEvent.click(screen.getByRole('button', { name: 'Admit' }));
    expect(listEntities).toHaveBeenCalledTimes(1);
    fireEvent.change(screen.getByRole('combobox', { name: 'Event' }), { target: { value: 'e2' } });
    await act(async () => finish());
    expect(callErpFunction).not.toHaveBeenCalled();
    expect(screen.queryByText(/Admitted/)).toBeNull();
  });

  it('finds an event by code or venue, narrows by status and links to its record', () => {
    answers[EVENTS] = {
      items: [
        { ...EVENT, event_code: 'WINTER-1' },
        { ...EVENT, id: 'e2', name: 'Spring fair', venue: 'Hall B', status: 'active' },
      ],
      total: 2,
    };
    renderBoxOffice();
    const search = screen.getByRole('searchbox', { name: 'Search events' });
    fireEvent.change(search, { target: { value: 'winter-1' } });
    expect(screen.queryByRole('button', { name: /Spring fair/ })).toBeNull();
    fireEvent.change(search, { target: { value: 'Hall B' } });
    expect(screen.queryByRole('button', { name: /Winter fair/ })).toBeNull();
    fireEvent.change(search, { target: { value: '' } });
    fireEvent.change(screen.getByRole('combobox', { name: 'Event status' }), {
      target: { value: 'active' },
    });
    expect(screen.queryByRole('button', { name: /Winter fair/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Spring fair/ }));
    expect(screen.getByRole('link', { name: 'Open event' }).getAttribute('href')).toBe(
      '/erp/events/events?record=e2',
    );
  });

  it('keeps reading the ticket counts after the server returns a smaller page', async () => {
    seedEvent();
    renderBoxOffice('/erp/events/box-office?event=e1');
    vi.mocked(listEntities).mockResolvedValueOnce({
      items: [{ id: 'a' }],
      total: 2,
      hasMore: true,
    });
    vi.mocked(listEntities).mockResolvedValueOnce({
      items: [{ id: 'b' }],
      total: 2,
      hasMore: false,
    });
    const result = await loads.get('entity:IssuedTicket:box-office:e1')?.(
      new AbortController().signal,
    );
    expect(result).toEqual({ rows: [{ id: 'a' }, { id: 'b' }], capped: false });
  });

  it('lists the open events and hands focus to the event picker after picking one', () => {
    answers[EVENTS] = { items: [EVENT], total: 1 };
    renderBoxOffice();
    fireEvent.click(screen.getByRole('button', { name: /Winter fair/ }));
    expect(screen.getByTestId('search').textContent).toBe('?event=e1');
    expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Event' }));
  });

  it('adds one history step for leaving the event list, not one per event tried in the picker', () => {
    answers[EVENTS] = { items: [EVENT, { ...EVENT, id: 'e2', name: 'Spring fair' }], total: 2 };
    renderBoxOffice();
    fireEvent.click(screen.getByRole('button', { name: /Winter fair/ }));
    expect(screen.getByTestId('search').textContent).toBe('?event=e1');
    fireEvent.change(screen.getByRole('combobox', { name: 'Event' }), { target: { value: 'e2' } });
    expect(screen.getByTestId('search').textContent).toBe('?event=e2');
    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(screen.getByTestId('path').textContent).toBe('/erp/events/box-office');
    expect(screen.getByTestId('search').textContent).toBe('');
    expect(screen.getByRole('heading', { name: /Pick an event/ })).toBeTruthy();
  });

  it('shows the picked event’s figures, capacity, and when they were read', () => {
    seedEvent();
    renderBoxOffice('/erp/events/box-office?event=e1');
    expect(screen.getByLabelText('Event figures').textContent).toContain('Sold');
    expect(screen.getByRole('meter', { name: 'General' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('jumps to the ticket code with /', () => {
    seedEvent();
    renderBoxOffice('/erp/events/box-office?event=e1');
    const code = screen.getByRole('textbox', { name: 'Ticket code' });
    (document.activeElement as HTMLElement | null)?.blur();
    fireEvent.keyDown(document.body, { key: '/' });
    expect(document.activeElement).toBe(code);
    expect(code.getAttribute('aria-keyshortcuts')).toBe('/');
  });

  it('puts a missing ticket type on its field and focuses it', () => {
    seedEvent();
    renderBoxOffice('/erp/events/box-office?event=e1');
    fireEvent.click(screen.getByRole('button', { name: 'Issue ticket' }));
    const type = screen.getByRole('combobox', { name: 'Ticket type' });
    expect(type.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(type);
  });

  // A priced ticket is billed on an invoice, so it needs a customer to bill.
  it('asks who to bill before selling a priced ticket', () => {
    seedEvent();
    answers['entity:TicketType:box-office-sell:e1'] = {
      items: [
        {
          id: 'vip',
          name: 'VIP',
          event_id: 'e1',
          price: 40,
          quantity_available: 5,
          status: 'active',
        },
      ],
      total: 1,
    };
    renderBoxOffice('/erp/events/box-office?event=e1');
    fireEvent.change(screen.getByRole('combobox', { name: 'Ticket type' }), {
      target: { value: 'vip' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Issue ticket' }));
    expect(screen.getByText('Choose who to bill for this ticket.')).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('sells one ticket when the first answer was lost and Issue is pressed again', async () => {
    seedEvent();
    answers['entity:TicketType:box-office-sell:e1'] = answers['entity:TicketType:box-office:e1'];
    renderBoxOffice('/erp/events/box-office?event=e1');
    fireEvent.change(screen.getByRole('combobox', { name: 'Ticket type' }), {
      target: { value: 'ga' },
    });
    const call = vi.mocked(callErpFunction);
    const issue = async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Issue ticket' }));
      await waitFor(() =>
        expect(screen.getByRole('button', { name: 'Issue ticket' })).toBeTruthy(),
      );
    };
    call.mockRejectedValueOnce(new Error('The network dropped.'));
    await issue();
    expect(await screen.findByText('The network dropped.')).toBeTruthy();
    call.mockResolvedValue({ ticket_code: 'T-1' });
    await issue();
    expect(await screen.findByText('T-1')).toBeTruthy();
    await issue();
    await waitFor(() => expect(call).toHaveBeenCalledTimes(3));
    const keys = call.mock.calls.map((sent) => sent[3]?.idempotencyKey);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[0]);
  });

  // A cancelled or finished event's types stay active, but issueTicket refuses to sell them.
  it('sells, with no event picked, only the ticket types of events still on sale', () => {
    answers[EVENTS] = { items: [EVENT], total: 1 };
    answers['entity:TicketType:box-office-sell:'] = {
      items: [
        { id: 'ga', name: 'General', event_id: 'e1', quantity_available: 48, status: 'active' },
        { id: 'old', name: 'Last year', event_id: 'e0', quantity_available: 9, status: 'active' },
      ],
      total: 2,
    };
    renderBoxOffice();
    const options = within(screen.getByRole('combobox', { name: 'Ticket type' }))
      .getAllByRole('option')
      .map((o) => o.textContent);
    expect(options.some((text) => text?.includes('General'))).toBe(true);
    expect(options.some((text) => text?.includes('Last year'))).toBe(false);
  });

  it('keeps the ticket code focused when the till cannot load its ticket types', () => {
    seedEvent();
    failing.add('entity:TicketType:box-office-sell:e1');
    renderBoxOffice('/erp/events/box-office?event=e1');
    expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Ticket code' }));
    expect(screen.getByRole('alert').textContent).toContain('The ticket types could not load');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads.get('entity:TicketType:box-office-sell:e1')).toHaveBeenCalledTimes(1);
  });

  it('offers to show finished sessions when hiding them leaves none', () => {
    seedEvent();
    renderBoxOffice('/erp/events/box-office?event=e1');
    expect(screen.getByRole('link', { name: /Opening talk/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Hide finished sessions' }));
    expect(screen.getByText('No session still to come')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show finished sessions' }));
    expect(screen.getByRole('link', { name: /Opening talk/ })).toBeTruthy();
    expect(document.activeElement).toBe(
      screen.getByRole('switch', { name: 'Hide finished sessions' }),
    );
  });

  it('says the ticket counts failed, with one retry, keeping the code field focused', () => {
    seedEvent();
    failing.add('entity:IssuedTicket:box-office:e1');
    renderBoxOffice('/erp/events/box-office?event=e1');
    expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Ticket code' }));
    expect(screen.getByRole('alert').textContent).toContain('The ticket counts could not load');
    expect(screen.queryByLabelText('Event figures')).toBeNull();
    expect(screen.getByText(/^Could not load the ticket counts\./).textContent).toContain(
      'Offline',
    );
    expect(screen.queryByRole('meter')).toBeNull();
    const retry = screen.getByRole('button', { name: 'Try again' });
    fireEvent.click(retry);
    expect(reloads.get('entity:IssuedTicket:box-office:e1')).toHaveBeenCalledTimes(1);
  });

  it('keeps the last figures when a refresh of the ticket counts fails', () => {
    seedEvent();
    refreshFailing.add('entity:IssuedTicket:box-office:e1');
    renderBoxOffice('/erp/events/box-office?event=e1');
    expect(screen.getByLabelText('Event figures').textContent).toContain('Sold');
    expect(screen.getByRole('meter', { name: 'General' })).toBeTruthy();
    expect(screen.getByText(/^Could not load the latest ticket counts\./)).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Ticket code' }));
  });

  it('reads the sessions of the picked event only', async () => {
    seedEvent();
    renderBoxOffice('/erp/events/box-office?event=e1');
    await loads.get('entity:EventSession:box-office:e1')?.(new AbortController().signal);
    expect(listEntities).toHaveBeenCalledWith(
      'EventSession',
      expect.objectContaining({ filter: { event_id: 'e1' } }),
    );
  });

  it('lets go of an event that is no longer open, in the address and in every panel', () => {
    seedEvent();
    renderBoxOffice('/erp/events/box-office?event=gone');
    expect(screen.getByTestId('search').textContent).toBe('');
    expect(screen.getByText('That event is no longer open', ON_PAGE)).toBeTruthy();
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Event' }).value).toBe('');
    expect(screen.getByRole('heading', { name: /Pick an event/ })).toBeTruthy();
    expect([...loads.keys()].filter((key) => key.includes('gone'))).toEqual([]);
    expect(loads.has('entity:TicketType:box-office-sell:')).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: /Winter fair/ }));
    expect(screen.getByTestId('search').textContent).toBe('?event=e1');
    expect(screen.queryByText('That event is no longer open', ON_PAGE)).toBeNull();
  });

  it('only looks tickets up, on any scan, until the dropped-event notice is closed', () => {
    seedEvent();
    answers['entity:IssuedTicket:code:OTHER1'] = {
      items: [{ id: 't9', ticket_code: 'OTHER1', status: 'issued', event_id: 'e2', name: 'Sam' }],
      total: 1,
    };
    renderBoxOffice('/erp/events/box-office?event=gone');
    fireEvent.change(screen.getByLabelText('Ticket code'), { target: { value: 'OTHER1' } });
    fireEvent.click(screen.getByRole('button', { name: 'Admit' }));
    const checkIn = () =>
      screen
        .getAllByRole<HTMLButtonElement>('button', { name: 'Check in' })
        .find((button) => button.dataset['variant'] === 'good');
    expect(listEntities).not.toHaveBeenCalled();
    expect(callErpFunction).not.toHaveBeenCalled();
    expect(checkIn()?.disabled).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: 'Close notice' }));
    expect(screen.queryByText('That event is no longer open', ON_PAGE)).toBeNull();
    expect(checkIn()?.disabled).toBe(false);
  });

  it('checks scans against the event again once one is picked after a dropped event', async () => {
    seedEvent();
    vi.mocked(listEntities).mockResolvedValue({
      items: [{ id: 't9', ticket_code: 'OTHER1', status: 'issued', event_id: 'e2', name: 'Sam' }],
      total: 1,
      hasMore: false,
    });
    renderBoxOffice('/erp/events/box-office?event=gone');
    fireEvent.click(screen.getByRole('button', { name: /Winter fair/ }));
    fireEvent.change(screen.getByLabelText('Ticket code'), { target: { value: 'OTHER1' } });
    fireEvent.click(screen.getByRole('button', { name: 'Admit' }));
    expect(await screen.findByText(/This ticket is for another event/)).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('keeps an event in the address while the open events are still unknown', () => {
    failing.add(EVENTS);
    renderBoxOffice('/erp/events/box-office?event=e1');
    expect(screen.getByTestId('search').textContent).toBe('?event=e1');
    expect(screen.queryByText('That event is no longer open', ON_PAGE)).toBeNull();
  });

  it('shows a failed events read as the card with a retry', () => {
    failing.add(EVENTS);
    renderBoxOffice();
    expect(screen.getByRole('alert').textContent).toContain('Could not load events');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads.get(EVENTS)).toHaveBeenCalledTimes(1);
  });

  it('disables and labels ticket types outside their sales window', () => {
    seedEvent();
    answers['entity:TicketType:box-office-sell:e1'] = {
      items: [
        {
          id: 'early',
          name: 'Early Bird',
          event_id: 'e1',
          quantity_available: 10,
          sales_start: '2099-01-01T00:00:00Z',
          status: 'active',
        },
        {
          id: 'ended',
          name: 'Presale',
          event_id: 'e1',
          quantity_available: 10,
          sales_end: '2020-01-01T00:00:00Z',
          status: 'active',
        },
        {
          id: 'open',
          name: 'Door',
          event_id: 'e1',
          quantity_available: 10,
          status: 'active',
        },
      ],
      total: 3,
    };
    renderBoxOffice('/erp/events/box-office?event=e1');
    const select = screen.getByRole('combobox', { name: 'Ticket type' }) as HTMLSelectElement;
    const options = within(select).getAllByRole('option') as HTMLOptionElement[];
    const earlyOpt = options.find((o) => o.value === 'early');
    const endedOpt = options.find((o) => o.value === 'ended');
    const openOpt = options.find((o) => o.value === 'open');
    expect(earlyOpt?.disabled).toBe(true);
    expect(earlyOpt?.textContent).toContain('Not on sale yet');
    expect(endedOpt?.disabled).toBe(true);
    expect(endedOpt?.textContent).toContain('Sales ended');
    expect(openOpt?.disabled).toBe(false);
    expect(select.value).toBe('open');
  });

  it('clears the picked ticket type when switching events', () => {
    seedEvent();
    answers[EVENTS] = { items: [EVENT, { ...EVENT, id: 'e2', name: 'Spring fair' }], total: 2 };
    answers['entity:IssuedTicket:box-office:e2'] = { rows: [], capped: false };
    answers['entity:TicketType:box-office:e2'] = { items: [], total: 0 };
    answers['entity:EventSession:box-office:e2'] = { items: [], total: 0 };
    answers['entity:TicketType:box-office-sell:e1'] = {
      items: [
        { id: 'ga', name: 'General', event_id: 'e1', quantity_available: 10, status: 'active' },
        { id: 'vip', name: 'VIP', event_id: 'e1', quantity_available: 5, status: 'active' },
      ],
      total: 2,
    };
    answers['entity:TicketType:box-office-sell:e2'] = {
      items: [
        { id: 'day2-a', name: 'Day 2 A', event_id: 'e2', quantity_available: 5, status: 'active' },
        { id: 'day2-b', name: 'Day 2 B', event_id: 'e2', quantity_available: 5, status: 'active' },
      ],
      total: 2,
    };
    renderBoxOffice('/erp/events/box-office?event=e1');
    const select = () => screen.getByRole('combobox', { name: 'Ticket type' }) as HTMLSelectElement;
    fireEvent.change(select(), { target: { value: 'ga' } });
    expect(select().value).toBe('ga');
    fireEvent.change(screen.getByRole('combobox', { name: 'Event' }), { target: { value: 'e2' } });
    expect(select().value).toBe('');
  });
});
