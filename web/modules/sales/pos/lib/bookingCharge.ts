import type { ErpRecord } from '@erp/kit/entity';
import type { CartLine } from './cart';
import { cartLineOf } from './saleLine';

/** Booking statuses the till can charge: one still to happen today, or one done and not billed. */
const CHARGEABLE = new Set(['scheduled', 'confirmed', 'completed']);

/**
 * Whether the till can charge this booking: a live one billed by no invoice
 * or sale. The server checks it again (and claims it) in the sale.
 */
export function bookingChargeable(booking: ErpRecord): boolean {
  const status = String(booking['status'] ?? '').toLowerCase();
  return CHARGEABLE.has(status) && !booking['invoice_id'] && !booking['sale_id'];
}

/**
 * What the server charges for a booking: its own price, else its service's.
 * None (the product's price) when that is not above zero.
 */
export function bookingPrice(booking: ErpRecord, service: ErpRecord): number | undefined {
  const own = booking['price'];
  const raw = own !== null && own !== undefined && own !== '' ? own : service['price'];
  const price = Number(raw);
  return Number.isFinite(price) && price > 0 ? price : undefined;
}

/**
 * The cart line that charges a booking: its service's product (tax), at the
 * booking's price, one unit, keyed by the booking so it never merges with the
 * plain product or another booking.
 */
export function bookingCartLine(
  booking: ErpRecord,
  service: ErpRecord,
  product: ErpRecord,
): CartLine {
  const appointmentId = String(booking.id ?? '');
  const base = cartLineOf({ product, variant: null });
  const serviceName = String(service['name'] ?? '').trim();
  const price = bookingPrice(booking, service);
  return {
    ...base,
    key: `booking:${appointmentId}`,
    name: `Booking: ${serviceName || base.name}`,
    quantity: 1,
    appointmentId,
    ...(price !== undefined ? { bookingPrice: price } : {}),
  };
}
