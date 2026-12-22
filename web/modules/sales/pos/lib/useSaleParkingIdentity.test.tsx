// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { useSaleParking } from './useSaleParking';

const api = vi.hoisted(() => ({
  create: vi.fn(),
  get: vi.fn(),
  recall: vi.fn(),
  discard: vi.fn(),
  server: [] as Record<string, unknown>[],
  rows: new Map<string, Record<string, unknown>>(),
  current: true,
}));
vi.mock('@linearbits/sdk/ui', () => ({ useToast: () => ({ push: vi.fn() }) }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: api.server }),
}));
vi.mock('./offlineQueue', () => ({
  captureOfflineQueueScope: () => ({}),
  isLikelyOfflineError: () => false,
  scopeIsCurrent: () => api.current,
}));
vi.mock('./posRegisterApi', () => ({
  createServerParkedOrder: api.create,
  getServerParkedOrder: api.get,
  markServerParkedOrderRecalled: api.recall,
  listServerParkedOrders: vi.fn(),
  deleteServerParkedOrder: api.discard,
}));

const line = { key: 'p1', productId: 'p1', name: 'Product', quantity: 1, tax: null };
const originalStorage = window.localStorage;
const refresh = () => {
  api.server = [...api.rows.values()].filter((row) => row['status'] === 'parked');
};
beforeEach(() => {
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
  api.rows.clear();
  api.current = true;
  api.create.mockReset().mockImplementation(async (input) => {
    if (api.rows.has(input.id)) throw new ErpApiError('Already exists', 409);
    const row = {
      id: input.id,
      register_id: input.registerId,
      session_id: input.sessionId,
      cart: input.cart,
      customer: input.customer,
      cart_discount: input.cartDiscount,
      total: input.total,
      status: 'parked',
      updated_at: '2026-12-03T00:00:00.001Z',
    };
    api.rows.set(input.id, row);
    refresh();
    return row;
  });
  api.get.mockReset().mockImplementation(async (id) => {
    const row = api.rows.get(id);
    if (!row) throw new ErpApiError('Not found', 404);
    return row;
  });
  api.recall.mockReset().mockImplementation(async (id, _register, expected) => {
    const row = api.rows.get(id);
    if (!row || row['status'] !== 'parked' || row['updated_at'] !== expected)
      throw new ErpApiError('Cart changed', 409);
    const recalled = { ...row, status: 'retrieved' };
    api.rows.set(id, recalled);
    refresh();
    return recalled;
  });
  api.discard.mockReset().mockImplementation(async (id) => {
    api.rows.set(id, { ...api.rows.get(id), status: 'voided' });
    refresh();
  });
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  Object.defineProperty(window, 'localStorage', { configurable: true, value: originalStorage });
});

function setup() {
  const sale = { lines: [line], discount: null, customerId: '', customerName: '', total: 10 };
  const input = {
    registerId: 'r1',
    sessionId: 's1',
    sale,
    onClear: vi.fn(() => {
      sale.lines = [];
    }),
    onRestore: vi.fn(),
  };
  return { ...renderHook(() => useSaleParking(input)), input };
}

async function parkOnce(view: ReturnType<typeof setup>) {
  await act(async () => {
    await view.result.current.park();
  });
  view.rerender();
  return view.result.current.carts[0]!.id;
}

describe('one identity per parked sale', () => {
  it('shows one recallable cart after parking once with a confirmed server copy', async () => {
    const view = setup();
    const id = await parkOnce(view);
    expect(api.create).toHaveBeenCalledTimes(1);
    expect(api.create.mock.calls[0]?.[0].id).toBe(id);
    expect(view.result.current.carts).toHaveLength(1);
  });

  it('does not leave a second recallable copy after the parked cart is resumed', async () => {
    const view = setup();
    const id = await parkOnce(view);
    await act(async () => {
      await view.result.current.resume(id);
    });
    view.rerender();
    expect(view.input.onRestore).toHaveBeenCalledTimes(1);
    expect(view.result.current.carts).toHaveLength(0);
    expect(api.recall).toHaveBeenCalledWith(id, 'r1', '2026-12-03T00:00:00.001Z');
  });

  it('verifies an ambiguous create response by its original ID without creating a second order', async () => {
    const create = api.create.getMockImplementation()!;
    api.create.mockImplementationOnce(async (input) => {
      await create(input);
      throw new ErpApiError('Connection lost', 503);
    });
    const view = setup();
    const id = await parkOnce(view);
    expect(view.result.current.carts[0]?.server?.state).toBe('pending');
    await act(async () => {
      await view.result.current.resume(id);
    });
    view.rerender();
    expect(api.create).toHaveBeenCalledTimes(1);
    expect(api.rows.size).toBe(1);
    expect(view.input.onRestore).toHaveBeenCalledTimes(1);
    expect(view.result.current.carts).toHaveLength(0);
  });

  it('retries an uncommitted create with the same persisted identity', async () => {
    api.create.mockRejectedValueOnce(new ErpApiError('Connection lost', 503));
    const view = setup();
    const id = await parkOnce(view);
    await act(async () => {
      await view.result.current.resume(id);
    });
    view.rerender();
    expect(api.create.mock.calls.map((call) => call[0].id)).toEqual([id, id]);
    expect(api.rows.size).toBe(1);
    expect(view.input.onRestore).toHaveBeenCalledTimes(1);
  });

  it('keeps both saved carts and never restores a server cart after an optimistic conflict', async () => {
    const view = setup();
    const id = await parkOnce(view);
    view.input.sale.lines = [line];
    view.input.sale.customerName = 'Current Customer';
    view.rerender();
    api.recall.mockRejectedValueOnce(new ErpApiError('Another cashier recalled this cart', 409));
    await act(async () => {
      await view.result.current.resume(id);
    });
    view.rerender();
    expect(view.input.onRestore).not.toHaveBeenCalled();
    expect(view.result.current.carts).toHaveLength(2);
    expect(view.result.current.carts.some((cart) => cart.customerName === 'Current Customer')).toBe(
      true,
    );
  });

  it('keeps known offline-only carts usable without a server request', async () => {
    vi.stubGlobal('navigator', { onLine: false });
    const view = setup();
    const id = await parkOnce(view);
    expect(view.result.current.carts[0]?.server).toBeUndefined();
    await act(async () => {
      await view.result.current.resume(id);
    });
    expect(api.create).not.toHaveBeenCalled();
    expect(api.get).not.toHaveBeenCalled();
    expect(view.input.onRestore).toHaveBeenCalledTimes(1);
  });

  it('does not recall a cart while its initial creation is still in flight', async () => {
    const create = api.create.getMockImplementation()!;
    let finish!: () => void;
    api.create.mockImplementationOnce(async (input) => {
      await new Promise<void>((resolve) => {
        finish = resolve;
      });
      return create(input);
    });
    const view = setup();
    let pending: Promise<void> | void;
    act(() => {
      pending = view.result.current.park();
    });
    const id = view.result.current.carts[0]!.id;
    act(() => {
      void view.result.current.resume(id);
    });
    expect(api.recall).not.toHaveBeenCalled();
    expect(view.input.onRestore).not.toHaveBeenCalled();
    await act(async () => {
      finish();
      await pending;
    });
    await act(async () => {
      await view.result.current.resume(id);
    });
    expect(view.input.onRestore).toHaveBeenCalledTimes(1);
  });

  it('discards the same server identity and removes its browser copy', async () => {
    const view = setup();
    const id = await parkOnce(view);
    await act(async () => {
      await view.result.current.drop(id);
    });
    view.rerender();
    expect(api.discard).toHaveBeenCalledWith(id, '2026-12-03T00:00:00.001Z');
    expect(api.rows.get(id)?.['status']).toBe('voided');
    expect(view.result.current.carts).toHaveLength(0);
  });

  it('does not restore into a different workspace after server verification', async () => {
    const view = setup();
    const id = await parkOnce(view);
    api.get.mockImplementationOnce(async () => {
      api.current = false;
      return api.rows.get(id);
    });
    await act(async () => {
      await view.result.current.resume(id);
    });
    expect(view.input.onRestore).not.toHaveBeenCalled();
    expect(api.recall).not.toHaveBeenCalled();
  });
});

it('preserves usable local parking after a definitive create rejection', async () => {
  api.create.mockRejectedValue(
    new ErpApiError('Not allowed to create a parked order', 403, 'forbidden'),
  );
  const view = setup();
  const id = await parkOnce(view);
  await act(async () => {
    await view.result.current.resume(id);
  });
  expect(view.input.onRestore).toHaveBeenCalledTimes(1);
  expect(api.get).not.toHaveBeenCalled();
});

it.each([
  [400, 'bad_request'],
  [422, 'validation_error'],
])('keeps an explicitly rejected %s cart local', async (status, code) => {
  api.create.mockRejectedValue(new ErpApiError('Rejected', status as number, code as string));
  const view = setup();
  const id = await parkOnce(view);
  await act(async () => {
    await view.result.current.resume(id);
  });
  expect(view.input.onRestore).toHaveBeenCalledTimes(1);
  expect(api.get).not.toHaveBeenCalled();
});
it.each([
  [0, undefined],
  [403, undefined],
  [408, 'timeout'],
  [409, 'conflict'],
  [500, 'internal_error'],
])('keeps ambiguous %s outcomes pending', async (status, code) => {
  api.create.mockRejectedValue(
    new ErpApiError('Unconfirmed', status as number, code as string | undefined),
  );
  const view = setup();
  const id = await parkOnce(view);
  expect(view.result.current.carts[0]?.server?.state).toBe('pending');
  await act(async () => {
    await view.result.current.resume(id);
  });
  expect(view.input.onRestore).not.toHaveBeenCalled();
});

it('persists a definitive rejection downgrade through remount', async () => {
  api.create.mockRejectedValue(new ErpApiError('Denied', 403, 'forbidden'));
  const view = setup();
  const id = await parkOnce(view);
  view.unmount();
  const restored = setup();
  expect(restored.result.current.carts[0]?.server).toBeUndefined();
  await act(async () => {
    await restored.result.current.resume(id);
  });
  expect(restored.input.onRestore).toHaveBeenCalledTimes(1);
  expect(api.get).not.toHaveBeenCalled();
});

it('keeps the durable pending row if saving the rejection downgrade fails', async () => {
  api.create.mockImplementation(async () => {
    vi.spyOn(window.localStorage, 'setItem').mockImplementation(() => {
      throw Error('Storage blocked');
    });
    throw new ErpApiError('Denied', 403, 'forbidden');
  });
  const view = setup();
  await parkOnce(view);
  expect(view.result.current.carts[0]?.server?.state).toBe('pending');
  expect(view.input.onRestore).not.toHaveBeenCalled();
});
