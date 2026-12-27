// @vitest-environment happy-dom
import { useState } from 'react';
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
import { useSaleParking } from '../lib/useSaleParking';
import { useScanToSale } from './useScanToSale';
import type { CartLine } from '../lib/cart';
import type { ParkedCart } from '../lib/parked';
import type { PickedItem } from './ProductSearch';

const mocks = vi.hoisted(() => ({
  scan: null as null | ((s: string) => void),
  lookup: vi.fn(),
  get: vi.fn(),
  entity: vi.fn(),
  variants: vi.fn(),
  rows: [] as Array<Record<string, unknown>>,
  toast: vi.fn(),
  recall: vi.fn(),
}));
vi.mock('@linearbits/sdk/ui', () => ({ useToast: () => ({ push: mocks.toast }) }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({ data: mocks.rows, loading: false, error: null }),
  invalidateErpResources: vi.fn(),
}));
vi.mock('../lib/offlineQueue', () => ({
  captureOfflineQueueScope: () => ({ accountId: 'a', tenantId: 't', companyId: 'c' }),
  isLikelyOfflineError: () => false,
  scopeIsCurrent: () => true,
}));
vi.mock('../lib/posRegisterApi', () => ({
  getServerParkedOrder: mocks.get,
  listServerParkedOrders: vi.fn(),
  createServerParkedOrder: vi.fn(),
  markServerParkedOrderRecalled: mocks.recall,
  deleteServerParkedOrder: vi.fn(),
}));
vi.mock('../lib/posApi', () => ({ lookupCode: mocks.lookup }));
vi.mock('@erp-platform/api/client', () => ({ getEntity: mocks.entity }));
vi.mock('./ProductSearch', () => ({ variantsOf: mocks.variants }));
vi.mock('../lib/useTillDevice', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/useTillDevice')>()),
  useWedgeScanner: (cb: (code: string) => void) => {
    mocks.scan = cb;
  },
}));
function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}
const line = (id: string): CartLine => ({
  key: id,
  productId: id,
  name: id,
  quantity: 1,
  tax: null,
});
const row = {
  id: 'remote',
  register_id: 'reg',
  status: 'parked',
  updated_at: '2026-12-03T00:00:00Z',
  name: 'Remote',
  cart: [line('remote-product')],
  total: 20,
  session_id: 's',
};
beforeEach(() => {
  localStorage.clear();
  vi.resetAllMocks();
  mocks.rows = [row];
  mocks.variants.mockResolvedValue([]);
  mocks.entity.mockResolvedValue({ id: 'late-product', name: 'Late product' });
  mocks.recall.mockResolvedValue({ ...row, status: 'retrieved' });
});
afterEach(cleanup);
it.each(['get', 'claim'])(
  'does not lose a barcode scan that completes during remote recall %s',
  async (window) => {
    const lookup = deferred<unknown>();
    const get = deferred<unknown>();
    const claim = deferred<unknown>();
    mocks.lookup.mockReturnValue(lookup.promise);
    mocks.get.mockReturnValue(window === 'get' ? get.promise : Promise.resolve(row));
    if (window === 'claim') mocks.recall.mockReturnValue(claim.promise);
    const { result } = renderHook(() => {
      const [lines, setLines] = useState<readonly CartLine[]>([line('active-product')]);
      const parking = useSaleParking({
        registerId: 'reg',
        sessionId: 's',
        sale: { lines, discount: null, customerId: '', customerName: '', total: 10 },
        onClear: () => setLines([]),
        onRestore: (cart: ParkedCart) => setLines(cart.lines),
      });
      useScanToSale({
        enabled: !parking.busy,
        onScanned: () => {},
        onItem: ({ product }: PickedItem) =>
          setLines((prev) => [...prev, line(String(product.id))]),
        onCustomer: () => {},
      });
      return { parking, lines };
    });
    act(() => mocks.scan!('barcode'));
    let resumed!: Promise<void>;
    act(() => {
      resumed = result.current.parking.resume('server:remote');
    });
    expect(result.current.parking.busy).toBe(true);
    if (window === 'claim') await waitFor(() => expect(mocks.recall).toHaveBeenCalled());
    await act(async () => {
      lookup.resolve({ matches: [{ entityType: 'product', entityId: 'late-product' }] });
    });
    expect(result.current.lines.map((x) => x.productId)).not.toContain('late-product');
    expect(mocks.toast).toHaveBeenCalledWith(
      expect.stringContaining('Scan the item again'),
      'warn',
    );
    await act(async () => {
      get.resolve(row);
      claim.resolve({ ...row, status: 'retrieved' });
      await resumed;
    });
    const all = [...result.current.lines, ...result.current.parking.carts.flatMap((x) => x.lines)];
    expect(all.map((x) => x.productId)).not.toContain('late-product');
    expect(all.map((x) => x.productId)).toContain('active-product');
    expect(result.current.lines.map((x) => x.productId)).toEqual(['remote-product']);
  },
);

it.each(['lookup', 'product', 'variant', 'variants', 'customer'])(
  'invalidates %s results across disable and re-enable',
  async (stage) => {
    const pending = deferred<unknown>();
    const onItem = vi.fn();
    const onCustomer = vi.fn();
    const match = {
      matches: [
        {
          entityType:
            stage === 'customer' ? 'customer' : stage === 'variant' ? 'variant' : 'product',
          entityId: stage === 'variant' ? 'variant-id' : 'product-id',
          product_id: 'product-id',
        },
      ],
    };
    mocks.lookup.mockResolvedValue(match);
    if (stage === 'lookup' || stage === 'customer') mocks.lookup.mockReturnValue(pending.promise);
    if (stage === 'product') mocks.entity.mockReturnValue(pending.promise);
    if (stage === 'variant')
      mocks.entity.mockResolvedValueOnce({ id: 'product-id' }).mockReturnValueOnce(pending.promise);
    if (stage === 'variants') mocks.variants.mockReturnValue(pending.promise);
    const { rerender } = renderHook(
      ({ enabled }) => useScanToSale({ enabled, onItem, onCustomer, onScanned: () => {} }),
      { initialProps: { enabled: true } },
    );
    act(() => mocks.scan!('code'));
    if (stage === 'product') await waitFor(() => expect(mocks.entity).toHaveBeenCalledTimes(1));
    if (stage === 'variant') await waitFor(() => expect(mocks.entity).toHaveBeenCalledTimes(2));
    if (stage === 'variants') await waitFor(() => expect(mocks.variants).toHaveBeenCalledTimes(1));
    rerender({ enabled: false });
    rerender({ enabled: true });
    await act(async () => {
      pending.resolve(
        stage === 'lookup' || stage === 'customer'
          ? match
          : stage === 'variants'
            ? []
            : { id: 'late' },
      );
    });
    expect(onItem).not.toHaveBeenCalled();
    expect(onCustomer).not.toHaveBeenCalled();
    expect(mocks.toast).toHaveBeenCalledTimes(1);
    expect(mocks.toast).toHaveBeenCalledWith(
      expect.stringContaining('Scan the item again'),
      'warn',
    );
    mocks.lookup.mockResolvedValue({
      matches: [{ entityType: 'product', entityId: 'new-product' }],
    });
    mocks.entity.mockResolvedValue({ id: 'new-product' });
    mocks.variants.mockResolvedValue([]);
    act(() => mocks.scan!('new-code'));
    await waitFor(() => expect(onItem).toHaveBeenCalledTimes(1));
  },
);
it('reads the product and its variants together after the lookup', async () => {
  mocks.lookup.mockResolvedValue({ matches: [{ entityType: 'product', entityId: 'p1' }] });
  const product = deferred<unknown>();
  mocks.entity.mockReturnValue(product.promise);
  const onItem = vi.fn();
  renderHook(() =>
    useScanToSale({ enabled: true, onItem, onCustomer: vi.fn(), onScanned: vi.fn() }),
  );
  act(() => mocks.scan!('code'));
  await waitFor(() => expect(mocks.variants).toHaveBeenCalledWith('p1'));
  expect(onItem).not.toHaveBeenCalled();
  await act(async () => product.resolve({ id: 'p1' }));
  expect(onItem).toHaveBeenCalledTimes(1);
});
it('does not apply a pending scan or emit a toast after unmount', async () => {
  const pending = deferred<unknown>();
  mocks.lookup.mockReturnValue(pending.promise);
  const onItem = vi.fn(),
    onCustomer = vi.fn();
  const { unmount } = renderHook(() =>
    useScanToSale({ enabled: true, onItem, onCustomer, onScanned: () => {} }),
  );
  act(() => mocks.scan!('code'));
  unmount();
  await act(async () => {
    pending.resolve({ matches: [{ entityType: 'customer', entityId: 'late-customer' }] });
  });
  expect(onItem).not.toHaveBeenCalled();
  expect(onCustomer).not.toHaveBeenCalled();
  expect(mocks.toast).not.toHaveBeenCalled();
});
it('keeps concurrent scans in the same active sale', async () => {
  const first = deferred<unknown>(),
    second = deferred<unknown>();
  mocks.lookup.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
  const onItem = vi.fn();
  renderHook(() =>
    useScanToSale({ enabled: true, onItem, onCustomer: vi.fn(), onScanned: vi.fn() }),
  );
  act(() => {
    mocks.scan!('one');
    mocks.scan!('two');
  });
  await act(async () => {
    second.resolve({ matches: [{ entityType: 'product', entityId: 'two' }] });
    first.resolve({ matches: [{ entityType: 'product', entityId: 'one' }] });
  });
  expect(onItem).toHaveBeenCalledTimes(2);
  expect(mocks.toast).not.toHaveBeenCalled();
});

it('cancels a pending scan when local recall replaces the sale without entering busy state', async () => {
  const pending = deferred<unknown>();
  mocks.lookup.mockReturnValue(pending.promise);
  mocks.rows = [];
  const local: ParkedCart = {
    id: 'local',
    registerId: 'reg',
    label: 'Local cart',
    parkedAt: '2026-12-03T00:00:00Z',
    customerId: '',
    customerName: '',
    discount: null,
    lines: [line('local-product')],
  };
  localStorage.setItem('pos:parked:reg', JSON.stringify([local]));
  const { result } = renderHook(() => {
    const [lines, setLines] = useState<readonly CartLine[]>([line('active-product')]);
    const [generation, setGeneration] = useState(0);
    const parking = useSaleParking({
      registerId: 'reg',
      sessionId: 's',
      sale: { lines, discount: null, customerId: '', customerName: '', total: 10 },
      onClear: () => {
        setGeneration((value) => value + 1);
        setLines([]);
      },
      onRestore: (cart: ParkedCart) => {
        setGeneration((value) => value + 1);
        setLines(cart.lines);
      },
    });
    useScanToSale({
      enabled: !parking.busy,
      saleKey: `reg:${generation}`,
      onItem: ({ product }: PickedItem) => setLines((prev) => [...prev, line(String(product.id))]),
      onCustomer: () => {},
      onScanned: () => {},
    });
    return { parking, lines };
  });
  act(() => mocks.scan!('code'));
  await act(async () => {
    await result.current.parking.resume('local');
  });
  expect(result.current.parking.busy).toBe(false);
  await act(async () => {
    pending.resolve({ matches: [{ entityType: 'product', entityId: 'late-product' }] });
  });
  expect(result.current.lines.map((item) => item.productId)).toEqual(['local-product']);
  expect(
    result.current.parking.carts.flatMap((cart) => cart.lines).map((item) => item.productId),
  ).toEqual(['active-product']);
  expect(mocks.toast).toHaveBeenCalledWith(expect.stringContaining('Scan the item again'), 'warn');
});
it('looks up a typed code quietly and says when nothing has it', async () => {
  mocks.lookup
    .mockResolvedValueOnce({ matches: [{ entityType: 'product', entityId: 'p1' }] })
    .mockResolvedValueOnce({ matches: [] });
  const onItem = vi.fn();
  const onScanned = vi.fn();
  const { result } = renderHook(() =>
    useScanToSale({ enabled: true, onItem, onCustomer: vi.fn(), onScanned }),
  );
  await expect(result.current.lookupTyped('SKU-1')).resolves.toBe(true);
  expect(onItem).toHaveBeenCalledTimes(1);
  await expect(result.current.lookupTyped('green te')).resolves.toBe(false);
  expect(onScanned).toHaveBeenCalledTimes(2);
  expect(mocks.toast).not.toHaveBeenCalled();
});
it('leaves a typed code for a product with variants to the search', async () => {
  mocks.lookup.mockResolvedValueOnce({ matches: [{ entityType: 'product', entityId: 'p1' }] });
  mocks.variants.mockResolvedValueOnce([{ id: 'v1', is_active: true }]);
  const onItem = vi.fn();
  const { result } = renderHook(() =>
    useScanToSale({ enabled: true, onItem, onCustomer: vi.fn(), onScanned: vi.fn() }),
  );
  await expect(result.current.lookupTyped('SHIRT')).resolves.toBe(false);
  expect(onItem).not.toHaveBeenCalled();
  expect(mocks.toast).not.toHaveBeenCalled();
});

it('finds a scale label by the product barcode stored without a weight', async () => {
  mocks.lookup
    .mockResolvedValueOnce({ matches: [] })
    .mockResolvedValueOnce({ matches: [{ entityType: 'product', entityId: 'p1' }] });
  const onItem = vi.fn();
  renderHook(() =>
    useScanToSale({ enabled: true, onItem, onCustomer: vi.fn(), onScanned: vi.fn() }),
  );
  act(() => mocks.scan?.('2011662002507'));
  await waitFor(() => expect(onItem).toHaveBeenCalled());
  expect(mocks.lookup.mock.calls.map(([code]) => code as string)).toEqual([
    '2011662002507',
    '2011662000008',
  ]);
  expect(onItem.mock.calls[0]?.[0]).toMatchObject({ quantity: 0.25 });
});

it('puts a scale label’s weight in the unit the product is priced in', async () => {
  mocks.lookup.mockResolvedValue({ matches: [] });
  mocks.lookup
    .mockResolvedValueOnce({ matches: [] })
    .mockResolvedValueOnce({ matches: [{ entityType: 'product', entityId: 'p1' }] });
  mocks.entity.mockResolvedValue({ id: 'p1', name: 'Saffron', unit_of_measure: 'g' });
  const onItem = vi.fn();
  renderHook(() =>
    useScanToSale({ enabled: true, onItem, onCustomer: vi.fn(), onScanned: vi.fn() }),
  );
  act(() => mocks.scan?.('2011662002507'));
  await waitFor(() => expect(onItem).toHaveBeenCalled());
  expect(onItem.mock.calls[0]?.[0]).toMatchObject({ quantity: 250 });
});

describe('a scan while a panel is open', () => {
  /** What a scanner does: types the code into whatever has focus, then presses Enter. */
  const scanInto = (target: HTMLElement, code: string) => {
    let entered = true;
    // A scanner's own pace, whatever the machine running the test is busy with.
    let at = performance.now();
    act(() => {
      for (const key of [...code, 'Enter']) {
        const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
        at += 5;
        Object.defineProperty(event, 'timeStamp', { value: at });
        const allowed = target.dispatchEvent(event);
        if (key === 'Enter') entered = allowed;
        else if (allowed && target instanceof HTMLInputElement) {
          fireEvent.input(target, { target: { value: target.value + key } });
        }
      }
    });
    return entered;
  };

  const onMissed = vi.fn();
  function Panel({ onItem, receipt }: { onItem: (item: PickedItem) => void; receipt: boolean }) {
    const [open, setOpen] = useState(true);
    const [amount, setAmount] = useState('20');
    const [code, setCode] = useState('');
    useScanToSale({
      enabled: !open,
      covered: open,
      makeWay: () => {
        if (receipt) setOpen(false);
        return receipt;
      },
      onMissed,
      onItem,
      onCustomer: vi.fn(),
      onScanned: vi.fn(),
    });
    return open ? (
      <>
        <input
          aria-label="Cash"
          inputMode="none"
          value={amount}
          onChange={(e) => setAmount(e.target.value)}
        />
        <input aria-label="Card number" value={code} onChange={(e) => setCode(e.target.value)} />
        <button tabIndex={0} type="button">
          Complete
        </button>
      </>
    ) : null;
  }
  const box = (name: string) => screen.getByRole('textbox', { name }) as HTMLInputElement;

  it('takes the code back out of an amount, presses nothing, and says so', () => {
    const onItem = vi.fn();
    render(<Panel onItem={onItem} receipt={false} />);
    expect(scanInto(box('Cash'), '6221234567890')).toBe(false);
    expect(box('Cash').value).toBe('20');
    expect(scanInto(screen.getByRole('button', { name: 'Complete' }), '6221234567890')).toBe(false);
    expect(onMissed).toHaveBeenCalledTimes(2);
    expect(onMissed).toHaveBeenCalledWith(expect.stringContaining('was not added'));
    expect(mocks.lookup).not.toHaveBeenCalled();
    expect(onItem).not.toHaveBeenCalled();
  });

  it('leaves a code scanned into a box that takes one', () => {
    render(<Panel onItem={vi.fn()} receipt={false} />);
    expect(scanInto(box('Card number'), 'GC-12345')).toBe(true);
    expect(box('Card number').value).toBe('GC-12345');
    expect(onMissed).not.toHaveBeenCalled();
  });

  it('starts the next sale with the item scanned on a finished one', async () => {
    mocks.lookup.mockResolvedValue({ matches: [{ entityType: 'product', entityId: 'p1' }] });
    const onItem = vi.fn();
    render(<Panel onItem={onItem} receipt />);
    expect(scanInto(screen.getByRole('button', { name: 'Complete' }), '6221234567890')).toBe(false);
    await waitFor(() => expect(onItem).toHaveBeenCalledTimes(1));
    expect(mocks.lookup).toHaveBeenCalledWith('6221234567890');
    expect(onMissed).not.toHaveBeenCalled();
  });
});
