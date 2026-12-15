import { describe, expect, it } from 'vitest';
import { addToCart, cartLineSignatureKey, cartTotals } from './cart';
import { bookingCartLine, bookingChargeable, bookingPrice } from './bookingCharge';
import { buildCheckoutPayload, summarizeTenders, type TenderEntry } from './tender';

const booking = { id: 'ap-1', status: 'confirmed', customer_id: 'c1', service_id: 's1' };
const service = { id: 's1', name: 'Haircut', product_id: 'p1' };
const product = { id: 'p1', name: 'Haircut service', price: 30 };

describe('bookingCharge', () => {
  it('charges only a live booking that nothing billed', () => {
    expect(bookingChargeable(booking)).toBe(true);
    expect(bookingChargeable({ ...booking, status: 'cancelled' })).toBe(false);
    expect(bookingChargeable({ ...booking, invoice_id: 'inv-1' })).toBe(false);
    expect(bookingChargeable({ ...booking, sale_id: 'sale-1' })).toBe(false);
  });

  it('keeps a booking line apart from its product and from other bookings', () => {
    const line = bookingCartLine(booking, service, product);
    expect(line).toMatchObject({
      productId: 'p1',
      name: 'Booking: Haircut',
      quantity: 1,
      appointmentId: 'ap-1',
    });
    const cart = addToCart(addToCart([], { ...line, key: 'p1:', appointmentId: undefined }), line);
    expect(cart).toHaveLength(2);
    expect(cartLineSignatureKey(line)).toBe('booking:ap-1');
  });

  it("charges the booking's own price, else its service's, as the server does", () => {
    expect(bookingPrice({ ...booking, price: 45 }, { ...service, price: 30 })).toBe(45);
    expect(bookingPrice(booking, { ...service, price: 30 })).toBe(30);
    expect(bookingPrice({ ...booking, price: 0 }, { ...service, price: 30 })).toBeUndefined();
    expect(bookingPrice(booking, service)).toBeUndefined();
    expect(bookingCartLine({ ...booking, price: '45.50' }, service, product).bookingPrice).toBe(
      45.5,
    );
    expect(bookingCartLine(booking, service, product).bookingPrice).toBeUndefined();
  });

  it('sends the booking with its sale line', () => {
    const line = bookingCartLine(booking, service, product);
    const totals = cartTotals([{ quantity: 1, unitPrice: 30, taxRate: 0 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
    });
    const tenders: TenderEntry[] = [{ id: 'k', method: 'cash', amount: totals.total }];
    const usd = (n: number) => n.toFixed(2);
    const payload = buildCheckoutPayload({
      session: { id: 's1', register_id: 'r1' },
      customer: { id: 'c1', name: 'Ana' },
      lines: [{ line, unitPrice: 30 }],
      totals,
      currency: 'USD',
      decimals: 2,
      tenders,
      summary: summarizeTenders(totals.total, tenders, 2, usd),
      formatAmount: usd,
      idempotencyKey: 'k1',
    });
    expect((payload['items'] as Record<string, unknown>[])[0]).toMatchObject({
      product_id: 'p1',
      quantity: 1,
      appointment_id: 'ap-1',
    });
  });
});
