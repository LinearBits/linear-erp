// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import KdsPage from './KdsPage';

vi.mock('@erp-platform/api/client', async (actual) => {
  const real = await actual<typeof import('@erp-platform/api/client')>();
  return {
    ...real,
    callErpFunction: vi.fn(),
  };
});

const toast = vi.hoisted(() => vi.fn());
vi.mock('@linearbits/sdk/ui', async (actual) => ({
  ...(await actual<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
}));

describe('POS Kitchen Display Page', () => {
  afterEach(cleanup);

  beforeEach(() => {
    resetErpResourcesForTests();
    vi.mocked(callErpFunction).mockReset();
  });

  it('stops polling while the tab is hidden and catches up when it is shown again', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
    try {
      vi.mocked(callErpFunction).mockResolvedValue({ tickets: [] });
      render(
        <MemoryRouter initialEntries={['/erp/pos/kds']}>
          <KdsPage />
        </MemoryRouter>,
      );
      const reads = (n: number) =>
        waitFor(() => expect(callErpFunction).toHaveBeenCalledTimes(n), { interval: 5 });
      const idle = () => act(async () => new Promise((resolve) => setTimeout(resolve, 20)));
      await reads(1);
      await idle();
      act(() => vi.advanceTimersByTime(10_000));
      await reads(2);
      await idle();

      visibility.mockReturnValue('hidden');
      act(() => vi.advanceTimersByTime(60_000));
      await idle();
      expect(callErpFunction).toHaveBeenCalledTimes(2);

      visibility.mockReturnValue('visible');
      act(() => void document.dispatchEvent(new Event('visibilitychange')));
      await reads(3);
    } finally {
      visibility.mockRestore();
      vi.useRealTimers();
    }
  });

  it('finds a late order by its item and offers custom stations from the queue', async () => {
    const tickets = [
      {
        id: 'kt1',
        ticket_number: 'KT-101',
        station: 'salads',
        status: 'new',
        fired_at: new Date(Date.now() - 12 * 60_000).toISOString(),
        items: [{ id: 'i1', product_name: 'Greek salad', quantity: 1, modifiers: [] }],
      },
      {
        id: 'kt2',
        ticket_number: 'KT-102',
        station: 'grill',
        status: 'in_prep',
        fired_at: new Date().toISOString(),
        items: [],
      },
    ];
    vi.mocked(callErpFunction).mockResolvedValue({ tickets });
    render(
      <MemoryRouter>
        <KdsPage />
      </MemoryRouter>,
    );
    expect(await screen.findByRole('button', { name: 'Salads' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Late tickets/ }));
    expect(screen.queryByText('KT-102')).toBeNull();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search tickets' }), {
      target: { value: 'Greek' },
    });
    expect(screen.getByText(/Greek salad/)).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search tickets' }), {
      target: { value: 'KT-102' },
    });
    expect(screen.getByText('No matches for “KT-102”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('KT-102')).toBeTruthy();
  });

  it('stops the wait at service and hides served tickets from the late queue', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({
      tickets: [
        {
          id: 'kt1',
          ticket_number: 'KT-101',
          station: 'bar',
          status: 'served',
          fired_at: '2026-12-26T11:55:00Z',
          served_at: '2026-12-26T12:02:00Z',
          items: [],
        },
      ],
    });
    render(
      <MemoryRouter initialEntries={['/erp/pos/kds?served=1']}>
        <KdsPage />
      </MemoryRouter>,
    );
    expect(await screen.findByText('7m')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Late tickets/ }));
    expect(screen.queryByText('KT-101')).toBeNull();
  });

  it('requires explicit confirmation before cancelling a kitchen ticket', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({
      tickets: [
        {
          id: 'kt1',
          ticket_number: 'KT-101',
          station: 'bar',
          status: 'new',
          fired_at: new Date().toISOString(),
          items: [],
        },
      ],
    });
    render(
      <MemoryRouter>
        <KdsPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }));
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'Keep ticket' }));
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel ticket' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('updateKitchenTicketStatus', {
        ticket_id: 'kt1',
        status: 'cancelled',
      }),
    );
  });

  it('prints a copy of a ticket on its station’s printer, and says why one did not print', async () => {
    let printers: Record<string, string> = { grill: '192.168.1.60:9101' };
    const sent: Record<string, unknown>[] = [];
    vi.mocked(callErpFunction).mockImplementation(async (name, body) => {
      if (name === 'getActiveKitchenTickets') {
        return {
          tickets: [
            {
              id: 'kt-1',
              ticket_number: 'KT-0001',
              register_id: 'r1',
              table_label: 'Table 4',
              order_type: 'dine_in',
              guest_count: 2,
              course: 'main',
              status: 'new',
              station: 'grill',
              notes: '',
              fired_by_name: 'Mona',
              fired_at: new Date().toISOString(),
              items: [
                {
                  id: 'i1',
                  product_id: 'p1',
                  product_name: 'Steak',
                  quantity: 2,
                  seat_number: 1,
                  course: 'main',
                  modifiers: [{ id: 'm1', name: 'Rare' }],
                  kitchen_notes: 'No salt',
                  status: 'new',
                },
              ],
            },
          ],
        };
      }
      if (name === 'getPosTerminalConfig')
        return { company_settings: { kitchen_printers: printers } };
      if (name === 'printToShopPrinter') sent.push(body as Record<string, unknown>);
      return {};
    });
    render(
      <MemoryRouter initialEntries={['/erp/pos/kds']}>
        <KdsPage />
      </MemoryRouter>,
    );
    expect(await screen.findByText(/Dine in/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Print ticket KT-0001' }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0]).toMatchObject({ host: '192.168.1.60', port: 9101 });
    const paper = atob(String(sent[0]?.['data']));
    for (const text of [
      '*** COPY ***',
      'GRILL',
      'KT-0001',
      'Table 4',
      '2 x Steak',
      '+ Rare',
      '! No salt',
    ])
      expect(paper).toContain(text);

    // Without a printer of its own it falls back to this device's, which has none.
    printers = {};
    fireEvent.click(screen.getByRole('button', { name: 'Print ticket KT-0001' }));
    await waitFor(() =>
      expect(toast).toHaveBeenLastCalledWith(
        'Ticket KT-0001 did not print: no receipt printer is connected to this device.',
        'error',
      ),
    );
  });

  it('loads active tickets and moves one to its next step', async () => {
    vi.mocked(callErpFunction).mockImplementation(async (name) => {
      if (name === 'getActiveKitchenTickets') {
        return {
          tickets: [
            {
              id: 'tkt-1',
              ticket_number: 'KDS-101',
              table_label: 'Table 4',
              guest_count: 2,
              course: 'main',
              status: 'in_prep',
              station: 'kitchen',
              notes: 'VIP booth',
              fired_by_name: 'Nadia',
              fired_at: new Date().toISOString(),
              items: [
                {
                  id: 'it-1',
                  product_id: 'p1',
                  product_name: 'Grilled Salmon',
                  quantity: 2,
                  seat_number: 1,
                  course: 'main',
                  modifiers: [{ id: 'm1', name: 'Lemon Butter', price_delta: 2 }],
                  kitchen_notes: 'No capers',
                  status: 'in_prep',
                },
              ],
            },
          ],
        };
      }
      return { ticket: { id: 'tkt-1', status: 'ready' } };
    });

    render(
      <MemoryRouter initialEntries={['/erp/pos/kds']}>
        <KdsPage />
      </MemoryRouter>,
    );

    expect(await screen.findByText('Table 4')).toBeTruthy();
    expect(screen.getByText(/Grilled Salmon/)).toBeTruthy();
    expect(screen.getByText(/\+ Lemon Butter/)).toBeTruthy();
    expect(screen.getByText(/Note: No capers/)).toBeTruthy();
    expect(screen.getByText(/· Kitchen · Main/)).toBeTruthy();
    expect(screen.getByText('In prep')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Mark ready' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('bumpKitchenTicket', {
        ticket_id: 'tkt-1',
        complete: false,
      }),
    );
  });

  it('says when a refresh fails and keeps the tickets, with the wait still counting', async () => {
    vi.useFakeTimers({
      toFake: ['setInterval', 'clearInterval', 'Date'],
      now: Date.parse('2026-12-26T12:00:00Z'),
    });
    try {
      let down = false;
      vi.mocked(callErpFunction).mockImplementation(async () => {
        if (down) throw new Error('The server did not answer.');
        return {
          tickets: [
            {
              id: 'kt-1',
              ticket_number: 'KT-0001',
              table_label: 'Table 4',
              status: 'new',
              station: 'grill',
              course: 'main',
              fired_at: '2026-12-26T11:55:00Z',
              items: [],
            },
          ],
        };
      });
      render(
        <MemoryRouter initialEntries={['/erp/pos/kds']}>
          <KdsPage />
        </MemoryRouter>,
      );
      expect(await screen.findByText('5m')).toBeTruthy();
      down = true;
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 20));
        vi.advanceTimersByTime(6 * 60_000);
      });
      expect(await screen.findByText(/Could not load the latest tickets/)).toBeTruthy();
      expect(screen.getByText('Table 4')).toBeTruthy();
      expect(screen.getByText('11m')).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it('names the chosen station when it has no tickets, and Escape leaves full screen', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({ tickets: [] });
    render(
      <MemoryRouter initialEntries={['/erp/pos/kds']}>
        <KdsPage />
      </MemoryRouter>,
    );
    expect(await screen.findByText('No open kitchen tickets')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Bar' }));
    expect(await screen.findByText('No tickets for Bar')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all stations' }));
    expect(await screen.findByText('No open kitchen tickets')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Full screen' }));
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.getByRole('button', { name: 'Full screen' })).toBeTruthy();
  });
});
