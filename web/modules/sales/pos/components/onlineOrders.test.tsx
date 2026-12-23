// @vitest-environment happy-dom
import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import type { OnlineOrder } from '../lib/onlineOrders';
import type { ParkedCart } from '../lib/parked';
import { OnlineOrderInHand, OnlineOrdersButton, OnlineOrdersWaiting } from './OnlineOrderNotes';
import { OnlineOrdersSheet } from './OnlineOrdersSheet';
import { onlineOrdersWait, useOnlineOrders, type OnlineOrders } from './useOnlineOrders';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  rows: vi.fn(),
  print: vi.fn(),
  toast: { push: vi.fn() },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  fetchEntitiesById: mocks.rows,
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<object>()),
  useToast: () => mocks.toast,
}));
vi.mock('../lib/hardware/kitchenTicket', () => ({
  kitchenTicketPrint: (ticket: object) => ticket,
  printKitchenTicket: mocks.print,
}));

const order = (extra: Partial<OnlineOrder> = {}): OnlineOrder => ({
  id: 'o1',
  number: 'WEB-7',
  status: 'new',
  order_type: 'takeaway',
  guest_name: 'Nour',
  phone: '0100 555',
  lines: [
    {
      product_id: 'burger',
      name: 'Burger',
      quantity: 2,
      modifiers: [{ id: 'cheese', name: 'Cheese', price_delta: 10 }],
      note: 'No onions',
      gross: 220,
    },
  ],
  currency: 'USD',
  total: 220,
  created_at: new Date().toISOString(),
  ...extra,
});
const list = (...orders: OnlineOrder[]) => ({ open: true, prep_minutes: 25, orders });
const shift = { registerId: 'r1', sessionId: 's1' };

const web = (orders: readonly OnlineOrder[], extra: Partial<OnlineOrders> = {}): OnlineOrders => ({
  orders,
  prepMinutes: 25,
  waiting: orders.filter((o) => o.status === 'new').length,
  shown: true,
  loaded: true,
  error: null,
  reload: vi.fn(),
  ...extra,
});

const parking = (extra: object = {}) =>
  ({
    carts: [],
    busy: false,
    park: vi.fn(),
    drop: vi.fn(),
    resume: vi.fn().mockResolvedValue(undefined),
    bring: vi.fn().mockReturnValue(true),
    ...extra,
  }) as unknown as Parameters<typeof OnlineOrdersSheet>[0]['parking'];

function sheet(props: Partial<Parameters<typeof OnlineOrdersSheet>[0]> = {}) {
  const all = {
    online: true,
    web: web([order()]),
    shift,
    parking: parking(),
    inHand: null,
    onClose: vi.fn(),
    ...props,
  };
  render(<OnlineOrdersSheet {...all} />);
  return all;
}

const press = (name: string | RegExp) => fireEvent.click(screen.getByRole('button', { name }));

function setVisible(state: 'visible' | 'hidden') {
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: state });
  document.dispatchEvent(new Event('visibilitychange'));
}

beforeEach(() => {
  mocks.call.mockResolvedValue({});
  mocks.print.mockResolvedValue(undefined);
  mocks.rows.mockImplementation((entity: string) =>
    Promise.resolve(entity === 'Product' ? [{ id: 'burger', name: 'Burger', price: 100 }] : []),
  );
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
  resetErpResourcesForTests();
  setVisible('visible');
});

describe('the online orders sheet', () => {
  it('accepts an order with the minutes it takes, and prints its ticket', async () => {
    mocks.call.mockResolvedValue({ ticket: { id: 't1' }, items: [{ id: 'i1' }] });
    const { web: orders } = sheet();
    expect(screen.getByText('No onions', { exact: false })).toBeTruthy();
    expect(screen.getByRole('link', { name: '0100 555' }).getAttribute('href')).toBe('tel:0100555');
    const minutes = screen.getByLabelText('Ready in minutes');
    expect(minutes).toHaveProperty('value', '25');
    fireEvent.change(minutes, { target: { value: '0' } });
    expect(screen.getByRole('button', { name: 'Accept' })).toHaveProperty('disabled', true);
    fireEvent.change(minutes, { target: { value: '40' } });
    press('Accept');
    await waitFor(() => expect(mocks.print).toHaveBeenCalledWith({ id: 't1' }, expect.anything()));
    expect(mocks.call).toHaveBeenCalledWith('acceptOnlineOrder', {
      register_id: 'r1',
      session_id: 's1',
      order_id: 'o1',
      minutes: 40,
    });
    expect(orders.reload).toHaveBeenCalled();
  });

  it('keeps the time a guest asked for unless other minutes are typed', async () => {
    sheet({ web: web([order({ wanted_at: new Date().toISOString() })]) });
    press('Accept');
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith(
        'acceptOnlineOrder',
        expect.objectContaining({ minutes: 0 }),
      ),
    );
  });

  it('declines only with a reason, and says when somebody else was first', async () => {
    mocks.call.mockRejectedValue(new Error('Somebody else already dealt with this online order.'));
    const { web: orders } = sheet();
    press('Decline');
    expect(screen.getByRole('button', { name: 'Decline the order' })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.change(screen.getByLabelText('Reason, shown to the guest'), {
      target: { value: ' Out of bread ' },
    });
    press('Decline the order');
    await waitFor(() =>
      expect(mocks.toast.push).toHaveBeenCalledWith(
        'Somebody else already dealt with this online order.',
        'error',
      ),
    );
    expect(mocks.call).toHaveBeenCalledWith(
      'declineOnlineOrder',
      expect.objectContaining({ order_id: 'o1', reason: 'Out of bread' }),
    );
    expect(orders.reload).toHaveBeenCalled();
  });

  it('puts an accepted order in the cart, all of it at the kitchen already', async () => {
    const bring = vi.fn().mockReturnValue(true);
    const accepted = order({ status: 'accepted', kitchen_ticket_id: 't1' });
    const { onClose } = sheet({ web: web([accepted]), parking: parking({ bring }) });
    press('Take payment');
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    const cart = (bring.mock.calls[0] as [ParkedCart])[0];
    expect(cart).toMatchObject({
      registerId: 'r1',
      orderType: 'takeaway',
      ticketIds: ['t1'],
      onlineOrder: { id: 'o1', number: 'WEB-7', total: 220 },
    });
    expect(cart.lines).toHaveLength(1);
    expect(cart.lines[0]).toMatchObject({
      productId: 'burger',
      quantity: 2,
      firedQuantity: 2,
      kitchenNotes: 'No onions',
      modifiers: [{ id: 'cheese', name: 'Cheese', priceDelta: 10 }],
    });
  });

  it('goes back to the cart that has the order instead of making a second one', async () => {
    const kept = { id: 'p9', onlineOrder: { id: 'o1', number: 'WEB-7', total: 220 } };
    const at = parking({ carts: [kept] });
    const { onClose } = sheet({ web: web([order({ status: 'ready' })]), parking: at });
    press('Take payment');
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(at.resume).toHaveBeenCalledWith('p9');
    expect(at.bring).not.toHaveBeenCalled();
  });

  it('stays open when the order cannot be rung up', async () => {
    mocks.rows.mockResolvedValue([]);
    const { onClose } = sheet({ web: web([order({ status: 'ready' })]) });
    press('Take payment');
    await waitFor(() =>
      expect(mocks.toast.push).toHaveBeenCalledWith(
        expect.stringContaining('Burger is no longer sold at this till'),
        'error',
      ),
    );
    expect(onClose).not.toHaveBeenCalled();
  });

  it('only shows the orders to somebody without a till of their own', () => {
    sheet({ shift: null });
    expect(screen.getByText('WEB-7')).toBeTruthy();
    expect(screen.getByText(/Open your own till/)).toBeTruthy();
    for (const name of ['Accept', 'Decline', 'Take payment'])
      expect(screen.queryByRole('button', { name })).toBeNull();
  });

  it('says so when it is offline, empty, or could not be read', () => {
    sheet({ online: false });
    expect(screen.getByText(/need a connection/)).toBeTruthy();
    cleanup();
    sheet({ web: web([]) });
    expect(screen.getByText('No online order is waiting')).toBeTruthy();
    cleanup();
    const failed = sheet({ web: web([], { loaded: false, error: 'Broken' }) });
    expect(screen.getByText(/Broken/)).toBeTruthy();
    press(/Retry|Try again/);
    expect(failed.web.reload).toHaveBeenCalled();
  });
});

describe('useOnlineOrders', () => {
  const settle = () => act(async () => vi.advanceTimersByTimeAsync(0));
  const pass = (ms: number) => act(async () => vi.advanceTimersByTimeAsync(ms));
  const reads = () => mocks.call.mock.calls.length;

  it('looks again by itself and tells of a new order once', async () => {
    vi.useFakeTimers();
    mocks.call.mockResolvedValue(list(order()));
    const { result } = renderHook(() => useOnlineOrders('r1', true));
    await settle();
    expect(result.current).toMatchObject({ waiting: 1, shown: true, prepMinutes: 25 });
    expect(mocks.toast.push).not.toHaveBeenCalled();
    mocks.call.mockResolvedValue(list(order(), order({ id: 'o2' })));
    await pass(20_000);
    expect(reads()).toBe(2);
    expect(mocks.toast.push).toHaveBeenCalledExactlyOnceWith('1 new online order', 'info');
    await pass(20_000);
    expect(reads()).toBe(3);
    expect(mocks.toast.push).toHaveBeenCalledTimes(1);
  });

  it('reads nothing while it is off or out of sight, and at once when it is back', async () => {
    vi.useFakeTimers();
    mocks.call.mockResolvedValue(list());
    const { rerender } = renderHook(({ on }) => useOnlineOrders('r1', on), {
      initialProps: { on: false },
    });
    await pass(60_000);
    expect(reads()).toBe(0);
    rerender({ on: true });
    await settle();
    expect(reads()).toBe(1);
    act(() => setVisible('hidden'));
    await pass(10 * 60_000);
    expect(reads()).toBe(1);
    act(() => setVisible('visible'));
    await settle();
    expect(reads()).toBe(2);
  });

  it('waits longer after each failure and is back to normal after an answer', async () => {
    vi.useFakeTimers();
    mocks.call.mockResolvedValue(list(order()));
    const { result } = renderHook(() => useOnlineOrders('r1', true));
    await settle();
    mocks.call.mockRejectedValue(new Error('down'));
    await pass(20_000);
    expect(reads()).toBe(2);
    expect(result.current.orders).toHaveLength(1);
    await pass(39_000);
    expect(reads()).toBe(2);
    await pass(1_000);
    expect(reads()).toBe(3);
    await pass(79_000);
    expect(reads()).toBe(3);
    mocks.call.mockResolvedValue(list());
    await pass(1_000);
    expect(reads()).toBe(4);
    await pass(20_000);
    expect(reads()).toBe(5);
    expect(onlineOrdersWait(true, 50)).toBe(5 * 60_000);
  });

  it('looks seldom while the page is closed and nothing waits', async () => {
    vi.useFakeTimers();
    mocks.call.mockResolvedValue({ ...list(), open: false });
    const { result } = renderHook(() => useOnlineOrders('r1', true));
    await settle();
    expect(result.current.shown).toBe(false);
    await pass(4 * 60_000);
    expect(reads()).toBe(1);
    await pass(60_000);
    expect(reads()).toBe(2);
  });
});

describe('what the till says about online orders', () => {
  const money = (n: number) => `$${n}`;

  it('counts the new ones on the button, which a till without them does not have', () => {
    const { rerender } = render(<OnlineOrdersButton web={web([order()])} onOpen={vi.fn()} />);
    expect(screen.getByRole('button', { name: 'Online orders, 1 new' })).toBeTruthy();
    rerender(<OnlineOrdersButton web={web([], { shown: false })} onOpen={vi.fn()} />);
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('shows somebody without a till that orders wait', () => {
    const onOpen = vi.fn();
    render(<OnlineOrdersWaiting web={web([order()])} onOpen={onOpen} />);
    expect(screen.getByText('1 online order waiting for an answer')).toBeTruthy();
    press('See online orders');
    expect(onOpen).toHaveBeenCalled();
  });

  it('warns when the sale comes to something else than the guest was told', () => {
    const at = { id: 'o1', number: 'WEB-7', total: 220 };
    const show = (total: number | undefined) => (
      <OnlineOrderInHand order={at} total={total} money={money} onRelease={vi.fn()} />
    );
    const { rerender } = render(show(220));
    expect(screen.queryByText(/was told/)).toBeNull();
    rerender(show(undefined));
    expect(screen.queryByText(/was told/)).toBeNull();
    rerender(show(200));
    expect(screen.getByText(/The guest was told \$220, and this sale comes to \$200/)).toBeTruthy();
  });
});
