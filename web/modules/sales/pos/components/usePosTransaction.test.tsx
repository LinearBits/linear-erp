// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { giftCardLine } from '../lib/giftCardSale';
import { summarizeTenders, type TenderEntry } from '../lib/tender';
import type { OnlineOrderRef } from '../lib/parked';
import { evaluatePosCheckoutValidate } from '../lib/posPolicies';
import { useIdleLock } from '../lib/useIdleLock';
import { refreshRegisterStock } from '../lib/useRegisterStock';
import { useCheckout } from './useCheckout';
import { useReturnRefund } from './useReturnRefund';

const api = vi.hoisted(() => ({ call: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: api.call }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@erp-platform/api/session', () => ({
  currentSessionOwner: () => 'account-1',
  currentSelection: () => ({ tenantId: 'tenant-1', companyId: 'company-1' }),
}));
vi.mock('../lib/useRegisterStock', () => ({ refreshRegisterStock: vi.fn() }));
vi.mock('../lib/posPolicies', () => ({ evaluatePosCheckoutValidate: vi.fn(async () => null) }));
vi.mock('../lib/hardware/printerManager', () => ({ printerManager: { isConnected: () => false } }));

const money = (n: number) => `$${n.toFixed(2)}`;
const tenders: readonly TenderEntry[] = [{ id: 'cash-1', method: 'cash', amount: 10 }];
const summary = summarizeTenders(10, tenders, 2, money);

function saleProps() {
  return {
    session: { id: 'session-1', register_id: 'register-1' },
    registerId: 'register-1',
    lines: [{ key: 'p1', productId: 'p1', name: 'Product', quantity: 1, tax: null }],
    units: [10],
    totals: {
      lines: [{ gross: 10, lineDiscount: 0, cartShare: 0, net: 10, tax: 0 }],
      subtotal: 10,
      lineDiscounts: 0,
      cartDiscount: 0,
      discount: 0,
      tax: 0,
      total: 10,
    },
    customerId: '',
    customerName: '',
    cartDiscount: null,
    currency: 'USD',
    decimals: 2,
    money,
    onRefused: vi.fn(),
    onSavedOffline: vi.fn(),
  };
}

beforeEach(() => {
  vi.mocked(invalidateErpResources).mockClear();
  vi.mocked(refreshRegisterStock).mockClear();
  api.call.mockReset();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('POS transaction acknowledgement', () => {
  it('does not issue a receipt for an unconfirmed sale and retries with the same key', async () => {
    const { result } = renderHook(() => useCheckout(saleProps()));
    api.call.mockResolvedValueOnce(null);
    await act(() => result.current.complete(tenders, summary, ''));
    expect(result.current.receipt).toBeNull();
    expect(result.current.payError).toContain('did not confirm the sale');
    // The sale may be booked: the till keeps no reload copy of the cart.
    expect(result.current.unsettled).toBe(true);
    const firstKey = api.call.mock.calls[0]?.[1].idempotency_key;
    api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 10 });
    await act(() => result.current.complete(tenders, summary, ''));
    expect(result.current.receipt?.saleId).toBe('sale-1');
    expect(result.current.unsettled).toBe(false);
    expect(api.call.mock.calls[1]?.[1].idempotency_key).toBe(firstKey);
    expect(invalidateErpResources).toHaveBeenCalledWith('pos:till-summary:');
    expect(invalidateErpResources).toHaveBeenCalledWith('pos:exchange-credit:');
    expect(invalidateErpResources).toHaveBeenCalledWith('pos:customer:');
    // Only the stock the sale moved is read again.
    expect(vi.mocked(refreshRegisterStock).mock.calls).toEqual([[['p1']]]);
  });

  it('retries an unsettled sale exactly as sent, even after the cart changed', async () => {
    const { result, rerender } = renderHook((props) => useCheckout(props), {
      initialProps: saleProps(),
    });
    api.call.mockResolvedValueOnce(null);
    await act(() => result.current.complete(tenders, summary, ''));
    expect(result.current.unsettled).toBe(true);
    const first = api.call.mock.calls[0]?.[1];
    rerender({ ...saleProps(), units: [8] });
    api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 10 });
    await act(async () => result.current.retryUnsettled());
    const second = api.call.mock.calls[1]?.[1];
    expect(second).toEqual(first);
    expect(result.current.unsettled).toBe(false);
  });

  it('keeps the till from locking itself until an unconfirmed sale is settled', async () => {
    vi.useFakeTimers();
    try {
      const lock = vi.fn();
      renderHook(() => useIdleLock(1, lock));
      const { result } = renderHook(() => useCheckout(saleProps()));
      api.call.mockResolvedValueOnce(null);
      await act(() => result.current.complete(tenders, summary, ''));
      vi.advanceTimersByTime(10 * 60_000);
      expect(lock).not.toHaveBeenCalled();
      api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 10 });
      await act(async () => result.current.retryUnsettled());
      vi.advanceTimersByTime(60_000);
      expect(lock).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('sends the age the cashier checked, and asks for one the server needs', async () => {
    const onAgeNeeded = vi.fn();
    const { result, rerender } = renderHook((props) => useCheckout(props), {
      initialProps: { ...saleProps(), onAgeNeeded, verifiedAge: 0 },
    });
    api.call.mockRejectedValueOnce(
      new ErpApiError('Beer may only be sold to buyers of 18 or older', 400, 'validation', {
        reason: 'age_verification_required',
        min_age: 18,
        product_ids: ['p1'],
      }),
    );
    await act(() => result.current.complete(tenders, summary, ''));
    expect(api.call.mock.calls[0]?.[1]).not.toHaveProperty('verified_age');
    expect(onAgeNeeded).toHaveBeenCalledWith(['p1'], 18);
    rerender({ ...saleProps(), onAgeNeeded, verifiedAge: 18 });
    api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 10 });
    await act(() => result.current.complete(tenders, summary, ''));
    expect(api.call.mock.calls[1]?.[1]).toMatchObject({ verified_age: 18 });
  });

  it('stops at a company rule that could not run: nothing is booked, or queued as if offline', async () => {
    const onRefused = vi.fn();
    const onSavedOffline = vi.fn();
    const { result } = renderHook(() => useCheckout({ ...saleProps(), onRefused, onSavedOffline }));
    const message = 'Your company’s rule "Age check" could not check this, so nothing was saved.';
    api.call.mockRejectedValueOnce(
      new ErpApiError(message, 503, 'service_unavailable', {
        rule: 'custom.age_check',
        rule_title: 'Age check',
      }),
    );
    await act(() => result.current.complete(tenders, summary, ''));
    expect(result.current.payError).toBe(message);
    expect(result.current.unsettled).toBe(false);
    expect(result.current.receipt).toBeNull();
    expect(onRefused).toHaveBeenCalledTimes(1);
    expect(onSavedOffline).not.toHaveBeenCalled();
  });

  it('clears the unsettled state when the server refuses the same request', async () => {
    const { result } = renderHook(() => useCheckout(saleProps()));
    api.call.mockResolvedValueOnce(null);
    await act(() => result.current.complete(tenders, summary, ''));
    api.call.mockRejectedValueOnce(new ErpApiError('Out of stock', 422));
    await act(async () => result.current.retryUnsettled());
    expect(result.current.unsettled).toBe(false);
  });

  describe('asks for the approval before the money is taken', () => {
    const discounted = () => {
      const props = saleProps();
      return { ...props, totals: { ...props.totals, cartDiscount: 5, discount: 5, total: 5 } };
    };
    const needs = (amount: number) => ({
      required: true,
      message: 'a 50.00% discount is over your 10% limit; it needs approval',
      approval: {
        reason: 'approval_required',
        approval_action: 'apply_discount',
        resource_id: 'session-1',
        amount,
      },
    });
    const calls = (name: string) => api.call.mock.calls.filter(([fn]) => fn === name);

    it('holds the token given as payment opens and spends it once, at checkout', async () => {
      const { result } = renderHook(() => useCheckout(discounted()));
      api.call.mockResolvedValueOnce(needs(5));
      await act(async () => result.current.startPayment());
      expect(calls('checkSaleApproval')).toHaveLength(1);
      expect(result.current.approval?.need.amount).toBe(5);
      act(() => result.current.approval?.retry('tok-1'));
      expect(result.current.approval).toBeNull();
      expect(result.current.approved?.amount).toBe(5);
      expect(calls('processSaleTransaction')).toHaveLength(0);

      // Back to the cart and in again, with the same discount: it is not asked twice.
      act(() => result.current.dropApproval());
      api.call.mockResolvedValueOnce(needs(5));
      await act(async () => result.current.startPayment());
      expect(result.current.approval).toBeNull();

      api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 5 });
      await act(() => result.current.complete(tenders, summary, ''));
      expect(calls('processSaleTransaction')[0]?.[1].discount_approval_token).toBe('tok-1');
      expect(result.current.receipt?.saleId).toBe('sale-1');
      expect(result.current.approved).toBeNull();
    });

    it('asks again when the discount changed since it was approved', async () => {
      const { result } = renderHook(() => useCheckout(discounted()));
      api.call.mockResolvedValueOnce(needs(5));
      await act(async () => result.current.startPayment());
      act(() => result.current.approval?.retry('tok-1'));
      api.call.mockResolvedValueOnce(needs(7));
      await act(async () => result.current.startPayment());
      expect(result.current.approval?.need.amount).toBe(7);
      expect(result.current.approved).toBeNull();
    });

    it('asks again when the server refuses the approval it held', async () => {
      const { result } = renderHook(() => useCheckout(discounted()));
      api.call.mockResolvedValueOnce(needs(5));
      await act(async () => result.current.startPayment());
      act(() => result.current.approval?.retry('expired'));
      api.call.mockRejectedValueOnce(
        new ErpApiError('the approval expired', 403, 'FORBIDDEN', {
          ...needs(5).approval,
          reason: 'approval_refused',
        }),
      );
      await act(() => result.current.complete(tenders, summary, ''));
      expect(result.current.approval?.need.refused).toBe(true);
      expect(result.current.approved).toBeNull();
      api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 5 });
      await act(async () => result.current.approval?.retry('fresh'));
      expect(calls('processSaleTransaction')[1]?.[1].discount_approval_token).toBe('fresh');
      expect(result.current.receipt?.saleId).toBe('sale-1');
    });

    it('asks nothing for a sale without a discount, or when the check fails', async () => {
      const plain = renderHook(() => useCheckout(saleProps()));
      await act(async () => plain.result.current.startPayment());
      expect(api.call).not.toHaveBeenCalled();
      const { result } = renderHook(() => useCheckout(discounted()));
      api.call.mockRejectedValueOnce(new TypeError('Failed to fetch'));
      await act(async () => result.current.startPayment());
      expect(result.current.approval).toBeNull();
      expect(result.current.payError).toBeNull();
    });

    it('asks about the way to pay on screen before a card is charged', async () => {
      const { result } = renderHook(() => useCheckout(saleProps()));
      const refusal = 'Cards are taken from $20.';
      api.call.mockResolvedValueOnce({ required: false, blocked: true, message: refusal });
      await act(async () => result.current.payBy('card'));
      expect(calls('checkSaleApproval')[0]?.[1]).toMatchObject({
        payment_method: 'card',
        total: 10,
      });
      expect(result.current.payError).toBe(refusal);
      api.call.mockResolvedValueOnce({ required: false });
      await act(async () => result.current.payBy('cash'));
      expect(calls('checkSaleApproval')[1]?.[1]).toMatchObject({ payment_method: 'cash' });
      expect(result.current.payError).toBeNull();
    });

    it('says there is no stock to sell before the money is taken, and asks only when it may be so', async () => {
      const { result, rerender } = renderHook((props) => useCheckout(props), {
        initialProps: { ...saleProps(), shortOfStock: false },
      });
      await act(async () => result.current.startPayment());
      expect(api.call).not.toHaveBeenCalled();
      rerender({ ...saleProps(), shortOfStock: true });
      api.call.mockResolvedValueOnce({
        required: false,
        blocked: true,
        message: 'Not enough stock of Cola',
      });
      await act(async () => result.current.startPayment());
      expect(api.call.mock.calls[0]?.[0]).toBe('checkSaleApproval');
      expect(result.current.payError).toBe('Not enough stock of Cola');
      expect(result.current.approval).toBeNull();
    });

    it('drops an answer that comes after the payment was closed', async () => {
      const { result } = renderHook(() => useCheckout(discounted()));
      let answer: (value: unknown) => void = () => undefined;
      api.call.mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)));
      act(() => result.current.startPayment());
      act(() => result.current.dropApproval());
      await act(async () => answer(needs(5)));
      expect(result.current.approval).toBeNull();
    });
  });

  it('sends the order type and service charge, and lists the charge on the receipt', async () => {
    const props = saleProps();
    const order = {
      ...props,
      orderType: 'dine_in' as const,
      totals: {
        ...props.totals,
        serviceCharge: { pct: 10, amount: 1, tax: 0 },
        total: 11,
      },
    };
    const paid: readonly TenderEntry[] = [{ id: 'cash-1', method: 'cash', amount: 11 }];
    const { result } = renderHook(() => useCheckout(order));
    api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 11 });
    await act(() => result.current.complete(paid, summarizeTenders(11, paid, 2, money), ''));
    const request = { order_type: 'dine_in', service_charge: 1, subtotal: 10, total: 11 };
    expect(api.call.mock.calls[0]?.[1]).toMatchObject(request);
    expect(result.current.receipt).toMatchObject({ subtotal: 11, total: 11, orderType: 'dine_in' });
    expect(result.current.receipt?.lines).toEqual([
      { name: 'Product', quantity: 1, amount: 10 },
      { name: 'Service charge 10%', quantity: 1, amount: 1, serviceCharge: true },
    ]);
  });

  it('names the online order a sale pays for', async () => {
    const onlineOrder = { id: 'o1', number: 'WEB-7', total: 10 };
    const { result } = renderHook(() => useCheckout({ ...saleProps(), onlineOrder }));
    api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 10 });
    await act(() => result.current.complete(tenders, summary, 'Rush'));
    expect(api.call.mock.calls[0]?.[1]).toMatchObject({
      online_order_id: 'o1',
      notes: 'Online order WEB-7 · Rush',
    });
    cleanup();
    const plain = renderHook(() => useCheckout(saleProps()));
    api.call.mockResolvedValueOnce({ sale_id: 'sale-2', total: 10 });
    await act(() => plain.result.current.complete(tenders, summary, ''));
    expect(api.call.mock.calls[1]?.[1]).not.toHaveProperty('online_order_id');
  });

  it('queues a hospitality sale offline with the tickets and table it has to settle', async () => {
    const stored = new Map<string, string>();
    vi.stubGlobal('indexedDB', undefined);
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => stored.get(key) ?? null,
      setItem: (key: string, value: string) => void stored.set(key, value),
    });
    const kitchen = { ticketIds: ['kt-1'], tableLayoutId: 'tbl-4', tableLabel: 'Table 4' };
    const props = { ...saleProps(), kitchen, orderType: 'dine_in' as const };
    const { result } = renderHook(() => useCheckout(props));
    api.call.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await act(() => result.current.complete(tenders, summary, ''));
    expect(props.onSavedOffline).toHaveBeenCalledTimes(1);
    expect(result.current.receipt).toMatchObject({ saleId: '', offline: true, total: 10 });
    const queue = [...stored.values()].find((value) => value.startsWith('['));
    const [queued] = JSON.parse(queue ?? '[]') as {
      kitchen?: unknown;
      payload?: Record<string, unknown>;
    }[];
    expect(queued?.kitchen).toEqual(kitchen);
    expect(queued?.payload).toMatchObject({ order_type: 'dine_in' });
  });

  it('does not queue a sale paid from a gift card balance while offline', async () => {
    const stored = new Map<string, string>();
    vi.stubGlobal('indexedDB', undefined);
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => stored.get(key) ?? null,
      setItem: (key: string, value: string) => void stored.set(key, value),
    });
    const giftCard: readonly TenderEntry[] = [
      {
        id: 'gc-1',
        method: 'gift_card',
        amount: 10,
        cardId: 'card-1',
        code: 'GC1',
        token: 't',
        balance: 50,
      },
    ];
    const props = saleProps();
    const { result } = renderHook(() => useCheckout(props));
    api.call.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await act(() =>
      result.current.complete(giftCard, summarizeTenders(10, giftCard, 2, money), ''),
    );
    expect(props.onSavedOffline).not.toHaveBeenCalled();
    expect(stored.size).toBe(0);
    expect(result.current.payError).toContain('needs the server');
    const firstKey = api.call.mock.calls[0]?.[1].idempotency_key;
    api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 10 });
    await act(() =>
      result.current.complete(giftCard, summarizeTenders(10, giftCard, 2, money), ''),
    );
    expect(api.call.mock.calls[1]?.[1].idempotency_key).toBe(firstKey);
  });

  it('lets the cashier take cash instead when the connection went before the sale was sent', async () => {
    const credit: readonly TenderEntry[] = [
      {
        id: 'ex-1',
        method: 'exchange_credit',
        amount: 10,
        balance: 10,
        returnId: 'ret-1',
        originalSaleId: 'sale-0',
      },
    ];
    vi.mocked(evaluatePosCheckoutValidate).mockRejectedValueOnce(new TypeError('Failed to fetch'));
    const { result } = renderHook(() => useCheckout(saleProps()));
    await act(() => result.current.complete(credit, summarizeTenders(10, credit, 2, money), ''));
    expect(api.call).not.toHaveBeenCalled();
    expect(result.current.payError).toContain('take cash or card instead');
    expect(result.current.unsettled).toBe(false);
  });

  it('asks the checkout rule about every way the sale is paid', async () => {
    const mixed: readonly TenderEntry[] = [
      {
        id: 'g',
        method: 'gift_card',
        amount: 4,
        cardId: 'card-1',
        code: 'GC-1',
        token: 'pin',
        balance: 4,
      },
      { id: 'c', method: 'card', amount: 3, reference: '' },
      { id: 'k', method: 'cash', amount: 5 },
    ];
    vi.mocked(evaluatePosCheckoutValidate).mockClear();
    vi.mocked(evaluatePosCheckoutValidate).mockResolvedValueOnce({
      valid: false,
      rejectionReason: 'No cash above 2 today',
      usedLogic: true,
    });
    const { result, rerender } = renderHook((props) => useCheckout(props), {
      initialProps: { ...saleProps(), onlineOrder: null as OnlineOrderRef | null },
    });
    await act(() => result.current.complete(mixed, summarizeTenders(10, mixed, 2, money), ''));
    expect(evaluatePosCheckoutValidate).toHaveBeenLastCalledWith(
      expect.objectContaining({
        cartTotal: 6,
        paymentMethod: 'split',
        channel: 'pos',
        paymentAmounts: { gift_card: 4, card: 3, cash: 3 },
      }),
    );
    expect(result.current.payError).toBe('No cash above 2 today');
    expect(api.call).not.toHaveBeenCalled();

    rerender({ ...saleProps(), onlineOrder: { id: 'order-1', number: 'W-1', total: 10 } });
    api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 10 });
    await act(() => result.current.complete(tenders, summary, ''));
    expect(evaluatePosCheckoutValidate).toHaveBeenLastCalledWith(
      expect.objectContaining({ paymentMethod: 'cash', amountReceived: 10, channel: 'web' }),
    );
  });

  it('sells gift cards online only: a dropped connection queues nothing and keeps the key', async () => {
    const stored = new Map<string, string>();
    vi.stubGlobal('indexedDB', undefined);
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => stored.get(key) ?? null,
      setItem: (key: string, value: string) => void stored.set(key, value),
    });
    const props = { ...saleProps(), lines: [giftCardLine({ amount: 10, decimals: 2 })] };
    const { result } = renderHook(() => useCheckout(props));
    api.call.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await act(() => result.current.complete(tenders, summary, ''));
    expect(props.onSavedOffline).not.toHaveBeenCalled();
    expect(stored.size).toBe(0);
    expect(result.current.payError).toContain('Gift cards are sold only online');
    const firstKey = api.call.mock.calls[0]?.[1].idempotency_key;
    expect(api.call.mock.calls[0]?.[1].items[0]).toMatchObject({
      product_id: 'gift_card',
      is_gift_card: true,
      unit_price: 10,
    });
    api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 10 });
    await act(() => result.current.complete(tenders, summary, ''));
    expect(api.call.mock.calls[1]?.[1].idempotency_key).toBe(firstKey);
  });

  it('sends the units a tracked line takes, prints them, and asks for those the server misses', async () => {
    const onTrackingNeeded = vi.fn();
    const { result, rerender } = renderHook((props) => useCheckout(props), {
      initialProps: { ...saleProps(), onTrackingNeeded, unitsOf: () => ({}) },
    });
    api.call.mockRejectedValueOnce(
      new ErpApiError('Product is sold by serial number', 400, 'validation', {
        reason: 'tracking_required',
        tracks: 'serial',
        product_ids: ['p1'],
      }),
    );
    await act(() => result.current.complete(tenders, summary, ''));
    expect(onTrackingNeeded).toHaveBeenCalledWith(['p1'], 'serial');
    rerender({
      ...saleProps(),
      onTrackingNeeded,
      unitsOf: () => ({ serial_numbers: ['SN-1'] }),
    });
    api.call.mockResolvedValueOnce({ sale_id: 'sale-1', total: 10 });
    await act(() => result.current.complete(tenders, summary, ''));
    expect(api.call.mock.calls[1]?.[1].items).toMatchObject([
      { product_id: 'p1', serial_numbers: ['SN-1'] },
    ]);
    expect(result.current.receipt?.lines[0]?.name).toBe('Product · Serial SN-1');
  });

  it('never queues tracked goods offline: a dropped connection says so and keeps the key', async () => {
    const props = saleProps();
    const { result } = renderHook(() =>
      useCheckout({ ...props, lines: [{ ...props.lines[0]!, tracks: 'serial' }] }),
    );
    api.call.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await act(() => result.current.complete(tenders, summary, ''));
    expect(result.current.payError).toMatch(/serial numbers or batches are sold only online/);
    expect(props.onSavedOffline).not.toHaveBeenCalled();
    expect(result.current.unsettled).toBe(true);
  });

  it("shows a new card's PIN once, from memory: not on the receipt, in storage, or after the next sale", async () => {
    const stored = new Map<string, string>();
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => stored.get(key) ?? null,
      setItem: (key: string, value: string) => void stored.set(key, value),
    });
    const props = { ...saleProps(), lines: [giftCardLine({ amount: 10, decimals: 2 })] };
    const { result } = renderHook(() => useCheckout(props));
    api.call.mockResolvedValueOnce({
      sale_id: 'sale-1',
      total: 10,
      gift_cards: [{ card_id: 'c1', card_number: 'GC-NEW1', pin: '9137', amount: 10, balance: 10 }],
    });
    await act(() => result.current.complete(tenders, summary, ''));
    expect(result.current.issuedCards).toMatchObject([{ number: 'GC-NEW1', pin: '9137' }]);
    expect(JSON.stringify(result.current.receipt)).not.toContain('9137');
    expect(result.current.receipt?.lines).toEqual([
      { name: 'New gift card', quantity: 1, amount: 10 },
    ]);
    expect(stored.size).toBe(0);
    act(() => result.current.reset());
    expect(result.current.issuedCards).toEqual([]);
  });

  it('prints the event tickets a sale issued on its receipt', async () => {
    const { result } = renderHook(() => useCheckout(saleProps()));
    api.call.mockResolvedValueOnce({
      sale_id: 'sale-2',
      total: 40,
      tickets: [
        { id: 't1', code: 'TKT-AAA', name: 'Standing', line: 0 },
        { id: 't2', code: 'TKT-BBB', name: 'Standing', line: 0 },
        { id: 't3', code: '', name: 'Standing', line: 0 },
      ],
    });
    await act(() => result.current.complete(tenders, summary, ''));
    expect(result.current.receipt?.tickets).toEqual([
      { code: 'TKT-AAA', name: 'Standing' },
      { code: 'TKT-BBB', name: 'Standing' },
    ]);
  });

  it('keeps the cart when the network and persistent queue storage both fail', async () => {
    const props = saleProps();
    const { result } = renderHook(() => useCheckout(props));
    vi.stubGlobal('indexedDB', undefined);
    vi.stubGlobal('localStorage', {
      getItem: () => null,
      setItem: () => {
        throw new Error('Quota exceeded');
      },
    });
    api.call.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await act(() => result.current.complete(tenders, summary, ''));
    expect(props.onSavedOffline).not.toHaveBeenCalled();
    expect(result.current.receipt).toBeNull();
    expect(result.current.payError).toContain('Could not save the offline queue');
    expect(result.current.busy).toBe(false);
  });

  it('does not acknowledge an unconfirmed return and keeps its retry key', async () => {
    const picks: never[] = [];
    const { result } = renderHook(() =>
      useReturnRefund({ saleId: 'sale-1', picks, method: 'cash' }),
    );
    api.call.mockResolvedValueOnce({ return_number: 'RET-1', net_refund: 10 });
    await act(() => result.current.refund({ sale_id: 'sale-1' }));
    expect(result.current.done).toBeNull();
    expect(result.current.error).toContain('did not confirm the return');
    const firstKey = api.call.mock.calls[0]?.[1].idempotency_key;
    api.call.mockResolvedValueOnce({
      return_id: 'return-1',
      return_number: 'RET-1',
      net_refund: 10,
      refunds: [],
    });
    await act(() => result.current.refund({ sale_id: 'sale-1' }));
    expect(result.current.done?.number).toBe('RET-1');
    expect(vi.mocked(refreshRegisterStock).mock.calls).toEqual([[undefined]]);
    expect(api.call.mock.calls[1]?.[1].idempotency_key).toBe(firstKey);
    expect(invalidateErpResources).toHaveBeenCalledWith('pos:till-summary:');
    expect(invalidateErpResources).toHaveBeenCalledWith('pos:shift-report:');
  });

  it('reads the stock of the returned products again', async () => {
    const picks: never[] = [];
    const { result } = renderHook(() =>
      useReturnRefund({ saleId: 'sale-1', picks, method: 'cash' }),
    );
    api.call.mockResolvedValueOnce({ return_id: 'return-1', return_number: 'RET-1' });
    await act(() =>
      result.current.refund({ sale_id: 'sale-1', items: [{ product_id: 'p3', quantity: 1 }] }),
    );
    expect(vi.mocked(refreshRegisterStock).mock.calls).toEqual([[['p3']]]);
  });
});
