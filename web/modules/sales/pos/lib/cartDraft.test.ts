// @vitest-environment happy-dom
import { cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CartLine } from './cart';
import {
  cartDraftKey,
  parseCartDraft,
  serializeCartDraft,
  useCartDraft,
  type CartDraft,
} from './cartDraft';

const line: CartLine = { key: 'p1:', productId: 'p1', name: 'Tea', quantity: 2, tax: null };
const draft: CartDraft = {
  lines: [line],
  discount: { kind: 'percent', value: 10, reason: 'Staff' },
  customerId: 'c1',
  couponCode: 'SAVE5',
  exchangeCredit: { amount: 40, returnId: 'ret-1', originalSaleId: 's-0', returnNumber: 'RET-1' },
  table: { label: 'T4', guestCount: 2 },
  ticketIds: ['k1'],
  orderType: 'takeaway',
  onlineOrder: { id: 'o1', number: 'WEB-7', total: 220 },
};
const empty: CartDraft = { lines: [], discount: null, customerId: '', couponCode: '' };

describe('parseCartDraft', () => {
  it('reads back what was saved for the same till session', () => {
    const cart = parseCartDraft(serializeCartDraft('r1', 's1', draft), 'r1', 's1');
    expect(cart).toMatchObject({
      registerId: 'r1',
      lines: [line],
      discount: draft.discount,
      customerId: 'c1',
      couponCode: 'SAVE5',
      exchangeCredit: draft.exchangeCredit,
      table: { label: 'T4', guestCount: 2 },
      ticketIds: ['k1'],
      orderType: 'takeaway',
      onlineOrder: draft.onlineOrder,
    });
  });

  it('ignores a cart from another session or register, and junk', () => {
    const raw = serializeCartDraft('r1', 's1', draft);
    expect(parseCartDraft(raw, 'r1', 's2')).toBeNull();
    expect(parseCartDraft(raw, 'r2', 's1')).toBeNull();
    expect(parseCartDraft('{not json', 'r1', 's1')).toBeNull();
    expect(parseCartDraft(serializeCartDraft('r1', 's1', empty), 'r1', 's1')).toBeNull();
  });
});

describe('useCartDraft', () => {
  beforeEach(() => window.sessionStorage.clear());
  afterEach(cleanup);

  const run = (props: { draft: CartDraft; keep: boolean; sessionId?: string }) => {
    const onRestore = vi.fn();
    const hook = renderHook(
      (p: { draft: CartDraft; keep: boolean; sessionId?: string }) =>
        useCartDraft({
          registerId: 'r1',
          sessionId: p.sessionId ?? 's1',
          draft: p.draft,
          keep: p.keep,
          onRestore,
        }),
      { initialProps: props },
    );
    return { ...hook, onRestore };
  };

  it('brings back the unfinished cart after a reload', () => {
    window.sessionStorage.setItem(cartDraftKey('r1'), serializeCartDraft('r1', 's1', draft));
    const { onRestore } = run({ draft: empty, keep: true });
    expect(onRestore).toHaveBeenCalledTimes(1);
    expect(onRestore.mock.calls[0]?.[0]).toMatchObject({ lines: [line], customerId: 'c1' });
  });

  it('keeps the cart in step and drops it once emptied', () => {
    const { rerender, onRestore } = run({ draft: empty, keep: true });
    expect(onRestore).not.toHaveBeenCalled();
    rerender({ draft, keep: true });
    expect(
      parseCartDraft(window.sessionStorage.getItem(cartDraftKey('r1')), 'r1', 's1'),
    ).not.toBeNull();
    rerender({ draft: empty, keep: true });
    expect(window.sessionStorage.getItem(cartDraftKey('r1'))).toBeNull();
  });

  it('keeps nothing while paying or once the sale is booked', () => {
    const { rerender } = run({ draft, keep: true });
    expect(window.sessionStorage.getItem(cartDraftKey('r1'))).not.toBeNull();
    rerender({ draft, keep: false });
    expect(window.sessionStorage.getItem(cartDraftKey('r1'))).toBeNull();
  });

  it('drops the last till’s copy once the cart in hand moves to another till', () => {
    const onRestore = vi.fn();
    type Props = { registerId: string; sessionId: string; draft: CartDraft };
    const { rerender } = renderHook((p: Props) => useCartDraft({ ...p, keep: true, onRestore }), {
      initialProps: { registerId: 'rA', sessionId: 'sA', draft } as Props,
    });
    expect(window.sessionStorage.getItem(cartDraftKey('rA'))).not.toBeNull();
    // Change till: no till for a moment, then till B with the same cart.
    rerender({ registerId: '', sessionId: '', draft });
    rerender({ registerId: 'rB', sessionId: 'sB', draft });
    expect(window.sessionStorage.getItem(cartDraftKey('rB'))).not.toBeNull();
    expect(window.sessionStorage.getItem(cartDraftKey('rA'))).toBeNull();
    // Sold on B, then back to A, whose session is still open: no ghost cart.
    rerender({ registerId: 'rB', sessionId: 'sB', draft: empty });
    rerender({ registerId: 'rA', sessionId: 'sA', draft: empty });
    expect(onRestore).not.toHaveBeenCalled();
  });

  it('does not bring back a cart from a closed till session', () => {
    window.sessionStorage.setItem(cartDraftKey('r1'), serializeCartDraft('r1', 'old', draft));
    const { onRestore } = run({ draft: empty, keep: true, sessionId: 'new' });
    expect(onRestore).not.toHaveBeenCalled();
    expect(window.sessionStorage.getItem(cartDraftKey('r1'))).toBeNull();
  });
});
