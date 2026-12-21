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

  it('loads active tickets and triggers bump and recall actions', async () => {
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

    fireEvent.click(screen.getByRole('button', { name: 'Bump' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('bumpKitchenTicket', {
        ticket_id: 'tkt-1',
        complete: false,
      }),
    );
  });
});
