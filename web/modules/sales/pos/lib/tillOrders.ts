/**
 * Orders a till takes money for ahead of their invoices, and goods it sets
 * aside until they are paid for (layaway). The server prices, holds and
 * decides; the till shows, collects and hands over. None of it works offline.
 */
import type { Deposit, DepositDocument, OrderDeposits } from '@erp/kit/deposits';
import { dayMediumLabel } from '@erp/kit/days';
import type { ErpFieldOption } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { CartDiscount, CartLine } from './cart';
import { roundMoney } from './checkout';
import type { TillTenders } from './posApi';
import { isReferenced, paymentLabel, REFERENCED_METHODS } from './tender';
import { invalidateTills } from './usePos';

/** Which order the till has open. */
export interface TillOrderRef {
  readonly document: DepositDocument;
  readonly id: string;
}

export interface TillOrderRow extends TillOrderRef {
  readonly number: string;
  readonly status: string;
  readonly customer_name: string;
  readonly currency: string;
  readonly total: number;
  readonly paid: number;
  readonly left_to_pay: number;
  readonly collect_by?: string;
  readonly late?: boolean;
}

export interface TillOrderLine {
  readonly line: number;
  readonly product_id: string;
  readonly product_variant_id?: string;
  readonly name: string;
  readonly quantity: number;
  readonly unit_price: number;
  readonly total: number;
  readonly to_collect: number;
  readonly tracks?: 'serial' | 'batch';
  readonly min_age?: number;
}

export interface TillOrder {
  readonly order: OrderDeposits;
  readonly lines: readonly TillOrderLine[];
  readonly warehouse_id?: string;
}

export interface LayawayQuote {
  readonly currency: string;
  readonly lines: readonly TillOrderLine[];
  readonly tax: number;
  readonly total: number;
  readonly first_payment: number;
  readonly collect_by: string;
  readonly keep_percent: number;
}

export interface FoundOrders {
  readonly items: readonly TillOrderRow[];
  readonly has_more: boolean;
  readonly layaway_on: boolean;
}

export const ORDERS_OFFLINE =
  'Deposits and goods set aside need a connection, because the server keeps the money of each order apart. Wait for the connection.';

export function findTillOrders(
  registerId: string,
  query: string,
  signal?: AbortSignal,
  layaways = false,
) {
  return callErpFunction<FoundOrders>(
    'findTillOrders',
    {
      register_id: registerId,
      ...(query ? { query } : {}),
      ...(layaways ? { layaways: true } : {}),
    },
    signal,
  );
}

export const tillOrderKey = (registerId: string, { document, id }: TillOrderRef) =>
  `pos:till-orders:${registerId}:${document}:${id}`;

const named = ({ document, id }: TillOrderRef) =>
  document === 'order' ? { sales_order_id: id } : { quotation_id: id };

export function getTillOrder(registerId: string, ref: TillOrderRef, signal?: AbortSignal) {
  return callErpFunction<TillOrder>(
    'getTillOrder',
    { register_id: registerId, ...named(ref) },
    signal,
  );
}

/** What moves with money taken or paid back at the till, and with goods held or handed over. */
export function invalidateTillOrders(): void {
  invalidateTills();
  invalidateErpResources('pos:till-orders:');
  invalidateErpResources('sales:');
}

export interface TillMoney {
  readonly method: string;
  readonly reference: string;
}

/** The request naming the till, an order and how the money moves. */
export function tillPayload(
  session: { readonly id?: unknown; readonly register_id?: unknown },
  ref: TillOrderRef,
  money?: TillMoney,
): Readonly<Record<string, unknown>> {
  const reference = money?.reference.trim();
  return {
    register_id: String(session.register_id ?? ''),
    session_id: String(session.id ?? ''),
    ...named(ref),
    ...(money ? { payment_method: money.method } : {}),
    ...(reference ? { reference } : {}),
  };
}

/** The ways the till takes or returns money for an order: never another balance of the customer. */
export function depositMethods(
  accepted: TillTenders | null | undefined,
): readonly { readonly value: string; readonly label: string }[] {
  const on: Readonly<Record<string, boolean>> = {
    cash: accepted?.cash !== false,
    card: accepted?.card !== false,
    mobile_payment: accepted?.mobilePayment === true,
    bank_transfer: accepted?.bankTransfer === true,
    check: accepted?.check === true,
  };
  return ['cash', 'card', ...REFERENCED_METHODS]
    .filter((method) => on[method])
    .map((value) => ({ value, label: paymentLabel(value) }));
}

/** What is wrong with the reference of a payment, null when nothing is. */
export function referenceProblem({ method, reference }: TillMoney): string | null {
  return isReferenced(method) && !reference.trim()
    ? 'Enter the number on the transfer, wallet message or check.'
    : null;
}

/** What a cancelled layaway keeps and pays back of the money held. */
export function layawaySplit(held: number, keepPercent: number, decimals: number) {
  const kept = roundMoney((held * keepPercent) / 100, decimals);
  return { kept, back: roundMoney(held - kept, decimals) };
}

/** Where an order stands, as its chip at the till. */
export function tillOrderStatus(row: {
  readonly status: string;
  readonly collect_by?: string | undefined;
  readonly late?: boolean | undefined;
  readonly state?: string | undefined;
}): ErpFieldOption {
  if (row.state === 'collected') return { value: 'collected', label: 'Collected', tone: 'good' };
  if (row.state === 'cancelled') return { value: 'cancelled', label: 'Cancelled', tone: 'neutral' };
  if (row.collect_by)
    return row.late
      ? { value: 'late', label: `Late since ${dayMediumLabel(row.collect_by)}`, tone: 'bad' }
      : {
          value: 'aside',
          label: `Set aside until ${dayMediumLabel(row.collect_by)}`,
          tone: 'accent',
        };
  const label = row.status.replace(/_/g, ' ');
  return {
    value: row.status,
    label: label.charAt(0).toUpperCase() + label.slice(1),
    tone: 'neutral',
  };
}

/**
 * Why this cart cannot be set aside, or null when it can: the goods are held at
 * the shop's own prices for one customer, and priced again by the server.
 */
export function layawayProblem(cart: {
  readonly lines: readonly CartLine[];
  readonly customerId: string;
  readonly cartDiscount: CartDiscount | null;
  readonly couponCode: string;
  readonly exchangeCredit: unknown;
}): string | null {
  if (cart.lines.some((line) => line.giftCard))
    return 'A gift card is sold at once. Take it off the order first.';
  if (cart.lines.some((line) => line.appointmentId))
    return 'A booking is charged at once. Take it off the order first.';
  if (cart.lines.some((line) => line.modifiers?.length || line.openPrice !== undefined))
    return 'Items with extras or a typed price cannot be set aside. Take them off the order first.';
  if (cart.cartDiscount || cart.couponCode || cart.lines.some((line) => line.discount))
    return 'Goods are set aside at the shop’s own prices. Take the discount or coupon off first.';
  if (cart.exchangeCredit) return 'Finish the exchange first, then set goods aside on a new order.';
  if (!cart.customerId) return 'Choose the customer the goods are for, then set them aside.';
  return null;
}

export function layawayLines(lines: readonly CartLine[]) {
  return lines.map((line) => ({
    product_id: line.productId,
    ...(line.variantId ? { product_variant_id: line.variantId } : {}),
    quantity: line.quantity,
  }));
}

/** The lines still to hand over, as the unit picker reads a cart. */
export function collectLines(lines: readonly TillOrderLine[]): readonly CartLine[] {
  return lines
    .filter((line) => line.to_collect > 0)
    .map((line) => ({
      key: String(line.line),
      productId: line.product_id,
      variantId: line.product_variant_id || undefined,
      name: line.name,
      quantity: line.to_collect,
      tax: null,
      tracks: line.tracks,
    }));
}

/** The deposit just taken, among the order's deposits. */
export function depositOf(order: OrderDeposits, id: string | undefined): Deposit | undefined {
  return order.deposits.find((deposit) => deposit.id === id);
}
