import { describe, expect, it } from 'vitest';
import { cartTotals, type CartLine } from './cart';
import { giftCardLine } from './giftCardSale';
import {
  buildCheckoutPayload,
  maxPointsFor,
  pointsRedeemable,
  pointsValue,
  quickCash,
  receiptTendersFromPayments,
  STORED_VALUE_PAYS_NO_TIP,
  summarizeTenders,
  tenderLines,
  type TenderEntry,
} from './tender';

const usd = (n: number) => n.toFixed(2);

const gift = (amount: number, balance = 50): TenderEntry => ({
  id: 'g',
  method: 'gift_card',
  amount,
  cardId: 'card-1',
  code: 'GC-0001234',
  token: 'tok',
  balance,
});

describe('POS split tender', () => {
  it('settles gift cards and points first and gives change only out of cash', () => {
    const s = summarizeTenders(
      42.5,
      [
        gift(10),
        { id: 'c', method: 'card', amount: 20, reference: 'A1' },
        { id: 'k', method: 'cash', amount: 20 },
      ],
      2,
      usd,
    );
    expect(s).toMatchObject({ paid: 50, outstanding: 0, change: 7.5, ready: true, problems: [] });
  });

  it('refuses a card over what is left, a gift card over its balance, and points worth too much', () => {
    expect(
      summarizeTenders(10, [{ id: 'c', method: 'card', amount: 12, reference: '' }], 2, usd)
        .problems,
    ).toEqual(['Card payments are more than what is left to pay.']);
    expect(summarizeTenders(10, [gift(8, 5)], 2, usd).problems).toContain(
      'Gift card GC-0001234 holds only 5.00.',
    );
    expect(
      summarizeTenders(
        10,
        [gift(6), { id: 'l', method: 'loyalty', points: 500, amount: 5 }],
        2,
        usd,
      ).problems,
    ).toEqual(['Points are worth more than what is left to pay.']);
    const short = summarizeTenders(10, [{ id: 'k', method: 'cash', amount: 4 }], 2, usd);
    expect(short).toMatchObject({ outstanding: 6, ready: false });
  });

  it('keeps stored value off the tip, which the drawer pays out in cash', () => {
    // A 10.00 sale with a 2.00 tip: the gift card may pay the 10, not the 12.
    expect(summarizeTenders(12, [gift(12)], 2, usd, 10).problems).toEqual([
      STORED_VALUE_PAYS_NO_TIP,
    ]);
    const tipInCash = summarizeTenders(
      12,
      [gift(10), { id: 'k', method: 'cash', amount: 2 }],
      2,
      usd,
      10,
    );
    expect(tipInCash).toMatchObject({ outstanding: 0, ready: true });
  });

  it("values points at the server's rate, and at nothing when no program gives them a value", () => {
    expect(pointsValue(250, 0.02, 2)).toBe(5);
    expect(maxPointsFor(3.3, 1000, 0.01)).toBe(330);
    expect(maxPointsFor(3.3, 100, 0.01)).toBe(100);
    // No 0.01 fallback: checkout refuses points the program does not value.
    expect(pointsRedeemable(0)).toBe(false);
    expect(pointsValue(250, 0, 2)).toBe(0);
    expect(maxPointsFor(3.3, 1000, 0)).toBe(0);
    expect(maxPointsFor(3.3, 1000, Number.NaN)).toBe(0);
    expect(quickCash(13.2, 2)).toEqual([13.2, 15, 20, 50, 100]);
    expect(quickCash(66.99, 2)).toEqual([66.99, 70, 100, 200]);
    expect(quickCash(200, 2)).toEqual([200]);
  });

  it('sends a gift card line whole, as is_gift_card, with the topped-up card number', () => {
    const lines: CartLine[] = [
      { key: 'p1:', productId: 'p1', name: 'Mug', quantity: 1, tax: null },
      giftCardLine({ amount: 50, decimals: 2 }),
      giftCardLine({ amount: 20, number: ' gc-77ab ', decimals: 2 }),
    ];
    const totals = cartTotals(
      [
        { quantity: 1, unitPrice: 10, taxRate: 10 },
        { quantity: 1, unitPrice: 50, taxRate: 0, discountable: false },
        { quantity: 1, unitPrice: 20, taxRate: 0, discountable: false },
      ],
      { kind: 'percent', value: 50, reason: 'Promo' },
      { decimals: 2, pricesIncludeTax: false },
    );
    const tenders: TenderEntry[] = [{ id: 'k', method: 'cash', amount: totals.total }];
    const payload = buildCheckoutPayload({
      session: { id: 's1', register_id: 'r1' },
      customer: null,
      lines: lines.map((line, i) => ({ line, unitPrice: [10, 50, 20][i] ?? 0 })),
      totals,
      currency: 'USD',
      decimals: 2,
      tenders,
      summary: summarizeTenders(totals.total, tenders, 2, usd),
      formatAmount: usd,
      idempotencyKey: 'k1',
    });
    // The cart discount comes off the mug only: gift card value is loaded in full.
    expect(payload).toMatchObject({ subtotal: 80, discount: 5, tax: 0.5, total: 75.5 });
    const items = payload['items'] as Record<string, unknown>[];
    expect(items[1]).toEqual({
      product_id: 'gift_card',
      product_name: 'New gift card',
      quantity: 1,
      unit_price: 50,
      discount_total: 0,
      tax_total: 0,
      line_total: 50,
      is_gift_card: true,
    });
    expect(items[2]).toMatchObject({
      is_gift_card: true,
      gift_card_number: 'GC-77AB',
      line_total: 20,
    });
  });

  it('takes what a guest paid online as a tender of its own, never more than is held', () => {
    const prepaid = (amount: number, balance = 80): TenderEntry => ({
      id: 'prepaid',
      method: 'prepaid_order',
      amount,
      balance,
    });
    expect(summarizeTenders(80, [prepaid(80)], 2, usd)).toMatchObject({
      prepaid: 80,
      card: 0,
      cash: 0,
      paid: 80,
      outstanding: 0,
      change: 0,
      ready: true,
    });
    expect(summarizeTenders(95, [prepaid(80)], 2, usd)).toMatchObject({
      outstanding: 15,
      ready: false,
    });
    expect(summarizeTenders(80, [prepaid(90, 80)], 2, usd).problems).toContain(
      'The guest paid only 80.00 online.',
    );
    // It pays for the order, not for a tip.
    expect(summarizeTenders(90, [prepaid(90, 90)], 2, usd, 80).problems).toContain(
      STORED_VALUE_PAYS_NO_TIP,
    );
    expect(tenderLines([prepaid(80)])).toEqual([{ label: 'Paid online', amount: 80 }]);

    const lines: CartLine[] = [
      { key: 'p1:', productId: 'p1', name: 'Meal', quantity: 1, tax: null },
    ];
    const totals = cartTotals([{ quantity: 1, unitPrice: 95, taxRate: 0 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
    });
    const build = (tenders: TenderEntry[]) =>
      buildCheckoutPayload({
        session: { id: 's1', register_id: 'r1' },
        customer: null,
        lines: lines.map((line) => ({ line, unitPrice: 95 })),
        totals,
        currency: 'USD',
        decimals: 2,
        tenders,
        summary: summarizeTenders(totals.total, tenders, 2, usd),
        onlineOrderId: 'o1',
        formatAmount: usd,
        idempotencyKey: 'k1',
      });
    expect(build([prepaid(95, 95)])).toMatchObject({
      payment_method: 'prepaid_order',
      amount_received: 95,
      change_given: 0,
      online_order_id: 'o1',
    });
    expect(build([prepaid(95, 95)])).not.toHaveProperty('split_payments');
    expect(build([prepaid(80), { id: 'k', method: 'cash', amount: 20 }])).toMatchObject({
      payment_method: 'split',
      split_payments: [
        { method: 'prepaid_order', amount: 80 },
        { method: 'cash', amount: 20 },
      ],
      amount_received: 100,
      change_given: 5,
      online_order_id: 'o1',
    });
  });

  it('builds a split sale: cash + card in split_payments, gift cards and points beside them', () => {
    const lines: CartLine[] = [
      {
        key: 'p1:',
        productId: 'p1',
        name: 'Mug',
        quantity: 2,
        tax: null,
        discount: { kind: 'price', value: 9, reason: 'Chipped' },
      },
    ];
    const totals = cartTotals(
      [{ quantity: 2, unitPrice: 10, taxRate: 0, discount: lines[0]?.discount }],
      null,
      {
        decimals: 2,
        pricesIncludeTax: false,
      },
    );
    const tenders: TenderEntry[] = [
      gift(5),
      { id: 'l', method: 'loyalty', points: 100, amount: 1 },
      { id: 'c', method: 'card', amount: 7, reference: ' T9 ' },
      { id: 'k', method: 'cash', amount: 10 },
    ];
    const summary = summarizeTenders(totals.total, tenders, 2, usd);
    expect(summary).toMatchObject({ ready: true, change: 5 });
    const payload = buildCheckoutPayload({
      session: { id: 's1', register_id: 'r1' },
      customer: { id: 'c1', name: 'Mona' },
      lines: lines.map((line) => ({ line, unitPrice: 10 })),
      totals,
      currency: 'USD',
      decimals: 2,
      tenders,
      summary,
      formatAmount: usd,
      idempotencyKey: 'k1',
    });
    expect(payload).toMatchObject({
      customer_id: 'c1',
      subtotal: 20,
      discount: 2,
      total: 18,
      payment_method: 'split',
      split_payments: [
        { method: 'card', amount: 7 },
        { method: 'cash', amount: 10 },
      ],
      amount_received: 17,
      change_given: 5,
      gift_card_redemptions: [{ card_id: 'card-1', amount: 5 }],
      gift_card_tokens: { 'card-1': 'tok' },
      loyalty_points_redeemed: 100,
      loyalty_discount: 1,
      payment_details: { card_references: [{ amount: 7, reference: 'T9' }] },
    });
    expect((payload['items'] as unknown[])[0]).toMatchObject({
      discount_total: 2,
      line_total: 18,
      price_override: true,
      notes: 'Price override to 9.00: Chipped',
    });
  });

  it('marks a line as repriced only when a new price took something off', () => {
    const repriced = (discount: CartLine['discount']) => {
      const line: CartLine = { key: 'p1', productId: 'p1', name: 'Mug', quantity: 1, tax: null };
      const totals = cartTotals([{ quantity: 1, unitPrice: 10, taxRate: 0, discount }], null, {
        decimals: 2,
        pricesIncludeTax: false,
      });
      const tenders: TenderEntry[] = [{ id: 'k', method: 'cash', amount: totals.total }];
      const payload = buildCheckoutPayload({
        session: { id: 's1', register_id: 'r1' },
        customer: null,
        lines: [{ line: { ...line, discount }, unitPrice: 10 }],
        totals,
        currency: 'USD',
        decimals: 2,
        tenders,
        summary: summarizeTenders(totals.total, tenders, 2, usd),
        formatAmount: usd,
        idempotencyKey: 'k1',
      });
      return (payload['items'] as Record<string, unknown>[])[0]?.['price_override'];
    };
    expect(repriced({ kind: 'price', value: 9, reason: 'Chipped' })).toBe(true);
    expect(repriced({ kind: 'price', value: 10, reason: 'Checked' })).toBeUndefined();
    expect(repriced({ kind: 'percent', value: 10, reason: 'Chipped' })).toBeUndefined();
    expect(repriced(null)).toBeUndefined();
  });

  it('sends references and the account amount, and refuses what the server would', () => {
    const totals = cartTotals([{ quantity: 1, unitPrice: 30, taxRate: 0 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
    });
    const send = (tenders: readonly TenderEntry[]) =>
      buildCheckoutPayload({
        session: { id: 's1', register_id: 'r1' },
        customer: { id: 'c1', name: 'Mona' },
        lines: [
          {
            line: { key: 'p', productId: 'p', name: 'Pen', quantity: 1, tax: null },
            unitPrice: 30,
          },
        ],
        totals,
        currency: 'USD',
        decimals: 2,
        tenders,
        summary: summarizeTenders(30, tenders, 2, usd),
        formatAmount: usd,
        idempotencyKey: 'k',
      });
    expect(
      send([
        { id: 'a', method: 'account_credit', amount: 10, balance: 50 },
        { id: 'q', method: 'check', amount: 15, reference: ' 0042 ' },
        { id: 'k', method: 'cash', amount: 5 },
      ]),
    ).toMatchObject({
      payment_method: 'split',
      amount_to_account: 10,
      amount_received: 20,
      payment_details: { tender_references: [{ method: 'check', amount: 15, reference: '0042' }] },
    });
    expect(send([{ id: 'a', method: 'account_credit', amount: 30, balance: 50 }])).toMatchObject({
      payment_method: 'account_credit',
      amount_to_account: 30,
      amount_received: 0,
    });
    expect(
      summarizeTenders(30, [{ id: 'a', method: 'account_credit', amount: 30, balance: 20 }], 2, usd)
        .problems,
    ).toEqual(['The credit limit leaves only 20.00.']);
    // The account cannot carry the tip.
    expect(
      summarizeTenders(
        33,
        [{ id: 'a', method: 'account_credit', amount: 33, balance: 50 }],
        2,
        usd,
        30,
      ).problems,
    ).toEqual([STORED_VALUE_PAYS_NO_TIP]);
    expect(
      summarizeTenders(
        30,
        [{ id: 'w', method: 'mobile_payment', amount: 30, reference: ' ' }],
        2,
        usd,
      ).problems,
    ).toEqual(['Type the wallet’s transaction number.']);
  });

  it('stops a reference the server would refuse, before an offline sale is queued with it', () => {
    const transfer = (reference: string) =>
      summarizeTenders(20, [{ id: 'b', method: 'bank_transfer', amount: 20, reference }], 2, usd);
    expect(transfer('7'.repeat(64)).ready).toBe(true);
    const pasted = transfer(`You received 20.00 from Mona. ${'7'.repeat(64)}`);
    expect(pasted.ready).toBe(false);
    expect(pasted.problems).toEqual([
      'Type only the number: a payment reference has at most 64 characters.',
    ]);
  });

  it('sends the order type, and the service charge apart from the goods', () => {
    const line: CartLine = { key: 'p1:', productId: 'p1', name: 'Soup', quantity: 1, tax: null };
    const totals = cartTotals([{ quantity: 1, unitPrice: 20, taxRate: 0 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
      serviceCharge: { pct: 10, taxRate: 0 },
    });
    const tenders: TenderEntry[] = [{ id: 'k', method: 'cash', amount: 22 }];
    const request = (orderType?: 'dine_in' | 'takeaway', salesRepId?: string) =>
      buildCheckoutPayload({
        session: { id: 's1', register_id: 'r1' },
        customer: null,
        lines: [{ line, unitPrice: 20 }],
        totals: orderType === 'takeaway' ? { ...totals, serviceCharge: undefined } : totals,
        currency: 'USD',
        decimals: 2,
        tenders,
        summary: summarizeTenders(totals.total, tenders, 2, usd),
        orderType,
        salesRepId,
        formatAmount: usd,
        idempotencyKey: 'k1',
      });
    expect(request('dine_in')).toMatchObject({
      order_type: 'dine_in',
      service_charge: 2,
      subtotal: 20,
      total: 22,
    });
    expect(request('dine_in')['items']).toHaveLength(1);
    expect(request('takeaway')).toMatchObject({ order_type: 'takeaway' });
    expect(request('takeaway')).not.toHaveProperty('service_charge');
    expect(request()).not.toHaveProperty('order_type');
    expect(request(undefined, 'e7')).toMatchObject({ sales_rep_id: 'e7' });
    expect(request(undefined, '')).not.toHaveProperty('sales_rep_id');
  });

  it('prints the kept reference beside its payment', () => {
    const payments = [
      { status: 'completed', payment_method: 'check', amount: 15 },
      { status: 'completed', payment_method: 'cash', amount: 5 },
    ];
    const details = { tender_references: [{ method: 'check', amount: 15, reference: '0042' }] };
    expect(receiptTendersFromPayments(payments, 1, details)).toEqual([
      { label: 'Check · 0042', amount: 15 },
      { label: 'Cash', amount: 6 },
    ]);
  });

  it('sends one tender as that method, and a sale gift cards cover as gift_card', () => {
    const totals = cartTotals([{ quantity: 1, unitPrice: 5, taxRate: 0 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
    });
    const base = {
      session: { id: 's1', register_id: 'r1' },
      customer: null,
      lines: [
        { line: { key: 'p', productId: 'p', name: 'Pen', quantity: 1, tax: null }, unitPrice: 5 },
      ],
      totals,
      currency: 'USD',
      decimals: 2,
      formatAmount: usd,
      idempotencyKey: 'k',
    };
    const cash: TenderEntry[] = [{ id: 'k', method: 'cash', amount: 20 }];
    const one = buildCheckoutPayload({
      ...base,
      tenders: cash,
      summary: summarizeTenders(5, cash, 2, usd),
    });
    expect(one).toMatchObject({ payment_method: 'cash', amount_received: 20, change_given: 15 });
    expect(one).not.toHaveProperty('split_payments');
    const cards: TenderEntry[] = [gift(5)];
    const covered = buildCheckoutPayload({
      ...base,
      tenders: cards,
      summary: summarizeTenders(5, cards, 2, usd),
    });
    expect(covered).toMatchObject({ payment_method: 'gift_card', amount_received: 0 });
    const points: TenderEntry[] = [{ id: 'l0', method: 'loyalty', points: 500, amount: 5 }];
    expect(
      buildCheckoutPayload({
        ...base,
        tenders: points,
        summary: summarizeTenders(5, points, 2, usd),
      }),
    ).toMatchObject({ payment_method: 'loyalty_points', loyalty_points_redeemed: 500 });
    // A sale discounted to nothing takes no tender: it is not recorded as a points sale.
    const free = buildCheckoutPayload({
      ...base,
      tenders: [],
      summary: summarizeTenders(0, [], 2, usd),
    });
    expect(free).toMatchObject({ payment_method: 'cash', amount_received: 0, change_given: 0 });
    expect(free).not.toHaveProperty('loyalty_points_redeemed');
    expect(tenderLines(cards)).toEqual([{ label: 'Gift card ·1234', amount: 5 }]);
    expect(
      tenderLines([
        { id: 'l1', method: 'loyalty', points: 1, amount: 0.01 },
        { id: 'l2', method: 'loyalty', points: 2, amount: 0.02 },
        { id: 'sc1', method: 'store_credit', amount: 5, balance: 10 },
        {
          id: 'ex1',
          method: 'exchange_credit',
          amount: 10,
          balance: 10,
          returnId: 'ret-1',
          originalSaleId: 'sale-0',
        },
      ]).map((t) => t.label),
    ).toEqual(['1 point', '2 points', 'Store credit', 'Exchange credit']);
  });

  it('sends an open-price line at its open price, leaving the modifiers to the server', () => {
    const totals = cartTotals([{ quantity: 1, unitPrice: 27, taxRate: 0 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
    });
    const tenders: TenderEntry[] = [{ id: 'k', method: 'cash', amount: 27 }];
    const payload = buildCheckoutPayload({
      session: { id: 's1', register_id: 'r1' },
      customer: null,
      lines: [
        {
          line: {
            key: 'p',
            productId: 'p',
            name: 'Market fish',
            quantity: 1,
            tax: null,
            openPrice: 25,
            modifiers: [{ id: 'm1', name: 'Grilled', priceDelta: 2 }],
          },
          unitPrice: 27,
        },
      ],
      totals,
      currency: 'USD',
      decimals: 2,
      formatAmount: usd,
      idempotencyKey: 'k',
      tenders,
      summary: summarizeTenders(27, tenders, 2, usd),
    });
    expect(payload['items']).toEqual([
      expect.objectContaining({
        unit_price: 25,
        open_price: true,
        modifier_option_ids: ['m1'],
        line_total: 27,
      }),
    ]);
    expect(payload).toMatchObject({ subtotal: 27, total: 27 });
  });

  it('validates store_credit & exchange_credit balances and forwards tip, promo, and exchange payload fields', () => {
    const badCredit = summarizeTenders(
      20,
      [{ id: 'sc1', method: 'store_credit', amount: 25, balance: 10 }],
      2,
      usd,
    );
    expect(badCredit.ready).toBe(false);
    expect(badCredit.problems[0]).toMatch(/Store credit holds only/);

    const totals = cartTotals([{ quantity: 1, unitPrice: 30, taxRate: 0 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
      promoDiscount: 5,
    });
    const tenders: TenderEntry[] = [
      { id: 'sc1', method: 'store_credit', amount: 10, balance: 15 },
      {
        id: 'ex1',
        method: 'exchange_credit',
        amount: 10,
        balance: 10,
        returnId: 'ret-99',
        originalSaleId: 'sale-88',
      },
      { id: 'c1', method: 'cash', amount: 10 },
    ];
    // Due = 25 sale + 5 tip = 30
    const summary = summarizeTenders(30, tenders, 2, usd);
    expect(summary.ready).toBe(true);
    expect(summary.change).toBe(0);

    const payload = buildCheckoutPayload({
      session: { id: 's1', register_id: 'r1' },
      customer: { id: 'cust-1', name: 'Nadia' },
      lines: [
        {
          line: { key: 'p', productId: 'p', name: 'Coat', quantity: 1, tax: null },
          unitPrice: 30,
        },
      ],
      totals,
      currency: 'USD',
      decimals: 2,
      tenders,
      summary,
      tipAmount: 5,
      appliedPromotions: [
        {
          promotion_id: 'promo-1',
          promotion_name: 'Winter',
          type: 'fixed',
          discount: 5,
          coupon_code: 'WIN5',
        },
      ],
      couponCode: 'WIN5',
      couponDiscount: 5,
      formatAmount: usd,
      idempotencyKey: 'idem-ex',
    });
    expect(payload).toMatchObject({
      payment_method: 'split',
      tip_amount: 5,
      discount: 5,
      coupon_code: 'WIN5',
      coupon_discount: 5,
      payment_details: {
        exchange_return_id: 'ret-99',
        original_sale_id: 'sale-88',
      },
    });
  });
});
