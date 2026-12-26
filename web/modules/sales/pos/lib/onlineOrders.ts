import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { callErpFunction, fetchEntitiesById } from '@erp-platform/api/client';
import { cartLineSignatureKey, type CartLine } from './cart';
import { newIdempotencyKey } from './checkout';
import type { ParkedCart } from './parked';
import { POS_PRODUCT_FIELDS, POS_VARIANT_FIELDS } from './posCatalogReads';
import { cartLineOf } from './saleLine';
import type { OrderType } from './tableService';

/**
 * Orders guests send from the company's ordering page. The server prices them
 * and decides who may deal with them; the till shows, answers, and takes their
 * money through its ordinary cart. None of it works offline.
 */

export interface OnlineOrderLine {
  readonly product_id: string;
  readonly variant_id?: string | undefined;
  readonly name: string;
  readonly quantity: number;
  readonly modifiers?:
    | readonly { readonly id: string; readonly name: string; readonly price_delta: number }[]
    | null
    | undefined;
  readonly note?: string | undefined;
  readonly gross: number;
  readonly delivery_fee?: boolean | undefined;
}

export interface OnlineOrder {
  readonly id: string;
  readonly number: string;
  readonly status: string;
  readonly order_type: OrderType;
  readonly guest_name: string;
  readonly phone: string;
  readonly address?: string | undefined;
  readonly note?: string | undefined;
  readonly lines: readonly OnlineOrderLine[];
  readonly currency: string;
  readonly total: number;
  readonly created_at: string;
  readonly wanted_at?: string | undefined;
  readonly ready_at?: string | undefined;
  readonly kitchen_ticket_id?: string | undefined;
  /** The guest pays on the ordering page, not at the till. */
  readonly pay_online?: boolean | undefined;
  /** `checking`, `paid`, `refund_due` or `refunded` for an order that is paid online. */
  readonly pay_state?: string | undefined;
  /** What arrived online; `held` of it waits for the till's sale. */
  readonly paid?: number | undefined;
  readonly held?: number | undefined;
  /** What has to go back to the guest, and why the last try did not work. */
  readonly refund_due?: number | undefined;
  readonly refunded?: number | undefined;
  readonly refund_problem?: string | undefined;
}

export interface OnlineOrderList {
  /** The company takes online orders now. */
  readonly open: boolean;
  readonly prep_minutes: number;
  readonly orders: readonly OnlineOrder[];
}

export const MAX_MINUTES = 600;
export const MAX_REASON = 200;

const STATUSES: Readonly<Record<string, ErpFieldOption>> = {
  new: { value: 'new', label: 'New', tone: 'warn' },
  accepted: { value: 'accepted', label: 'Being made', tone: 'accent' },
  ready: { value: 'ready', label: 'Ready', tone: 'good' },
  completed: { value: 'completed', label: 'Handed over' },
  declined: { value: 'declined', label: 'Declined' },
  cancelled: { value: 'cancelled', label: 'Cancelled' },
};

/** The order is over: it is listed only because money still has to go back. */
export function onlineOrderOver(order: Pick<OnlineOrder, 'status'>): boolean {
  return (
    order.status === 'completed' || order.status === 'declined' || order.status === 'cancelled'
  );
}

/** How the order's online payment stands, for the till; null when it is paid at the till. */
export function onlineOrderPayment(order: OnlineOrder): ErpFieldOption | null {
  if (!order.pay_online) return null;
  if ((order.refund_due ?? 0) > 0)
    return { value: 'refund_due', label: 'Refund needed', tone: 'bad' };
  switch (order.pay_state) {
    case 'paid':
      return { value: 'paid', label: 'Paid online', tone: 'good' };
    case 'checking':
      return { value: 'checking', label: 'Payment to check', tone: 'warn' };
    case 'refunded':
      return { value: 'refunded', label: 'Refunded' };
    default:
      return null;
  }
}

export function onlineOrderStatus(order: Pick<OnlineOrder, 'status'>): ErpFieldOption {
  return STATUSES[order.status] ?? { value: order.status, label: order.status };
}

/** The orders one till can take; without a till, those of every branch the caller works in. */
export function listOnlineOrders(
  registerId: string,
  signal?: AbortSignal,
): Promise<OnlineOrderList> {
  return callErpFunction<OnlineOrderList>('listOnlineOrders', { register_id: registerId }, signal);
}

export interface OnlineOrderMessage {
  readonly kind: string;
  readonly to: string;
  readonly status: 'queued' | 'sent' | 'failed' | 'cancelled';
  readonly send_at: string;
  readonly sent_at?: string | null;
  readonly error?: string;
}

export interface OnlineOrderMessagesResponse {
  readonly on: boolean;
  readonly to: string;
  readonly messages: readonly OnlineOrderMessage[];
  readonly texts_on: boolean;
  readonly text_to: string;
  readonly texts: readonly OnlineOrderMessage[];
}

/** Lists emails and texts sent to the guest of an online order (recipient-redacted by server policy). */
export function listOnlineOrderMessages(
  registerId: string,
  orderId: string,
  signal?: AbortSignal,
): Promise<OnlineOrderMessagesResponse> {
  return callErpFunction<OnlineOrderMessagesResponse>(
    'listOnlineOrderMessages',
    { register_id: registerId, order_id: orderId },
    signal,
  );
}

/** The till that deals with an order, and the shift run on it. */
export interface TillShift {
  readonly registerId: string;
  readonly sessionId: string;
}

const on = (shift: TillShift, order: OnlineOrder) => ({
  register_id: shift.registerId,
  session_id: shift.sessionId,
  order_id: order.id,
});

/** Accepts an order and sends it to the kitchen. No minutes: ready at the time the guest asked for. */
export function acceptOnlineOrder(shift: TillShift, order: OnlineOrder, minutes: number) {
  return callErpFunction<{
    readonly ticket: ErpRecord;
    readonly items: readonly ErpRecord[] | null;
  }>('acceptOnlineOrder', { ...on(shift, order), minutes });
}

export function declineOnlineOrder(shift: TillShift, order: OnlineOrder, reason: string) {
  return callErpFunction('declineOnlineOrder', { ...on(shift, order), reason });
}

export function markOnlineOrderReady(shift: TillShift, order: OnlineOrder) {
  return callErpFunction('markOnlineOrderReady', on(shift, order));
}

/** Tries again to give back what the order owes its guest; answers with the order as it stands then. */
export function refundOnlineOrder(shift: TillShift, order: OnlineOrder) {
  return callErpFunction<OnlineOrder>('refundOnlineOrder', on(shift, order));
}

/**
 * The order as a cart that was put aside: today's products with the options the
 * guest chose, all of it already at the kitchen. The till prices it again.
 */
export async function cartOfOrder(order: OnlineOrder, registerId: string): Promise<ParkedCart> {
  const variantIds = order.lines.flatMap((l) => (l.variant_id ? [l.variant_id] : []));
  const [products, variants] = await Promise.all([
    fetchEntitiesById(
      'Product',
      order.lines.map((l) => l.product_id),
      undefined,
      POS_PRODUCT_FIELDS,
    ),
    variantIds.length > 0
      ? fetchEntitiesById('ProductVariant', variantIds, undefined, POS_VARIANT_FIELDS)
      : [],
  ]);
  const lines = new Map<string, CartLine>();
  for (const ordered of order.lines) {
    const product = products.find((row) => row.id === ordered.product_id);
    const variant = ordered.variant_id
      ? variants.find((row) => row.id === ordered.variant_id)
      : null;
    if (!product || variant === undefined) {
      throw new Error(
        `${ordered.name} is no longer sold at this till. Ring the order up by hand, then cancel it here.`,
      );
    }
    const modifiers = (ordered.modifiers ?? []).map((m) => ({
      id: m.id,
      name: m.name,
      priceDelta: m.price_delta,
    }));
    const line: CartLine = {
      ...cartLineOf({ product, variant, quantity: ordered.quantity }),
      name: ordered.name,
      ...(modifiers.length > 0 ? { modifiers } : {}),
      ...(ordered.note ? { kitchenNotes: ordered.note } : {}),
      firedQuantity: ordered.quantity,
    };
    const key = cartLineSignatureKey(line);
    const same = lines.get(key);
    const quantity = line.quantity + (same?.quantity ?? 0);
    lines.set(key, { ...line, key, quantity, firedQuantity: quantity });
  }
  return {
    id: newIdempotencyKey('cart'),
    registerId,
    label: '',
    parkedAt: new Date().toISOString(),
    customerId: '',
    customerName: '',
    lines: [...lines.values()],
    discount: null,
    orderType: order.order_type,
    ...(order.kitchen_ticket_id ? { ticketIds: [order.kitchen_ticket_id] } : {}),
    onlineOrder: {
      id: order.id,
      number: order.number,
      total: order.total,
      ...((order.held ?? 0) > 0 ? { held: order.held } : {}),
    },
  };
}
