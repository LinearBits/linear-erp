// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CartLine } from './cart';
import { useTillPricing } from './useTillPricing';

type Read = { data?: unknown; error?: string | null; errorStatus?: number | null };
const state = vi.hoisted(() => ({ reads: {} as Record<string, unknown>, reload: vi.fn() }));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpBootstrap: () => ({ data: undefined }) }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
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
