// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MAX_PARKED, parkedStorageKey, parkedTitle, type ParkedCart } from './parked';
import { useSaleParking } from './useSaleParking';

const api = vi.hoisted(() => ({
  toast: vi.fn(),
  create: vi.fn(),
  recall: vi.fn(),
  get: vi.fn(),
  server: [] as Record<string, unknown>[],
}));
vi.mock('@linearbits/sdk/ui', () => ({ useToast: () => ({ push: api.toast }) }));
vi.mock('./offlineQueue', () => ({
  captureOfflineQueueScope: () => ({}),
  scopeIsCurrent: () => true,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: api.server }),
}));
vi.mock('./posRegisterApi', () => ({
  createServerParkedOrder: api.create,
  markServerParkedOrderRecalled: api.recall,
  listServerParkedOrders: vi.fn(),
  deleteServerParkedOrder: vi.fn(),
  getServerParkedOrder: api.get,
}));

const line = { key: 'p1', productId: 'p1', name: 'Product', quantity: 1, tax: null };
const cart = (id: string): ParkedCart => ({
  id,
  registerId: 'r1',
  label: id,
  parkedAt: '2026-12-03T00:00:00Z',
  customerId: '',
  customerName: '',
  lines: [line],
  discount: null,
});
const props = () => ({
  registerId: 'r1',
  sessionId: '',
  sale: { lines: [line], discount: null, customerId: '', customerName: '', total: 10 },
  onClear: vi.fn(),
  onRestore: vi.fn(),
});
const originalStorage = window.localStorage;

beforeEach(() => {
  vi.restoreAllMocks();
  const saved = new Map<string, string>();
  Object.defineProperty(window, 'localStorage', {
    configurable: true,
    value: {
      getItem: (key: string) => saved.get(key) ?? null,
      setItem: (key: string, value: string) => saved.set(key, value),
      removeItem: (key: string) => saved.delete(key),
    },
  });
  api.server = [];
  api.toast.mockReset();
  api.create.mockReset().mockResolvedValue({ id: 'server-created' });
  api.recall.mockReset().mockResolvedValue({ id: 'remote' });
  api.get.mockReset();
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  Object.defineProperty(window, 'localStorage', { configurable: true, value: originalStorage });
});

describe('parked sale preservation', () => {
  it('keeps the sale in hand when durable parking fails', async () => {
    const input = props();
    const { result } = renderHook(() => useSaleParking(input));
    vi.spyOn(window.localStorage, 'setItem').mockImplementation(() => {
      throw Error('Quota exceeded');
    });
    await act(() => result.current.park());
    expect(input.onClear).not.toHaveBeenCalled();
    expect(result.current.carts).toHaveLength(0);
  });

  it('parks the table, fired tickets, and coupon with the sale and hands them back on resume', async () => {
    const input = props();
    const table = { id: 'tbl-4', label: 'Table 4', guestCount: 2 };
    const { result } = renderHook(() =>
      useSaleParking({
        ...input,
        sale: { ...input.sale, couponCode: 'SAVE10', table, ticketIds: ['kt-1'] },
      }),
    );
    await act(() => result.current.park());
    expect(input.onClear).toHaveBeenCalledTimes(1);
    const parked = result.current.carts[0];
    expect(parked).toMatchObject({ couponCode: 'SAVE10', table, ticketIds: ['kt-1'] });
    await act(() => result.current.resume(parked!.id));
    expect(input.onRestore).toHaveBeenCalledWith(
      expect.objectContaining({ couponCode: 'SAVE10', table, ticketIds: ['kt-1'] }),
    );
  });

  it('parks the online order a sale pays for, and puts one in hand without losing the sale', async () => {
    const input = props();
    const onlineOrder = { id: 'o1', number: 'WEB-7', total: 220 };
    const { result, rerender } = renderHook(
      (p: Parameters<typeof useSaleParking>[0]) => useSaleParking(p),
      { initialProps: { ...input, sale: { ...input.sale, onlineOrder } } },
    );
    await act(() => result.current.park());
    expect(result.current.carts[0]).toMatchObject({ onlineOrder });
    expect(parkedTitle(result.current.carts[0]!)).toBe('Online WEB-7');

    const next = { ...cart('web'), onlineOrder };
    const bring = () => {
      let done = false;
      act(() => {
        done = result.current.bring(next);
      });
      return done;
    };
    rerender({ ...input, kitchenBusy: true });
    expect(bring()).toBe(false);
    expect(input.onRestore).not.toHaveBeenCalled();
    rerender(input);
    expect(bring()).toBe(true);
    expect(input.onRestore).toHaveBeenCalledExactlyOnceWith(next);
    expect(result.current.carts).toHaveLength(2);

    vi.spyOn(window.localStorage, 'setItem').mockImplementation(() => {
      throw Error('Quota exceeded');
    });
    expect(bring()).toBe(false);
    expect(input.onRestore).toHaveBeenCalledTimes(1);
  });

  it('keeps the exchange credit with the order it pays for', async () => {
    const input = props();
    const exchangeCredit = {
      amount: 40,
      returnId: 'ret-1',
      originalSaleId: 'sale-0',
      returnNumber: 'RET-1',
    };
    const { result } = renderHook(() =>
      useSaleParking({ ...input, sale: { ...input.sale, exchangeCredit } }),
    );
    await act(() => result.current.park());
    await act(() => result.current.resume(result.current.carts[0]!.id));
    expect(input.onRestore).toHaveBeenCalledWith(expect.objectContaining({ exchangeCredit }));
  });

  it("stores the order's table, tickets, and coupon on the server, and nothing extra for a plain sale", async () => {
    api.create.mockImplementation(async (payload: Record<string, unknown>) => ({
      id: payload['id'],
      register_id: payload['registerId'],
      status: 'parked',
      updated_at: 'rev-1',
      cart: payload['cart'],
      order_context: payload['orderContext'] ?? null,
    }));
    const input = { ...props(), sessionId: 'sess-1' };
    const table = { id: 'tbl-4', label: 'Table 4', guestCount: 2 };
    const context = { couponCode: 'SAVE10', table, ticketIds: ['kt-1'] };
    const hospitality = renderHook(() =>
      useSaleParking({ ...input, sale: { ...input.sale, ...context } }),
    );
    await act(() => hospitality.result.current.park());
    expect(api.create).toHaveBeenLastCalledWith(expect.objectContaining({ orderContext: context }));
    expect(hospitality.result.current.carts[0]).toMatchObject(context);
    hospitality.unmount();

    const plain = renderHook(() => useSaleParking(input));
    await act(() => plain.result.current.park());
    expect(api.create.mock.calls.at(-1)?.[0].orderContext).toBeUndefined();
  });

  it('recalls an order parked from another device with its table, tickets, and coupon', async () => {
    const table = { id: 'tbl-4', label: 'Table 4', guestCount: 2 };
    const row = {
      id: 'remote',
      register_id: 'r1',
      status: 'parked',
      updated_at: 'rev-1',
      cart: [line],
      order_context: { couponCode: 'SAVE10', table, ticketIds: ['kt-1', 'kt-2'] },
    };
    api.server = [row];
    api.get.mockResolvedValue(row);
    api.recall.mockResolvedValue({ id: 'remote', status: 'retrieved' });
    const input = props();
    const { result } = renderHook(() => useSaleParking(input));
    await act(async () => {
      await result.current.resume('server:remote');
    });
    expect(api.recall).toHaveBeenCalledWith('remote', 'r1', 'rev-1');
    expect(input.onRestore).toHaveBeenCalledWith(
      expect.objectContaining({ couponCode: 'SAVE10', table, ticketIds: ['kt-1', 'kt-2'] }),
    );
  });

  it('keeps the sale in hand while one of its tickets is on its way to the kitchen', async () => {
    window.localStorage.setItem(parkedStorageKey('r1'), JSON.stringify([cart('saved')]));
    const input = props();
    const { result } = renderHook(() => useSaleParking({ ...input, kitchenBusy: true }));
    await act(() => result.current.park());
    await act(() => result.current.resume('saved'));
    expect(input.onClear).not.toHaveBeenCalled();
    expect(input.onRestore).not.toHaveBeenCalled();
    expect(result.current.carts.map((row) => row.id)).toEqual(['saved']);
    expect(api.toast).toHaveBeenCalledWith(expect.stringContaining('kitchen'), 'info');
  });

  it('refuses a twenty-first cart without dropping the oldest sale', async () => {
    const saved = Array.from({ length: MAX_PARKED }, (_, i) => cart(`saved-${i}`));
    window.localStorage.setItem(parkedStorageKey('r1'), JSON.stringify(saved));
    const input = props();
    const { result } = renderHook(() => useSaleParking(input));
    await act(() => result.current.park());
    expect(input.onClear).not.toHaveBeenCalled();
    expect(result.current.carts.map((row) => row.id)).toEqual(saved.map((row) => row.id));
  });

  it('keeps both carts when persisting a local swap fails', async () => {
    window.localStorage.setItem(parkedStorageKey('r1'), JSON.stringify([cart('saved')]));
    const input = props();
    const { result } = renderHook(() => useSaleParking(input));
    vi.spyOn(window.localStorage, 'setItem').mockImplementation(() => {
      throw Error('Quota exceeded');
    });
    await act(() => result.current.resume('saved'));
    expect(input.onRestore).not.toHaveBeenCalled();
    expect(result.current.carts[0]?.id).toBe('saved');
  });

  it('keeps the sale in hand before recalling a server cart when parking fails', async () => {
    api.server = [{ id: 'remote', cart: [line] }];
    const input = props();
    const { result } = renderHook(() => useSaleParking(input));
    vi.spyOn(window.localStorage, 'setItem').mockImplementation(() => {
      throw Error('Quota exceeded');
    });
    await act(async () => {
      await result.current.resume('server:remote');
    });
    expect(input.onRestore).not.toHaveBeenCalled();
    expect(api.recall).not.toHaveBeenCalled();
  });

  it('persists the cart being swapped out before restoring the parked cart', async () => {
    window.localStorage.setItem(parkedStorageKey('r1'), JSON.stringify([cart('saved')]));
    const input = props();
    input.sale.customerName = 'Current Customer';
    const { result } = renderHook(() => useSaleParking(input));
    await act(() => result.current.resume('saved'));
    expect(input.onRestore).toHaveBeenCalledWith(expect.objectContaining({ id: 'saved' }));
    const saved = JSON.parse(window.localStorage.getItem(parkedStorageKey('r1')) ?? '[]');
    expect(saved).toHaveLength(1);
    expect(saved[0].customerName).toBe('Current Customer');
    expect(saved[0].id).not.toBe('saved');
  });
});
