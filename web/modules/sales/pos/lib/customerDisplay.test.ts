import { describe, expect, it } from 'vitest';
import {
  displayChannelName,
  isLiveCart,
  itemCount,
  parseDisplayMessage,
  DISPLAY_STALE_MS,
  type DisplayState,
} from './customerDisplay';

const state: DisplayState = {
  registerId: 'reg-1',
  registerName: 'Front',
  shopName: 'Corner Shop',
  offers: ['loyalty'],
  cashierName: 'Mona',
  phase: 'cart',
  lines: [
    { name: 'Latte', quantity: 2, unitPrice: 3.5, amount: 7 },
    { name: 'Croissant', quantity: 1, unitPrice: null, amount: null },
  ],
  subtotal: 7,
  tax: 0.98,
  total: 7.98,
  taxIncluded: false,
  currency: 'USD',
  customerName: '',
  received: null,
  change: null,
  at: 1_000,
};

describe('customer display messages', () => {
  it('names one channel per register', () => {
    expect(displayChannelName('reg-1')).toBe('linearbits-erp-pos-display:reg-1');
  });

  it('round-trips a state the till posts', () => {
    const copy = structuredClone({ type: 'state', state });
    expect(parseDisplayMessage(copy)).toEqual({ type: 'state', state });
  });

  it('reads hello and closed, and ignores anything else', () => {
    expect(parseDisplayMessage({ type: 'hello' })).toEqual({ type: 'hello' });
    expect(parseDisplayMessage({ type: 'closed', registerId: 'reg-1', at: 5 })).toEqual({
      type: 'closed',
      registerId: 'reg-1',
      at: 5,
    });
    expect(parseDisplayMessage({ type: 'closed' })).toBeNull();
    expect(
      parseDisplayMessage({ type: 'state', state: { ...state, phase: 'dancing' } }),
    ).toBeNull();
    expect(parseDisplayMessage({ type: 'state', state: { ...state, registerId: '' } })).toBeNull();
    expect(parseDisplayMessage('state')).toBeNull();
  });

  it('drops malformed lines and keeps the rest', () => {
    const parsed = parseDisplayMessage({
      type: 'state',
      state: { ...state, lines: [...state.lines, { name: 'Bad' }, null] },
    });
    expect(parsed?.type === 'state' && parsed.state.lines).toHaveLength(2);
  });

  it('counts items and tells a live cart from a stale one', () => {
    expect(itemCount(state.lines)).toBe(3);
    expect(isLiveCart(state, 2_000)).toBe(true);
    expect(isLiveCart(state, 1_000 + DISPLAY_STALE_MS)).toBe(false);
    expect(isLiveCart({ ...state, phase: 'idle' }, 2_000)).toBe(false);
    expect(isLiveCart(undefined, 2_000)).toBe(false);
  });
});
