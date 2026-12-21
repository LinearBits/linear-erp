import { describe, expect, it } from 'vitest';
import {
  offlineRefund,
  parseRefunds,
  refundedThrough,
  saleAgeDays,
  saleLines,
  saleReturnable,
  saleTenderMethods,
  type ReturnPreview,
} from './returns';

const NOW = Date.parse('2026-11-20T10:00:00Z');

describe('saleAgeDays', () => {
  it('counts whole days since the sale, falling back to when it was created', () => {
    expect(saleAgeDays({ sale_date: '2026-11-18T09:00:00Z' }, NOW)).toBe(2);
    expect(saleAgeDays({ created_at: '2026-11-19T11:00:00Z' }, NOW)).toBe(0);
    expect(saleAgeDays({ sale_date: '2026-11-10T10:00:00Z', created_at: '2026-01-01' }, NOW)).toBe(
      10,
    );
  });

  it('reads a missing, unreadable, or future date as a sale from today', () => {
    expect(saleAgeDays(undefined, NOW)).toBe(0);
    expect(saleAgeDays({}, NOW)).toBe(0);
    expect(saleAgeDays({ sale_date: 'not a date' }, NOW)).toBe(0);
    expect(saleAgeDays({ sale_date: '2026-12-01T00:00:00Z' }, NOW)).toBe(0);
  });
});

const VALID: ReturnPreview = {
  valid: true,
  reason: '',
  reasonCode: '',
  issues: [],
  subtotal: 10,
  tax: 0,
  fee: 0,
  net: 10,
  needsApproval: false,
};
const split = (...methods: string[]) => ({
  payment_method: 'split',
  raw_payload: { payment_details: { split_payments: methods.map((method) => ({ method })) } },
});

describe('saleTenderMethods', () => {
  it('reads split payments, or the one payment method', () => {
    expect(saleTenderMethods({ payment_method: 'Cash' })).toEqual(['cash']);
    expect(saleTenderMethods(split('cash', 'card', 'cash'))).toEqual(['cash', 'card']);
    expect(saleTenderMethods({})).toEqual([]);
  });

  it('adds the points and gift cards that settled part of the sale first', () => {
    expect(
      saleTenderMethods({
        payment_method: 'cash',
        raw_payload: {
          payment_details: {
            loyalty: { points_redeemed: 200, discount: 2 },
            gift_card_redemptions: [{ card_id: 'c1', amount: 5 }],
          },
        },
      }),
    ).toEqual(['cash', 'loyalty_points', 'gift_card']);
  });
});

describe('gift card lines on a sale', () => {
  const SOLD = {
    status: 'completed',
    items: [
      { product_id: 'p1', product_name: 'Mug', quantity: 1, unit_price: 10 },
      // As the server stores it: rewritten to its system product.
      {
        product_id: 'sys-gc',
        product_name: 'Gift Card',
        sku: 'SYS-GIFT-CARD',
        is_gift_card: true,
        quantity: 1,
        unit_price: 50,
      },
      { product_id: 'sys-gc', sku: 'SYS-GIFT-CARD', gift_card_number: 'GC-1', quantity: 1 },
    ],
  };

  it('are never offered for a return', () => {
    expect(saleLines(SOLD).map((l) => [l.index, l.name])).toEqual([[0, 'Mug']]);
    expect(saleReturnable(SOLD)).toEqual({ ok: true, why: '' });
  });

  it('leave a sale of gift cards alone with nothing to return, and say why', () => {
    expect(saleReturnable({ ...SOLD, items: SOLD.items.slice(1) })).toEqual({
      ok: false,
      why: 'Gift cards cannot be returned: void the sale to refund an unspent card.',
    });
  });
});

describe('the refund the server paid', () => {
  it('reads each tender of the split, so a points share is not counted as cash', () => {
    const refunds = parseRefunds([
      { method: 'loyalty_points', amount: 2.5, status: 'completed' },
      { method: 'cash', amount: 7.5, status: 'completed' },
      'junk',
    ]);
    expect(refunds).toEqual([
      { method: 'loyalty_points', amount: 2.5, status: 'completed' },
      { method: 'cash', amount: 7.5, status: 'completed' },
    ]);
    expect(refundedThrough(refunds, 'cash')).toBe(7.5);
    expect(refundedThrough(refunds, 'loyalty_points')).toBe(2.5);
    expect(refundedThrough(refunds, 'card')).toBe(0);
    expect(parseRefunds(undefined)).toEqual([]);
  });
});

describe('offlineRefund', () => {
  const check = (
    sale: Record<string, unknown>,
    method: Parameters<typeof offlineRefund>[0]['method'],
    extra: Partial<Parameters<typeof offlineRefund>[0]> = {},
  ) =>
    offlineRefund({
      sale,
      method,
      preview: VALID,
      cardRefundConfirmed: false,
      tokens: {},
      ...extra,
    });

  it('lets a refund the till pays itself wait: cash, or a card refund given on the terminal', () => {
    expect(check({ payment_method: 'cash' }, 'original_payment')).toEqual({
      ok: true,
      method: 'cash',
    });
    expect(check({ payment_method: 'cash' }, 'cash')).toEqual({ ok: true, method: 'cash' });
    expect(
      check({ payment_method: 'card' }, 'original_payment', { cardRefundConfirmed: true }),
    ).toEqual({ ok: true, method: 'card' });
    expect(
      check({ payment_method: 'card' }, 'cash', {
        tokens: { cash_refund_approval_token: 'tok' },
      }),
    ).toEqual({ ok: true, method: 'cash' });
  });

  it('hands no cash back for a cashier who needs a manager, until one approved it', () => {
    const sale = { payment_method: 'cash' };
    const preview = { ...VALID, needsApproval: true };
    const verdict = check(sale, 'cash', { preview });
    expect(verdict.ok ? '' : verdict.why).toMatch(/A manager must approve this refund/);
    expect(check(sale, 'cash', { preview, tokens: { approval_token: 'tok' } })).toEqual({
      ok: true,
      method: 'cash',
    });
  });

  it('keeps what only the server can check or pay', () => {
    const refused = (verdict: ReturnType<typeof offlineRefund>) => (verdict.ok ? '' : verdict.why);
    expect(refused(check({ payment_method: 'cash' }, 'cash', { preview: undefined }))).toMatch(
      /not checked by the server/,
    );
    expect(
      refused(check({ payment_method: 'cash' }, 'cash', { preview: { ...VALID, valid: false } })),
    ).toMatch(/not checked by the server/);
    expect(refused(check({ payment_method: 'cash' }, 'store_credit'))).toMatch(/Store credit/);
    expect(refused(check({ payment_method: 'cash' }, 'exchange_credit'))).toMatch(/exchanges/);
    expect(refused(check({ payment_method: 'card' }, 'cash'))).toMatch(/manager's approval/);
    expect(refused(check({ payment_method: 'card' }, 'original_payment'))).toMatch(
      /card on the terminal first/,
    );
    expect(refused(check(split('cash', 'card'), 'original_payment'))).toMatch(/split between/);
    expect(refused(check({ payment_method: 'gift_card' }, 'original_payment'))).toMatch(
      /gift card, points or account credit/,
    );
  });

  it('keeps a refund of a sale paid partly with points for the server, which gives points back', () => {
    const points = {
      payment_method: 'cash',
      raw_payload: { payment_details: { loyalty: { points_redeemed: 250, discount: 2.5 } } },
    };
    const refused = (verdict: ReturnType<typeof offlineRefund>) => (verdict.ok ? '' : verdict.why);
    expect(refused(check(points, 'original_payment'))).toMatch(/go back as points/);
    expect(
      refused(check(points, 'cash', { tokens: { cash_refund_approval_token: 'tok' } })),
    ).toMatch(/go back as points/);
  });
});

it('prices a line at what the customer paid for it, tax and discount included', () => {
  const [line] = saleLines({
    items: [
      {
        product_id: 'p1',
        product_name: 'Cumin',
        quantity: 0.25,
        unit_price: '473.68',
        line_total: '118.42',
        tax_total: '16.58',
      },
    ],
  });
  expect(line?.unitPrice).toBe(540);
});
