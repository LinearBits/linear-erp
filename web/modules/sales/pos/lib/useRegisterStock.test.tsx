// @vitest-environment happy-dom
import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fetchRegisterStockLevels } from './posRegisterApi';
import { refreshRegisterStock, useRegisterStock } from './useRegisterStock';

const api = vi.hoisted(() => ({ list: vi.fn(), call: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: api.list,
  callErpFunction: api.call,
  createEntity: vi.fn(),
  getEntity: vi.fn(),
  updateEntity: vi.fn(),
}));

interface Params {
  readonly filter: { readonly warehouse_id: string; readonly product_id: { $in: string[] } };
  readonly page: number;
  readonly size: number;
}

/** The warehouse's rows: product, variant, quantity. */
let rows: [string, string | null, number][] = [];
const asked = () => api.list.mock.calls.map(([, p]) => (p as Params).filter.product_id.$in);

beforeEach(() => {
  api.list.mockReset().mockImplementation(async (_entity: string, p: Params) => {
    const hits = rows.filter(([product]) => p.filter.product_id.$in.includes(product));
    const items = hits
      .slice((p.page - 1) * p.size, p.page * p.size)
      .map(([product_id, product_variant_id, quantity_on_hand], i) => ({
        id: `${p.page}-${i}-${product_id}-${product_variant_id}`,
        product_id,
        product_variant_id,
        quantity_on_hand,
      }));
    const hasMore = p.page * p.size < hits.length;
    return { items, total: hits.length, page: p.page, size: p.size, hasMore };
  });
  api.call.mockReset().mockResolvedValue({ items: [] });
  rows = Array.from({ length: 3000 }, (_, i) => [`p${i}`, null, i]);
});
afterEach(() => vi.useRealTimers());

const page = (from: number) => Array.from({ length: 48 }, (_, i) => `p${from + i}`);
const render = (shown: readonly string[], cart: readonly string[] = []) =>
  renderHook(
    (props: { warehouse: string; shown: readonly string[]; cart: readonly string[] }) =>
      useRegisterStock(props.warehouse, props.shown, props.cart),
    { initialProps: { warehouse: 'w1', shown, cart } },
  );

describe('useRegisterStock', () => {
  it('reads one request for the products on screen and in the cart, however big the warehouse', async () => {
    const { result } = render(page(2000), ['p2900', 'p2001']);
    await waitFor(() => expect(result.current.byProduct['p2900']).toBe(2900));
    expect(result.current.byProduct['p2047']).toBe(2047);
    expect(api.list).toHaveBeenCalledTimes(1);
  });

  it('asks only for the products a new page or line adds', async () => {
    const { result, rerender } = render(page(0));
    await waitFor(() => expect(result.current.byProduct['p1']).toBe(1));
    rerender({ warehouse: 'w1', shown: page(0), cart: ['p1', 'p99'] });
    await waitFor(() => expect(result.current.byProduct['p99']).toBe(99));
    rerender({ warehouse: 'w1', shown: [...page(0).slice(0, 47), 'p100'], cart: ['p1', 'p99'] });
    await waitFor(() => expect(result.current.byProduct['p100']).toBe(100));
    expect(asked().slice(1)).toEqual([['p99'], ['p100']]);
  });

  it('reads only what was sold again after a sale, and drops an answer from before it', async () => {
    const { result } = render(page(0));
    await waitFor(() => expect(result.current.byProduct['p5']).toBe(5));
    let early: (value: unknown) => void = () => undefined;
    api.list.mockImplementationOnce(() => new Promise((resolve) => (early = resolve)));
    act(() => refreshRegisterStock(['p5']));
    rows[5] = ['p5', null, 3];
    act(() => refreshRegisterStock(['p5', 'elsewhere']));
    await waitFor(() => expect(result.current.byProduct['p5']).toBe(3));
    await act(async () =>
      early({
        items: [{ id: 'x', product_id: 'p5', quantity_on_hand: 5 }],
        total: 1,
        page: 1,
        size: 100,
        hasMore: false,
      }),
    );
    expect(result.current.byProduct['p5']).toBe(3);
    expect(result.current.byProduct['p6']).toBe(6);
    expect(asked().slice(1)).toEqual([['p5'], ['p5']]);
  });

  it('counts variants per variant and in their product, and leaves an unstocked product unknown', async () => {
    rows = [
      ['shirt', 'small', 2],
      ['shirt', 'large', 5],
      ['mug', null, 4],
    ];
    const { result } = render(['shirt', 'mug', 'service']);
    await waitFor(() => expect(result.current.byProduct).toEqual({ shirt: 7, mug: 4 }));
    expect(result.current.byVariant).toEqual({ small: 2, large: 5 });
  });

  it('shows no count it could not read, and tries again on the next change', async () => {
    const { result, rerender } = render(['p7']);
    await waitFor(() => expect(result.current.byProduct['p7']).toBe(7));
    api.list.mockRejectedValueOnce(new Error('offline'));
    await act(async () => refreshRegisterStock());
    expect(result.current.byProduct).toEqual({});
    rerender({ warehouse: 'w1', shown: ['p7', 'p8'], cart: [] });
    await waitFor(() => expect(result.current.byProduct).toEqual({ p7: 7, p8: 8 }));
  });

  it('never shows one warehouse the counts of another', async () => {
    const { result, rerender } = render(['p7']);
    await waitFor(() => expect(result.current.byProduct['p7']).toBe(7));
    rows[7] = ['p7', null, 70];
    rerender({ warehouse: 'w2', shown: ['p7'], cart: [] });
    expect(result.current.byProduct).toEqual({});
    await waitFor(() => expect(result.current.byProduct['p7']).toBe(70));
  });

  it('counts a bundle by its parts, and again when a part or the bundle is sold', async () => {
    rows = [['tea', null, 10]];
    const supply = (available: number) => ({
      items: [
        { product_id: 'box', variant_id: '', bundle: true, unit_of_measure: '', available },
        { product_id: 'cake', variant_id: '', bundle: false, unit_of_measure: '', available: 2 },
      ],
    });
    api.call.mockResolvedValue(supply(5.3333));
    const { result } = render(['box', 'tea', 'cake'], []);
    await waitFor(() => expect(result.current.byProduct).toEqual({ box: 5, tea: 10 }));
    expect(api.call.mock.calls[0]?.slice(0, 2)).toEqual([
      'getProductSupply',
      { warehouse_id: 'w1', product_ids: ['box', 'cake'] },
    ]);
    expect(result.current.stockOf({ productId: 'box', variantId: 'large' })).toBe(5);
    expect(result.current.stockOf({ productId: 'tea', variantId: 'green' })).toBeUndefined();

    rows = [['tea', null, 9]];
    api.call.mockResolvedValue(supply(4.5));
    act(() => refreshRegisterStock(['tea']));
    await waitFor(() => expect(result.current.byProduct).toEqual({ box: 4, tea: 9 }));
    rows = [['tea', null, 7]];
    api.call.mockResolvedValue(supply(3.5));
    act(() => refreshRegisterStock(['box']));
    await waitFor(() => expect(result.current.byProduct).toEqual({ box: 3, tea: 7 }));
  });

  it('gives a bundle with no parts none to sell, and a size its own count', async () => {
    rows = [];
    api.call.mockResolvedValue({
      items: [
        {
          product_id: 'box',
          variant_id: '',
          bundle: true,
          available: 0,
          problem: 'has no parts yet',
        },
        { product_id: 'box', variant_id: 'large', bundle: true, available: 3, problem: '' },
        {
          product_id: 'empty',
          variant_id: '',
          bundle: true,
          available: 0,
          problem: 'has no parts yet',
        },
      ],
    });
    const { result } = render(['box', 'empty']);
    await waitFor(() => expect(result.current.byProduct).toEqual({ box: 3, empty: 0 }));
    expect(result.current.byVariant).toEqual({ large: 3 });
  });

  it('reads a count older than a minute again when the cart changes', async () => {
    const { result, rerender } = render(['p7']);
    await waitFor(() => expect(result.current.byProduct['p7']).toBe(7));
    rows[7] = ['p7', null, 1];
    const later = Date.now() + 61_000;
    vi.spyOn(Date, 'now').mockReturnValue(later);
    rerender({ warehouse: 'w1', shown: ['p7'], cart: ['p7'] });
    await waitFor(() => expect(result.current.byProduct['p7']).toBe(1));
    vi.restoreAllMocks();
  });
});

describe('fetchRegisterStockLevels', () => {
  it('halves a list with more rows than a read returns instead of dropping some', async () => {
    rows = ['a', 'b'].flatMap((id) =>
      Array.from({ length: 700 }, (_, i): [string, string, number] => [id, `${id}${i}`, 1]),
    );
    const found = await fetchRegisterStockLevels('w1', ['a', 'b'], new AbortController().signal);
    expect(found.get('a')?.total).toBe(700);
    expect(found.get('b')?.total).toBe(700);
  });

  it('leaves out a product it could only count in part', async () => {
    rows = Array.from({ length: 1500 }, (_, i): [string, string, number] => ['a', `a${i}`, 1]);
    const found = await fetchRegisterStockLevels('w1', ['a'], new AbortController().signal);
    expect(found.has('a')).toBe(false);
  });
});
