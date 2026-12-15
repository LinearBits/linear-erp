import type { ErpRecord } from '@erp/kit/entity';
import { ErpApiError } from '@erp-platform/api/http';
import {
  parkedOrderContext,
  parkedServerId,
  parkedTitle,
  withServerParked,
  type ParkedCart,
} from './parked';
import { createServerParkedOrder, getServerParkedOrder } from './posRegisterApi';

export function serverParkPayload(cart: ParkedCart) {
  const context = parkedOrderContext(cart);
  return {
    id: parkedServerId(cart) ?? cart.id,
    registerId: cart.registerId,
    sessionId: cart.server?.sessionId ?? '',
    name: parkedTitle(cart),
    total: cart.server?.total ?? 0,
    cart: cart.lines,
    cartDiscount: cart.discount,
    orderContext: Object.keys(context).length > 0 ? context : undefined,
    customer: cart.customerId ? { id: cart.customerId, name: cart.customerName } : undefined,
  };
}

export function verifiedParkedRow(
  row: ErpRecord,
  cart: ParkedCart,
  allowFinished = false,
): { cart: ParkedCart; updatedAt: string; status: string } {
  const id = parkedServerId(cart);
  const status = String(row['status'] ?? '');
  if (
    row['id'] !== id ||
    row['register_id'] !== cart.registerId ||
    (status !== 'parked' && !(allowFinished && ['retrieved', 'voided', 'expired'].includes(status)))
  )
    throw new Error(
      'This server cart is unavailable or was already recalled. The current sale is kept.',
    );
  const updatedAt = row['updated_at'];
  const [serverCart] = withServerParked([], [row], cart.registerId);
  if (!serverCart || typeof updatedAt !== 'string' || !updatedAt)
    throw new Error('The server did not confirm the parked cart. Retry to verify it.');
  // The server row holds the lines and the order's table, tickets, and coupon; this
  // browser's copy of those, when it has one, is the newer.
  return {
    cart: { ...serverCart, id: cart.id, ...parkedOrderContext(cart) },
    updatedAt,
    status,
  };
}

export async function ensureServerParked(cart: ParkedCart, allowFinished = false) {
  const id = parkedServerId(cart);
  if (!id) throw new Error('This cart is only saved in this browser.');
  let row: ErpRecord;
  try {
    row = await getServerParkedOrder(id);
  } catch (err) {
    if (!(err instanceof ErpApiError) || err.status !== 404 || cart.server?.state !== 'pending')
      throw err;
    try {
      row = await createServerParkedOrder(serverParkPayload(cart));
    } catch (createError) {
      if (!(createError instanceof ErpApiError) || createError.status !== 409) throw createError;
      row = await getServerParkedOrder(id);
    }
  }
  return verifiedParkedRow(row, cart, allowFinished);
}
