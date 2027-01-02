// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { formatDate } from '@erp/kit/format';
import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';

type Read = { data: unknown; error: string | null };
const board: Read = {
  data: {
    items: [
      {
        id: 'q1',
        request_number: 'RMA-1',
        customer_name: 'Ada',
        reason: 'Cracked lid',
        priority: 'high',
        status: 'submitted',
        requested_at: '2026-11-28',
      },
    ],
    totals: { draft: 0, submitted: 1, approved: 4, rejected: 1 },
  },
  error: null,
};
const refunds: Read = {
  data: {
    items: [
      {
        id: 'r1',
        return_number: 'RET-1',
        sale_id: 's1',
        total: 40,
        restocking_fee: 2,
        payment_method_refunded: 'card',
        return_date: '2026-11-27',
      },
    ],
    total: 1,
  },
  error: null,
};
const pending: Read = {
  data: {
    items: [
      {
        payment_id: 'pay1',
        return_number: 'RET-7',
        amount: 25,
        payment_method: 'card',
      },
      {
        payment_id: 'pay2',
        return_number: 'RET-8',
        amount: 15,
        payment_method: 'card',
      },
    ],
    total: 2,
  },
  error: null,
};
const initial = {
  board: { ...board },
  refunds: { ...refunds },
  pending: { ...pending },
};

const reload = vi.fn();
const callErpFunction = vi.fn();
const announce = vi.hoisted(() => vi.fn());
const loaders = vi.hoisted(() => new Map<string, (signal: AbortSignal) => unknown>());
const denied = vi.hoisted(() => new Set<string>());
const metricsWindow = vi.hoisted(() => ({ current: undefined as unknown }));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce,
}));
const readFor = (key: string | null): Read | null =>
  key === null
    ? null
    : key.startsWith('entity:RmaRequest:')
      ? board
      : key.startsWith('entity:Return:')
        ? refunds
        : key.startsWith('fn:listPendingRefunds')
          ? pending
          : {
              data: { total_count: 9, total_amount: 300, window: metricsWindow.current },
              error: null,
            };

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null, loader: (signal: AbortSignal) => unknown) => {
    if (key) loaders.set(key, loader);
    const read = readFor(key);
    return {
      data: read?.data,
      error: read?.error ?? null,
      loading: false,
      reload,
      updatedAt: read?.data ? Date.now() - 60_000 : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
  listEntities: vi.fn(),
  fetchEntitiesById: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({
    data: { enabledModules: new Set(['returns', 'rma']) },
  }),
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({
  useErpViewer: () => ({}),
  useActionAvailable: () => () => true,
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
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import ReturnsHubPage from './ReturnsHubPage';

afterEach(() => {
  cleanup();
  reload.mockClear();
  callErpFunction.mockReset();
  announce.mockClear();
  denied.clear();
  metricsWindow.current = undefined;
  Object.assign(board, initial.board);
  Object.assign(refunds, initial.refunds);
  Object.assign(pending, initial.pending);
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

const page = () => (
  <MemoryRouter initialEntries={['/erp/returns']}>
    <ReturnsHubPage />
  </MemoryRouter>
);

function openSettle(label = 'RET-7') {
  const list = screen.getByRole('list', { name: 'Pending external refunds' });
  const row = within(list).getByText(label).closest('li');
  if (!row) throw new Error(`no ${label} row`);
  fireEvent.click(within(row).getByRole('button', { name: 'Mark refunded manually' }));
  return screen.getByRole('dialog', { name: 'Mark pending refund settled' });
}

describe('ReturnsHubPage', () => {
  it('switches currencies and narrows the latest returns to a selected payback method', () => {
    metricsWindow.current = {
      count: 302,
      refunded: 500,
      voided: 203,
      by_currency: [
        {
          currency: 'USD',
          count: 301,
          refunded: 470,
          restocking_fees: 1,
          by_method: [{ method: 'card', amount: 470, count: 301 }],
        },
        {
          currency: 'EUR',
          count: 1,
          refunded: 30,
          restocking_fees: 2,
          by_method: [{ method: 'cash', amount: 30, count: 1 }],
        },
      ],
    };
    refunds.data = {
      items: [
        {
          id: 'r1',
          return_number: 'RET-1',
          total: 25,
          raw_payload: { currency: 'USD' },
          payment_method_refunded: 'card',
        },
        {
          id: 'r2',
          return_number: 'RET-2',
          total: 30,
          raw_payload: { currency: 'EUR' },
          payment_method_refunded: 'cash',
        },
        {
          id: 'r3',
          return_number: 'RET-3',
          total: 10,
          raw_payload: { currency: 'EUR' },
          payment_method_refunded: 'cash',
          voided: true,
        },
      ],
      total: 505,
    };
    render(page());
    const figures = screen.getByLabelText('Returns figures');
    expect(within(figures).getByText('203')).toBeTruthy();
    expect(within(figures).getByText('$470.00')).toBeTruthy();
    expect(within(figures).queryByText('$500.00')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Refund currency' }), {
      target: { value: 'EUR' },
    });
    expect(within(figures).getByText('€30.00')).toBeTruthy();
    const recent = screen.getByRole('list', { name: 'Latest returns' });
    expect(within(recent).queryByText('RET-1')).toBeNull();
    expect(within(recent).getByText('RET-3')).toBeTruthy();
    fireEvent.change(
      screen.getByRole('combobox', { name: 'Filter latest returns by payback method' }),
      { target: { value: 'cash' } },
    );
    expect(within(recent).queryByText('RET-3')).toBeNull();
    expect(within(recent).getByText('RET-2')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear Cash filter' }));
    expect(within(recent).getByText('RET-3')).toBeTruthy();
  });

  it('resolves missing return currencies from readable sales only', async () => {
    vi.mocked(listEntities).mockResolvedValue({
      items: [
        { id: 'r1', sale_id: 's1', raw_payload: {} },
        { id: 'r2', sale_id: 's2', raw_payload: { currency: 'USD' } },
        { id: 'r3', sale_id: 's3' },
      ],
      total: 3,
      page: 1,
      size: 200,
      hasMore: false,
    });
    vi.mocked(fetchEntitiesById).mockResolvedValue([{ id: 's1', currency: 'EUR' }]);
    render(page());
    const [, load] = [...loaders].find(([name]) => name.startsWith('entity:Return:')) ?? [];
    const signal = new AbortController().signal;
    const result = await load?.(signal);
    expect(fetchEntitiesById).toHaveBeenCalledWith('Sale', ['s1', 's3'], signal, [
      'id',
      'currency',
    ]);
    expect(result).toMatchObject({
      items: [
        { id: 'r1', currency: 'EUR' },
        { id: 'r2', raw_payload: { currency: 'USD' } },
        { id: 'r3' },
      ],
    });
    refunds.data = result;
    metricsWindow.current = {
      count: 3,
      by_currency: [
        { currency: 'USD', count: 1 },
        { currency: 'EUR', count: 2 },
      ],
    };
    cleanup();
    render(page());
    expect(
      screen.getByRole('list', { name: 'Latest returns' }).querySelectorAll('li'),
    ).toHaveLength(1);
    fireEvent.change(screen.getByRole('combobox', { name: 'Refund currency' }), {
      target: { value: '' },
    });
    expect(
      within(screen.getByRole('list', { name: 'Latest returns' })).getByText(
        /currency unavailable/,
      ),
    ).toBeTruthy();
    expect(
      screen.getByRole('list', { name: 'Latest returns' }).querySelectorAll('li'),
    ).toHaveLength(1);
  });

  it("reads returns from the viewer's midnight on the window's first day", async () => {
    vi.mocked(listEntities).mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      size: 200,
      hasMore: false,
    });
    render(page());
    const [key, load] = [...loaders].find(([name]) => name.startsWith('entity:Return:')) ?? [];
    const [year = 0, month = 0, day = 0] = (key?.match(/\d{4}-\d{2}-\d{2}/)?.[0] ?? '')
      .split('-')
      .map(Number);
    expect(load).toBeDefined();
    await load?.(new AbortController().signal);
    expect(vi.mocked(listEntities).mock.lastCall?.[1]?.filter).toEqual({
      created_at: { $gte: new Date(year, month - 1, day).toISOString() },
    });
  });

  it('shows the figures, the RMA board, and the latest returns with their days', () => {
    render(page());
    expect(screen.getByLabelText('Returns figures')).toBeTruthy();
    expect(screen.getAllByRole('button', { name: /^New RMA/ })).toHaveLength(1);
    const card = document.querySelector('[data-board-card="q1"]');
    expect(card?.textContent).toContain('RMA-1');
    expect(card?.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-28');
    const latest = screen.getByRole('list', { name: 'Latest returns' });
    expect(latest.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-27');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect(
      screen.getByRole('button', { name: 'New RMA request' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
  });

  it('offers a retry when the returns could not be read', () => {
    refunds.data = undefined;
    refunds.error = 'The server is away.';
    render(page());
    const alert = screen
      .getAllByRole('alert')
      .find((node) => node.textContent?.includes('Could not load returns.'));
    if (!alert) throw new Error('no returns failure');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
    expect(screen.queryByRole('list', { name: 'Latest returns' })).toBeNull();
  });

  it('keeps the returns on screen and says so quietly when a refresh fails', () => {
    refunds.error = 'The server is away.';
    render(page());
    const failed = screen
      .getAllByRole('status')
      .find((node) => node.textContent?.includes('Could not load returns.'));
    if (!failed) throw new Error('no refresh failure');
    expect(
      screen.queryAllByRole('alert').some((n) => n.textContent?.includes('Could not load')),
    ).toBe(false);
    expect(screen.getByRole('list', { name: 'Latest returns' })).toBeTruthy();
    expect(announce).toHaveBeenCalledWith('Could not load returns. The server is away.', 'polite', {
      merge: true,
    });
    fireEvent.click(within(failed).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('keeps the board and says so quietly when its refresh fails', () => {
    board.error = 'Timed out';
    render(page());
    expect(document.querySelector('[data-board-card="q1"]')).toBeTruthy();
    expect(
      screen.queryAllByRole('alert').some((n) => n.textContent?.includes('Could not load')),
    ).toBe(false);
    expect(announce).toHaveBeenCalledWith('Could not load RMA requests. Timed out', 'polite', {
      merge: true,
    });
  });

  it('keeps the pending refunds and says so quietly when their refresh fails', () => {
    pending.error = 'Timed out';
    render(page());
    const section = screen.getByRole('region', {
      name: /^Pending external refunds/,
    });
    const failed = within(section)
      .getAllByRole('status')
      .find((node) => node.textContent?.includes('Could not load pending external refunds.'));
    if (!failed) throw new Error('no refresh failure');
    expect(within(section).getByRole('list', { name: 'Pending external refunds' })).toBeTruthy();
    expect(
      screen.queryAllByRole('alert').some((n) => n.textContent?.includes('Could not load')),
    ).toBe(false);
    expect(announce).toHaveBeenCalledWith(
      'Could not load pending external refunds. Timed out',
      'polite',
      { merge: true },
    );
    fireEvent.click(within(failed).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('says a refresh of pending refunds failed even when none were pending', () => {
    pending.data = { items: [], total: 0 };
    pending.error = 'Timed out';
    render(page());
    expect(screen.queryByRole('region', { name: /^Pending external refunds/ })).toBeNull();
    expect(
      screen
        .getAllByRole('status')
        .some((node) => node.textContent?.includes('Could not load pending external refunds.')),
    ).toBe(true);
  });

  it('shows a request’s written day on its card in every zone', () => {
    const current = board.data as { items: Record<string, unknown>[] };
    board.data = {
      ...current,
      items: current.items.map((item) => ({
        ...item,
        requested_at: '2026-11-28T00:00:00Z',
      })),
    };
    render(page());
    const day = document.querySelector('[data-board-card="q1"] time');
    expect(day?.getAttribute('dateTime')).toBe('2026-11-28');
    expect(day?.textContent).toBe(formatDate('2026-11-28'));
  });

  it('says when the figures were read only once every read has landed', () => {
    board.data = undefined;
    render(page());
    expect(screen.queryByText(/^Updated/)).toBeNull();
  });

  it('asks why before rejecting a request, focusing the reason when it is left blank', () => {
    render(page());
    const card = document.querySelector('[data-board-card="q1"]');
    if (!(card instanceof HTMLElement)) throw new Error('no card');
    fireEvent.change(within(card).getByRole('combobox', { name: 'Move to another stage' }), {
      target: { value: 'rejected' },
    });
    fireEvent.click(within(card).getByRole('button', { name: 'Move' }));
    const sheet = screen.getByRole('dialog', { name: 'Reject RMA-1' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Reject' }));
    const reason = within(sheet).getByRole('textbox', {
      name: 'Why it is rejected',
    });
    expect(reason.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(reason);
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('gives a moved card the focus back in its new column', async () => {
    callErpFunction.mockResolvedValue({});
    const { rerender } = render(page());
    const card = document.querySelector('[data-board-card="q1"]');
    if (!(card instanceof HTMLElement)) throw new Error('no card');
    fireEvent.change(within(card).getByRole('combobox', { name: 'Move to another stage' }), {
      target: { value: 'approved' },
    });
    const move = within(card).getByRole('button', { name: 'Move' });
    move.focus();
    fireEvent.click(move);
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('approveRmaRequest', {
        id: 'q1',
      }),
    );
    move.blur();
    const current = board.data as { items: Record<string, unknown>[] };
    board.data = {
      ...current,
      items: current.items.map((item) => ({ ...item, status: 'approved' })),
    };
    rerender(page());
    const moved = document.querySelector('[data-board-card="q1"]');
    expect(moved?.getAttribute('data-card-column')).toBe('approved');
    expect(document.activeElement).toBe(moved?.querySelector('a'));
  });

  it('totals every return in the window from the server, not the rows it lists', async () => {
    metricsWindow.current = {
      count: 412,
      refunded: 98765,
      restocking_fees: 321,
      by_method: [{ method: 'store_credit', amount: 98765, count: 412 }],
    };
    loaders.clear();
    render(page());
    const figures = screen.getByLabelText('Returns figures');
    expect(within(figures).getByText(/98,765/)).toBeTruthy();
    expect(within(figures).getByText(/412 returns/)).toBeTruthy();
    expect(screen.getByRole('list', { name: 'Refunds by payback method' }).textContent).toContain(
      'Store credit',
    );
    expect(screen.queryByText(/From the latest/)).toBeNull();
    const [key, load] = [...loaders].find(([name]) => name.startsWith('fn:getReturnMetrics')) ?? [];
    expect(key).toMatch(/\d{4}-\d{2}-\d{2}$/);
    await load?.(new AbortController().signal);
    expect(callErpFunction.mock.lastCall?.[0]).toBe('getReturnMetrics');
    expect(callErpFunction.mock.lastCall?.[1]).toEqual({ from: expect.stringMatching(/T/) });
  });

  it('leaves out refunds owed by a terminal for someone who may not settle them', () => {
    denied.add('sales:void');
    loaders.clear();
    render(page());
    expect(screen.queryByRole('list', { name: 'Pending external refunds' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Mark refunded manually' })).toBeNull();
    expect(screen.queryByText('Could not load pending external refunds.')).toBeNull();
    expect([...loaders.keys()].some((key) => key.startsWith('fn:listPendingRefunds'))).toBe(false);
  });

  it('says how many of the pending refunds it lists when there are more', () => {
    pending.data = { ...(pending.data as object), total: 40 };
    render(page());
    const section = screen.getByRole('region', {
      name: /^Pending external refunds/,
    });
    expect(within(section).getByText('Showing 2 of 40 pending refunds')).toBeTruthy();
  });

  it('offers to settle by hand only a refund the card did not get', () => {
    const refund = { amount: 25, payment_method: 'prepaid_order' };
    pending.data = {
      items: [
        { ...refund, payment_id: 'p1', return_number: 'RET-1', card_refund: 'sending' },
        { ...refund, payment_id: 'p2', return_number: 'RET-2', card_refund: 'unsure' },
        {
          ...refund,
          payment_id: 'p3',
          return_number: 'RET-3',
          card_refund: 'refused',
          card_problem: 'Stripe refused the refund.',
        },
      ],
      total: 3,
    };
    render(page());
    const rows = within(
      screen.getByRole('list', { name: 'Pending external refunds' }),
    ).getAllByRole('listitem');
    const byHand = (row: HTMLElement) =>
      within(row).queryByRole('button', { name: 'Mark refunded manually' });
    expect(byHand(rows[0]!)).toBeNull();
    expect(byHand(rows[1]!)).toBeNull();
    expect(within(rows[1]!).getByText(/may already be on its way/)).toBeTruthy();
    expect(byHand(rows[2]!)).toBeTruthy();
    expect(within(rows[2]!).getByText('Stripe refused the refund.')).toBeTruthy();
  });

  it('asks for the reference on its own field before settling a refund', () => {
    render(page());
    const sheet = openSettle();
    fireEvent.click(within(sheet).getByRole('button', { name: 'Confirm manual refund' }));
    const reference = within(sheet).getByRole('textbox', {
      name: 'External refund reference',
    });
    expect(reference.getAttribute('aria-invalid')).toBe('true');
    expect(reference.getAttribute('aria-required')).toBe('true');
    expect(document.activeElement).toBe(reference);
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('asks before closing a settle form with something typed in it', () => {
    render(page());
    const sheet = openSettle();
    fireEvent.change(within(sheet).getByRole('textbox', { name: 'External refund reference' }), {
      target: { value: 'TXN-1' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('dialog', { name: 'Mark pending refund settled' })).toBeNull();
  });

  it('settles a refund and puts focus on the next one once the list is read again', async () => {
    callErpFunction.mockResolvedValue({});
    const { rerender } = render(page());
    const sheet = openSettle();
    fireEvent.change(within(sheet).getByRole('textbox', { name: 'External refund reference' }), {
      target: { value: 'TXN-1' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Confirm manual refund' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('markPendingRefundManual', {
        payment_id: 'pay1',
        reference: 'TXN-1',
        note: undefined,
      }),
    );
    await waitFor(() => expect(reload).toHaveBeenCalled());
    const first = within(
      screen.getByRole('list', { name: 'Pending external refunds' }),
    ).getAllByRole('button', { name: 'Mark refunded manually' })[0];
    first?.focus();
    pending.data = {
      items: [{ payment_id: 'pay2', return_number: 'RET-8', amount: 15 }],
      total: 1,
    };
    first?.blur();
    rerender(page());
    const next = within(screen.getByRole('list', { name: 'Pending external refunds' })).getByRole(
      'button',
      { name: 'Mark refunded manually' },
    );
    expect(document.activeElement).toBe(next);

    pending.data = { items: [], total: 0 };
    next.blur();
    rerender(page());
    expect(screen.getByText('No refunds are waiting')).toBeTruthy();
    const section = screen.getByRole('region', {
      name: /^Pending external refunds/,
    });
    expect(section.contains(document.activeElement)).toBe(true);
    expect(document.activeElement?.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('leaves focus alone when the viewer clicked away before a row left the list', () => {
    const { rerender } = render(page());
    const first = within(
      screen.getByRole('list', { name: 'Pending external refunds' }),
    ).getAllByRole('button', { name: 'Mark refunded manually' })[0];
    first?.focus();
    fireEvent.pointerDown(document.body);
    first?.blur();
    pending.data = {
      items: [{ payment_id: 'pay2', return_number: 'RET-8', amount: 15 }],
      total: 1,
    };
    rerender(page());
    expect(document.activeElement).toBe(document.body);
  });

  it('fetches raw_payload on RMA board requests and renders stored eligibility policy summary', async () => {
    const current = board.data as { items: Record<string, unknown>[] };
    board.data = {
      ...current,
      items: current.items.map((item) => ({
        ...item,
        raw_payload: {
          eligibility_policy: {
            restocking_fee_pct: 10,
            resolution: 'refund',
            reason: 'opened_restocking',
          },
        },
      })),
    };
    loaders.clear();
    render(page());
    const card = document.querySelector('[data-board-card="q1"]');
    expect(card?.textContent).toContain('10% restocking · Refund');

    const loader = loaders.get('entity:RmaRequest:returns-hub-board');
    expect(loader).toBeDefined();
    await loader?.(new AbortController().signal);
    expect(listEntities).toHaveBeenCalledWith(
      'RmaRequest',
      expect.objectContaining({
        fields: expect.arrayContaining(['raw_payload']),
      }),
    );
  });
});
