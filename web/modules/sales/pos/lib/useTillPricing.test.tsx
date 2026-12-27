// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CartLine } from './cart';
import { setCompanyTimeZone } from '@erp/kit/days';
import { listEntities } from '@erp-platform/api/client';
import { evaluateCartPromotions } from './posApi';
import { couponValidToday, useTillPricing } from './useTillPricing';

type Read = { data?: unknown; error?: string | null; errorStatus?: number | null };
const state = vi.hoisted(() => ({
  reads: {} as Record<string, unknown>,
  loaders: new Map<string, (signal: AbortSignal) => Promise<unknown>>(),
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpBootstrap: () => ({ data: undefined }) }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    if (key) state.loaders.set(key.split(':').slice(0, 2).join(':'), load);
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

const render = (lines: readonly CartLine[]) =>
  renderHook(
    (props: { lines: readonly CartLine[] }) =>
      useTillPricing({
        registerId: 'r1',
        customerId: '',
        lines: props.lines,
        cartDiscount: null,
        companyCurrency: 'EGP',
      }),
    { initialProps: { lines } },
  );

vi.mock('./posApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./posApi')>()),
  evaluateCartPromotions: vi.fn(),
}));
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

  it('carries the last promotion in the estimate until the new one arrives', () => {
    serve(priced(10), promo(4));
    const view = render([line()]);
    expect(view.result.current.totals?.total).toBe(16);
    serve(priced(10), loading);
    view.rerender({ lines: [line({ quantity: 3 })] });
    expect(view.result.current.estimate?.totals?.total).toBe(26);
    // Another order: the last one's promotion says nothing about it.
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
