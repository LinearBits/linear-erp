import { describe, expect, it } from 'vitest';
import type { OrderDeposits } from '@erp/kit/deposits';
import type { CartLine } from './cart';
import { orderSlip, orderSlipHtml } from './orderSlip';
import {
  collectLines,
  depositMethods,
  layawayLines,
  layawayProblem,
  layawaySplit,
  referenceProblem,
  tillOrderStatus,
  tillPayload,
  type TillOrder,
} from './tillOrders';

const LAMP: CartLine = { key: 'lamp:', productId: 'lamp', name: 'Lamp', quantity: 2, tax: null };
const CART = {
  lines: [LAMP],
  customerId: 'c-1',
  cartDiscount: null,
  couponCode: '',
  exchangeCredit: null,
};

const ORDER: OrderDeposits = {
  sales_order_id: 'so-1',
  number: 'SO-9',
  status: 'confirmed',
  customer_id: 'c-1',
  customer_name: 'Mona <VIP>',
  currency: 'USD',
  total: 100,
  invoiced: 0,
  paid: 0,
  held: 20,
  awaiting_refund: 0,
  left_to_pay: 80,
  asked: 20,
  asked_left: 0,
  can_take: true,
  deposits: [],
  layaway: { state: 'open', collect_by: '2027-01-22', late: false, keep_percent: 10 },
};
const VIEW: TillOrder = {
  order: ORDER,
  lines: [
    {
      line: 0,
      product_id: 'lamp',
      name: 'Lamp',
      quantity: 4,
      unit_price: 25,
      total: 100,
      to_collect: 4,
    },
  ],
};

describe('what can be set aside', () => {
  it('takes plain goods for a chosen customer and names what stands in the way', () => {
    expect(layawayProblem(CART)).toBeNull();
    expect(layawayProblem({ ...CART, customerId: '' })).toContain('Choose the customer');
    expect(layawayProblem({ ...CART, couponCode: 'TEN' })).toContain('coupon');
    expect(
      layawayProblem({ ...CART, lines: [{ ...LAMP, discount: { type: 'percent', value: 5 } }] }),
    ).toContain('discount');
    expect(layawayProblem({ ...CART, lines: [{ ...LAMP, appointmentId: 'b-1' }] })).toContain(
      'booking',
    );
    expect(layawayProblem({ ...CART, lines: [{ ...LAMP, openPrice: 3 }] })).toContain('extras');
    expect(layawayProblem({ ...CART, exchangeCredit: {} })).toContain('exchange');
  });

  it('sends the goods without a price: the server prices them', () => {
    expect(layawayLines([LAMP, { ...LAMP, variantId: 'red' }])).toEqual([
      { product_id: 'lamp', quantity: 2 },
      { product_id: 'lamp', product_variant_id: 'red', quantity: 2 },
    ]);
  });
});

describe('money for an order at the till', () => {
  it('offers the ways the shop takes, never the customer’s other balances', () => {
    expect(depositMethods({ cash: true, card: false, check: true, storeCredit: true })).toEqual([
      { value: 'cash', label: 'Cash' },
      { value: 'check', label: 'Cheque' },
    ]);
    expect(depositMethods(undefined).map((m) => m.value)).toEqual(['cash', 'card']);
  });

  it('wants the number of a transfer and no number of cash', () => {
    expect(referenceProblem({ method: 'cash', reference: '' })).toBeNull();
    expect(referenceProblem({ method: 'bank_transfer', reference: ' ' })).toContain('number');
    expect(referenceProblem({ method: 'bank_transfer', reference: 'T1' })).toBeNull();
  });

  it('names the till, the order and how the money moves', () => {
    const session = { id: 's-1', register_id: 'r-1' };
    expect(
      tillPayload(
        session,
        { document: 'quotation', id: 'q-1' },
        { method: 'cash', reference: ' ' },
      ),
    ).toEqual({
      register_id: 'r-1',
      session_id: 's-1',
      quotation_id: 'q-1',
      payment_method: 'cash',
    });
  });

  it('splits what was paid as the server does', () => {
    expect(layawaySplit(20, 0, 2)).toEqual({ kept: 0, back: 20 });
    expect(layawaySplit(33.33, 25, 2)).toEqual({ kept: 8.33, back: 25 });
    expect(layawaySplit(101, 25, 0)).toEqual({ kept: 25, back: 76 });
  });
});

describe('an order at the till', () => {
  it('says where it stands', () => {
    const at = (extra: Parameters<typeof tillOrderStatus>[0]) => tillOrderStatus(extra).label;
    expect(at({ status: 'pending_approval' })).toBe('Pending approval');
    expect(at({ status: 'confirmed', collect_by: '2027-01-22' })).toContain('Set aside until');
    expect(at({ status: 'confirmed', collect_by: '2027-01-22', late: true })).toContain('Late');
    expect(at({ status: 'invoiced', collect_by: '2027-01-22', state: 'collected' })).toBe(
      'Collected',
    );
  });

  it('hands over only what has not left the shop', () => {
    const gone = { ...VIEW.lines[0]!, line: 1, to_collect: 0 };
    expect(collectLines([...VIEW.lines, gone]).map((l) => [l.key, l.quantity])).toEqual([['0', 4]]);
  });

  it('prints what was paid, what is left and the terms agreed', () => {
    const slip = orderSlip(VIEW, { kind: 'paid', amount: 20, method: 'cash' });
    expect(slip.title).toBe('Payment received');
    expect(slip.goods).toEqual([['4 × Lamp', '$100.00']]);
    expect(slip.money).toEqual([
      ['Total', '$100.00'],
      ['Paid now (Cash)', '$20.00'],
      ['Paid so far', '$20.00'],
      ['Left to pay', '$80.00'],
    ]);
    expect(slip.note).toContain('the shop keeps 10%');
    expect(slip.note).toContain('not a tax invoice');
    const html = orderSlipHtml(slip, ['Shop & Co', 'Main street'], 'today', 'Till 1');
    expect(html).toContain('Shop &#38; Co');
    expect(html).toContain('Mona &#60;VIP&#62;');
    expect(html).not.toContain('<VIP>');
  });

  it('prints what went back when it is cancelled, and the invoice when it is collected', () => {
    expect(
      orderSlip(VIEW, { kind: 'cancelled', amount: 18, kept: 2, method: 'card' }).money,
    ).toEqual([
      ['Total', '$100.00'],
      ['Paid back (Card)', '$18.00'],
      ['Kept by the shop', '$2.00'],
    ]);
    const done = orderSlip(VIEW, { kind: 'collected', invoiceNumber: 'INV-3' });
    expect(done.money.at(-1)).toEqual(['Invoice', 'INV-3']);
    expect(done.note).toBe('');
  });
});
