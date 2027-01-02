// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import type { CartLine } from './cart';
import { setCompanyTimeZone } from '@erp/kit/days';
import { evaluateCartPromotions } from './cartPromotions';
import { couponValidToday, useTillPricing } from './useTillPricing';

type Read = { data?: unknown; error?: string | null; errorStatus?: number | null };
type Load = (signal: AbortSignal) => Promise<unknown>;
const state = vi.hoisted(() => ({
  reads: {} as Record<string, unknown>,
  loads: {} as Record<string, Load>,
  loaders: new Map<string, Load>(),
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCompany: () => undefined,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null, load: Load) => {
    if (key) {
      state.loads[key.split(':')[1] ?? ''] = load;
      state.loaders.set(key.split(':').slice(0, 2).join(':'), load);
    }
    const prefix = Object.keys(state.reads).find((k) => key?.startsWith(k));
    const hit = (prefix ? state.reads[prefix] : {}) as Read;
    return { data: undefined, error: null, errorStatus: null, reload: state.reload, ...hit };
  },
}));

const line = (over: Partial<CartLine> = {}): CartLine => ({
  key: 'p1:',
  productId: 'p1',
  name: 'Chamomile',
  quantity: 2,
  tax: null,
  ...over,
});
const down: Read = { data: undefined, error: 'Network error', errorStatus: null };
const rates = {
  currency: 'EGP',
  default_rate: 0,
  rates: {},
  prices_include_tax: true,
};
const priced = (price: number): Read => ({ data: { items: [{ final_price: price }] } });

const render = (
  lines: readonly CartLine[],
  order: { readonly couponCode?: string; readonly onlineOrder?: boolean } = {},
) =>
  renderHook(
    (props: { lines: readonly CartLine[] }) =>
      useTillPricing({
        registerId: 'r1',
        customerId: '',
        lines: props.lines,
        cartDiscount: null,
        companyCurrency: 'EGP',
        ...order,
      }),
    { initialProps: { lines } },
  );

vi.mock('./cartPromotions', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./cartPromotions')>();
  return {
    ...actual,
    evaluateCartPromotions: vi.fn(actual.evaluateCartPromotions),
  };
});
vi.mock('./checkout', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./checkout')>()),
  lineTaxRate: () => 0,
}));

describe('useTillPricing without a connection', () => {
  beforeEach(() => {
    state.reload.mockClear();
    state.reads = {
      'pos:tax-rates': { data: { ...rates, pricesIncludeTax: true } },
      'pos:register-context': { data: { ctx: null, init: null } },
    };
  });

  it('charges the catalog price of a product it has not priced yet', () => {
    state.reads['pos:prices'] = down;
    const { result } = render([line({ listPrice: 30 })]);
    expect(result.current.totals?.total).toBe(60);
    expect(result.current.problem).toBeNull();
    expect(result.current.offlinePrices).toBe(true);
  });

  it('prefers the last price the server gave over the catalog price', () => {
    state.reads['pos:prices'] = priced(25);
    const { result, rerender } = render([line({ listPrice: 30 })]);
    expect(result.current.totals?.total).toBe(50);
    expect(result.current.offlinePrices).toBe(false);
    state.reads['pos:prices'] = down;
    rerender({ lines: [line({ listPrice: 30, quantity: 3 })] });
    expect(result.current.totals?.total).toBe(75);
  });

  it('does not guess a price it never saw', () => {
    state.reads['pos:prices'] = down;
    const { result } = render([line()]);
    expect(result.current.totals).toBeNull();
    expect(result.current.problem).toBe('Network error');
  });

  it('keeps a refusal by the server a problem', () => {
    state.reads['pos:prices'] = { error: 'Not allowed', errorStatus: 403 };
    const { result } = render([line({ listPrice: 30 })]);
    expect(result.current.totals).toBeNull();
    expect(result.current.problem).toBe('Not allowed');
  });

  it('asks the server again once back online', () => {
    state.reads['pos:prices'] = down;
    render([line({ listPrice: 30 })]);
    act(() => void window.dispatchEvent(new Event('online')));
    expect(state.reload).toHaveBeenCalledTimes(1);
  });
});

describe('useTillPricing while a changed cart is priced', () => {
  const loading = { data: undefined, loading: true };
  const promo = (totalDiscount: number) => ({
    data: { appliedPromotions: [], totalDiscount, lineDiscounts: [], standaloneCouponDiscount: 0 },
  });
  const serve = (prices: object, promos: object) => {
    state.reads = { 'pos:tax-rates': { data: rates }, 'pos:prices': prices, 'pos:promos': promos };
  };

  it('estimates the changed cart at the last known prices, and gives nothing to charge', () => {
    serve(priced(12), promo(0));
    const view = render([line()]);
    expect(view.result.current.totals?.total).toBe(24);
    expect(view.result.current.estimate).toBeNull();

    serve(loading, {});
    view.rerender({
      lines: [line({ quantity: 3 }), line({ key: 'p2:', productId: 'p2', listPrice: 5 })],
    });
    expect(view.result.current.totals).toBeNull();
    expect(view.result.current.units).toEqual([]);
    expect(view.result.current.estimate?.units).toEqual([12, 5]);
    expect(view.result.current.estimate?.totals?.total).toBe(46);

    serve({ data: { items: [{ final_price: 11 }, { final_price: 4 }] } }, promo(0));
    view.rerender({
      lines: [line({ quantity: 3 }), line({ key: 'p2:', productId: 'p2', listPrice: 5 })],
    });
    expect(view.result.current.estimate).toBeNull();
    expect(view.result.current.totals?.total).toBe(41);
  });

  it('carries the last promotion only while matching lines, prices, discounts, and channel hold', () => {
    serve(priced(10), promo(4));
    const view = render([line()]);
    expect(view.result.current.totals?.total).toBe(16);
    serve(priced(10), loading);
    // Changing quantity invalidates the cached promotion estimate.
    view.rerender({ lines: [line({ quantity: 3 })] });
    expect(view.result.current.estimate?.totals?.total).toBe(30);
    // Adding a second line while prices & promos reload and the original line keeps its qty/price/discount carries the promo.
    // Expected: p1 (2 * 10 = 20) + p2 (1 * 5 = 5) - promo (4) = 21.
    serve(loading, loading);
    view.rerender({
      lines: [
        line({ quantity: 2 }),
        line({ key: 'p2:', productId: 'p2', quantity: 1, listPrice: 5 }),
      ],
    });
    expect(view.result.current.estimate).toEqual(
      expect.objectContaining({ units: [10, 5], totals: expect.objectContaining({ total: 21 }) }),
    );
    // Changing line discount invalidates the cached promotion estimate.
    view.rerender({
      lines: [line({ quantity: 2, discount: { kind: 'amount', value: 1, reason: '' } })],
    });
    expect(view.result.current.estimate?.totals?.total).toBe(19);
    // Another order: the last one's promotion says nothing about it.
    serve(priced(10), loading);
    view.rerender({ lines: [line({ key: 'p2:', productId: 'p2', quantity: 3 })] });
    expect(view.result.current.estimate?.totals?.total).toBe(30);
    view.rerender({ lines: [line({ quantity: 3 })] });
    expect(view.result.current.promotionsLoading).toBe(true);
  });

  it('estimates no total for a product no price is known for', () => {
    serve(loading, {});
    const { result } = render([line()]);
    expect(result.current.estimate).toEqual({ units: [undefined], totals: null });
    expect(result.current.totals).toBeNull();
  });

  it('estimates nothing once the server refuses a price', () => {
    serve({ data: { items: [{ error: 'not for sale' }] } }, {});
    const { result } = render([line({ listPrice: 5 })]);
    expect(result.current.estimate).toBeNull();
    expect(result.current.problem).toContain('not for sale');
  });
});

describe('useTillPricing and a rule on promotions', () => {
  it('says which promotions the rule leaves out, and why', async () => {
    state.reads = { 'pos:tax-rates': { data: rates }, 'pos:prices': priced(10) };
    render([line()]);
    const answer = { total_discount: 4, applied_promotions: [{ promotion_id: 'a', discount: 4 }] };
    vi.mocked(callErpFunction).mockResolvedValueOnce({
      ...answer,
      left_out: [
        { promotion_name: 'Summer', reason: 'One promotion per sale' },
        { promotion_name: 'Winter', reason: 'One promotion per sale' },
      ],
    });
    const promos = () => state.loads['promos']?.(new AbortController().signal);
    expect(await promos()).toMatchObject({
      totalDiscount: 4,
      problem: 'Summer, Winter: One promotion per sale',
    });
    vi.mocked(callErpFunction).mockResolvedValueOnce(answer);
    expect(await promos()).toMatchObject({ totalDiscount: 4, problem: null });
    expect(vi.mocked(callErpFunction).mock.lastCall?.[1]).toMatchObject({ channel: 'pos' });
  });

  it('says why the rule leaves out the promotion of the coupon that was entered', async () => {
    state.reads = { 'pos:tax-rates': { data: rates }, 'pos:prices': priced(10) };
    render([line()], { couponCode: 'SUMMER' });
    vi.mocked(listEntities).mockResolvedValue({ items: [] } as never);
    const none = { total_discount: 0, applied_promotions: [] };
    const promos = () => state.loads['promos']?.(new AbortController().signal);
    vi.mocked(callErpFunction).mockResolvedValueOnce({
      ...none,
      left_out: [{ promotion_name: 'Summer', reason: 'Not on lamps' }],
    });
    expect(await promos()).toMatchObject({ totalDiscount: 0, problem: 'Summer: Not on lamps' });
    vi.mocked(callErpFunction).mockResolvedValueOnce(none);
    expect(await promos()).toMatchObject({
      problem: 'Coupon "SUMMER" does not apply to this cart.',
    });
  });

  it('asks as checkout does for an order from the online page', async () => {
    state.reads = { 'pos:tax-rates': { data: rates }, 'pos:prices': priced(10) };
    render([line()], { onlineOrder: true });
    vi.mocked(callErpFunction).mockResolvedValueOnce({});
    await state.loads['promos']?.(new AbortController().signal);
    expect(vi.mocked(callErpFunction).mock.lastCall?.[1]).toMatchObject({ channel: 'web' });
  });
});

describe('a coupon the till looks up', () => {
  it('says the check failed instead of that the coupon does not apply', async () => {
    state.reads = {
      'pos:tax-rates': { data: { ...rates, pricesIncludeTax: true } },
      'pos:register-context': { data: { ctx: null, init: null } },
      'pos:prices': priced(25),
    };
    vi.mocked(evaluateCartPromotions).mockResolvedValue({
      appliedPromotions: [],
      totalDiscount: 0,
      lineDiscounts: [],
    });
    vi.mocked(listEntities).mockRejectedValue(new Error('The server is away.'));
    renderHook(() =>
      useTillPricing({
        registerId: 'r1',
        customerId: '',
        lines: [line()],
        cartDiscount: null,
        companyCurrency: 'EGP',
        couponCode: 'SAVE10',
      }),
    );
    await expect(
      state.loaders.get('pos:promos')?.(new AbortController().signal),
    ).resolves.toMatchObject({ totalDiscount: 0, problem: 'The server is away.' });
  });

  it('surfaces promo errors even without a coupon and uppercases standalone coupon lookups', async () => {
    state.reads = { 'pos:tax-rates': { data: rates }, 'pos:prices': priced(25) };
    vi.mocked(evaluateCartPromotions).mockRejectedValueOnce(new Error('Promotions unavailable.'));
    render([line()]);
    await expect(
      state.loaders.get('pos:promos')?.(new AbortController().signal),
    ).resolves.toMatchObject({ totalDiscount: 0, problem: 'Promotions unavailable.' });

    vi.mocked(evaluateCartPromotions).mockResolvedValueOnce({
      appliedPromotions: [],
      totalDiscount: 0,
      lineDiscounts: [],
    });
    vi.mocked(listEntities).mockResolvedValueOnce({
      items: [
        {
          code: 'SAVE10',
          status: 'active',
          discount_type: 'fixed_amount',
          discount_value: 10,
          max_uses: 5,
          current_uses: 5,
        },
      ],
    } as never);
    render([line()], { couponCode: 'save10' });
    await expect(
      state.loaders.get('pos:promos')?.(new AbortController().signal),
    ).resolves.toMatchObject({
      totalDiscount: 0,
      problem: 'Coupon "save10" has reached its usage limit.',
    });
    expect(listEntities).toHaveBeenLastCalledWith(
      'Coupon',
      expect.objectContaining({ filter: { code: 'SAVE10' } }),
    );
  });
});

describe('couponValidToday', () => {
  it('goes by the day of the company, not of the device', () => {
    vi.useFakeTimers({ now: Date.parse('2026-12-26T22:30:00Z') });
    try {
      // Already the 27th in Cairo.
      setCompanyTimeZone('Africa/Cairo');
      expect(couponValidToday({ valid_to: '2026-12-26' })).toBe(false);
      expect(couponValidToday({ valid_from: '2026-12-27' })).toBe(true);
      // Still the 26th in Chicago.
      setCompanyTimeZone('America/Chicago');
      expect(couponValidToday({ valid_to: '2026-12-26' })).toBe(true);
      expect(couponValidToday({ valid_from: '2026-12-27' })).toBe(false);
    } finally {
      setCompanyTimeZone(undefined);
      vi.useRealTimers();
    }
  });
});
