import { describe, expect, it } from 'vitest';
import { parkedTitle, parseParked, withServerParked, type ParkedCart } from './parked';

const line = { key: 'p1:', productId: 'p1', name: 'Tea', quantity: 2, tax: null };
const local: ParkedCart = {
  id: 'cart-1',
  registerId: 'r1',
  label: '',
  parkedAt: '2026-11-28T10:00:00Z',
  customerId: '',
  customerName: '',
  lines: [line],
  discount: null,
};

describe('withServerParked', () => {
  it('appends server orders after the local carts, read into the cart shape', () => {
    const merged = withServerParked(
      [local],
      [
        {
          id: 's1',
          name: 'Table 4',
          parked_at: '2026-11-28T11:00:00Z',
          customer: { id: 'c1', name: 'Mona' },
          cart: [line],
          cart_discount: { kind: 'percent', value: 10, reason: 'Staff' },
        },
      ],
      'r1',
    );
    expect(merged.map((c) => c.id)).toEqual(['cart-1', 'server:s1']);
    expect(merged[1]).toMatchObject({
      registerId: 'r1',
      label: 'Table 4',
      parkedAt: '2026-11-28T11:00:00Z',
      customerId: 'c1',
      customerName: 'Mona',
      discount: { kind: 'percent', value: 10, reason: 'Staff' },
    });
  });

  it('skips orders without an id or lines, and ones already parked here', () => {
    const merged = withServerParked(
      [{ ...local, id: 'server:s1' }],
      [
        { id: 's1', cart: [line] },
        { id: '', cart: [line] },
        { id: 's2', cart: [] },
        { id: 's3', cart: 'junk' },
      ],
      'r1',
    );
    expect(merged.map((c) => c.id)).toEqual(['server:s1']);
  });

  it('falls back to the creation time, then now', () => {
    const merged = withServerParked(
      [],
      [
        { id: 'a', created_at: '2026-11-27T09:00:00Z', cart: [line] },
        { id: 'b', cart: [line] },
      ],
      'r9',
      () => '2026-12-01T00:00:00Z',
    );
    expect(merged.map((c) => [c.parkedAt, c.registerId, c.discount])).toEqual([
      ['2026-11-27T09:00:00Z', 'r9', null],
      ['2026-12-01T00:00:00Z', 'r9', null],
    ]);
  });
});

describe('parked hospitality orders', () => {
  it('keeps the table, fired tickets, and coupon with a parked cart, and names it by its table', () => {
    const stored = JSON.stringify([
      {
        ...local,
        couponCode: ' SAVE10 ',
        table: { id: 'tbl-4', label: 'Table 4', guestCount: 3.7 },
        ticketIds: ['kt-1', '', 7, 'kt-2'],
        orderType: 'delivery',
        salesRepId: ' e7 ',
      },
      { ...local, id: 'cart-2', table: { label: '  ' }, ticketIds: 'junk', orderType: 'junk' },
      { ...local, id: 'cart-3', table: { label: 'Bar tab' } },
    ]);
    const [first, second, third] = parseParked(stored, 'r1');
    expect(first).toMatchObject({
      couponCode: 'SAVE10',
      table: { id: 'tbl-4', label: 'Table 4', guestCount: 3 },
      ticketIds: ['kt-1', 'kt-2'],
      orderType: 'delivery',
      salesRepId: 'e7',
    });
    expect(parkedTitle(first!)).toBe('Table 4');
    expect(second).not.toHaveProperty('table');
    expect(second).not.toHaveProperty('ticketIds');
    expect(second).not.toHaveProperty('couponCode');
    expect(second).not.toHaveProperty('orderType');
    expect(second).not.toHaveProperty('salesRepId');
    expect(third?.table).toEqual({ label: 'Bar tab', guestCount: 1 });
  });

  it("reads a server order's table, tickets, and coupon from its order_context", () => {
    const table = { id: 'tbl-4', label: 'Table 4', guestCount: 2 };
    const [full, none, junk] = withServerParked(
      [],
      [
        {
          id: 's1',
          cart: [line],
          order_context: { couponCode: 'SAVE10', table, ticketIds: ['kt-1'] },
        },
        { id: 's2', cart: [line], order_context: null },
        { id: 's3', cart: [line], order_context: 'junk' },
      ],
      'r1',
    );
    expect(full).toMatchObject({ couponCode: 'SAVE10', table, ticketIds: ['kt-1'] });
    expect(parkedTitle({ ...full!, label: '' })).toBe('Table 4');
    for (const cart of [none, junk]) {
      expect(cart).not.toHaveProperty('table');
      expect(cart).not.toHaveProperty('ticketIds');
      expect(cart).not.toHaveProperty('couponCode');
    }
  });

  it('drops a server cart discount that is not one', () => {
    const merged = withServerParked(
      [],
      [
        { id: 's1', cart: [line], cart_discount: {} },
        { id: 's2', cart: [line], cart_discount: { kind: 'price', value: 2, reason: '' } },
        { id: 's3', cart: [line], cart_discount: { kind: 'amount', value: 2, reason: 'Regular' } },
      ],
      'r1',
    );
    expect(merged.map((c) => c.discount)).toEqual([
      null,
      null,
      { kind: 'amount', value: 2, reason: 'Regular' },
    ]);
  });
});

describe('parked gift cards', () => {
  it('keeps a gift card line whole: its amount, its card, one unit, no tax and no discount', () => {
    const stored = JSON.stringify([
      {
        ...local,
        lines: [
          line,
          {
            key: 'gift_card-1',
            productId: 'gift_card',
            name: 'Gift card top-up · GC-1',
            quantity: 3,
            tax: null,
            discount: { kind: 'percent', value: 10, reason: '' },
            giftCard: { amount: 25, number: ' gc-1 ' },
          },
          { key: 'gift_card-2', productId: 'gift_card', name: 'x', quantity: 1, giftCard: {} },
        ],
      },
    ]);
    const [cart] = parseParked(stored, 'r1');
    expect(cart?.lines).toEqual([
      { ...line, discount: null, note: undefined, variantId: undefined },
      {
        key: 'gift_card-1',
        productId: 'gift_card',
        name: 'Gift card top-up · GC-1',
        quantity: 1,
        tax: { rate: null, category: 'exempt' },
        giftCard: { amount: 25, number: 'GC-1' },
      },
    ]);
  });
});

describe('parked bookings', () => {
  it('keeps the booking a line charges and its price, as one unit', () => {
    const stored = JSON.stringify([
      {
        ...local,
        lines: [
          {
            key: 'booking:ap-1',
            productId: 'p1',
            name: 'Booking: Haircut',
            quantity: 2,
            tax: null,
            appointmentId: 'ap-1',
            bookingPrice: 45,
          },
        ],
      },
    ]);
    const [cart] = parseParked(stored, 'r1');
    expect(cart?.lines[0]).toMatchObject({
      key: 'booking:ap-1',
      quantity: 1,
      appointmentId: 'ap-1',
      bookingPrice: 45,
    });
  });

  it('preserves ad-hoc custom open-price items and order notes across reload/park', () => {
    const stored = JSON.stringify([
      {
        ...local,
        note: 'Deliver before 5 PM',
        lines: [
          {
            key: 'custom:1',
            productId: '',
            name: 'Delivery fee',
            quantity: 1,
            listPrice: 15,
            tax: null,
            isCustom: true,
            taxable: true,
          },
        ],
      },
    ]);
    const [cart] = parseParked(stored, 'r1');
    expect(cart?.note).toBe('Deliver before 5 PM');
    expect(cart?.lines[0]).toMatchObject({
      key: 'custom:1',
      name: 'Delivery fee',
      quantity: 1,
      listPrice: 15,
      isCustom: true,
      taxable: true,
    });
  });
});
