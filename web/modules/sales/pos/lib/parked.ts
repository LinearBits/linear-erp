import type { TaxSettings } from './checkout';
import type { CartDiscount, CartLine, CartModifier, GiftCardSale, LineDiscount } from './cart';
import { parsePackTiers } from './packTiers';
import { GIFT_CARD_PRODUCT_ID, GIFT_CARD_TAX, normalizeCardNumber } from './giftCardSale';
import { parsePicks } from './lineTracking';
import { measuredUnit } from './measured';
import { parseOrderType, type OrderType } from './tableService';

/**
 * Parked carts (linear-erp terminal "hold / recall"): a cart put aside on one
 * register so the till can serve the next shopper, then resumed. They live in
 * this browser, per register, under `pos:parked:<registerId>`, and on the
 * server too when the till is online with an open session, so another device
 * on the register can recall them. Nothing is booked until the resumed cart is
 * paid. Prices are checked again on resume, because they are read live from
 * the server.
 */

export const MAX_PARKED = 20;

/** The dining table (or bar tab) a hospitality order is on. */
export interface ParkedTable {
  readonly id?: string | undefined;
  readonly label: string;
  readonly guestCount: number;
}

/** Credit from goods brought back, held on the sale they came from until an order spends it. */
export interface ParkedExchangeCredit {
  readonly amount: number;
  readonly returnId: string;
  readonly originalSaleId: string;
  readonly returnNumber: string;
  readonly customerId?: string | undefined;
}

/** The online order a cart was made from, finished by the sale that pays for it. */
export interface OnlineOrderRef {
  readonly id: string;
  readonly number: string;
  /** What the guest was told it costs. */
  readonly total: number;
  /** What the guest paid online that the sale takes as its payment. */
  readonly held?: number | undefined;
}

export interface ParkedCart {
  readonly id: string;
  readonly registerId: string;
  readonly label: string;
  readonly parkedAt: string;
  readonly customerId: string;
  readonly customerName: string;
  readonly lines: readonly CartLine[];
  readonly discount: CartDiscount | null;
  /** The coupon typed on the sale, checked again when the cart is resumed. */
  readonly couponCode?: string | undefined;
  /** Optional cashier note saved with the order or hold. */
  readonly note?: string | undefined;
  /** The exchange this order is paid with; the server refuses credit spent meanwhile. */
  readonly exchangeCredit?: ParkedExchangeCredit | undefined;
  /** The table the order is on, so paying it after a resume still closes the table's check. */
  readonly table?: ParkedTable | undefined;
  /** Kitchen tickets already fired for this order, settled when it is paid. */
  readonly ticketIds?: readonly string[] | undefined;
  /** Dine in, takeaway or delivery, on a till that serves tables. */
  readonly orderType?: OrderType | undefined;
  /** Who sold the order, when that is not the cashier. */
  readonly salesRepId?: string | undefined;
  readonly onlineOrder?: OnlineOrderRef | undefined;
  readonly server?:
    | {
        readonly state: 'pending' | 'confirmed';
        readonly sessionId: string;
        readonly total: number;
      }
    | undefined;
}

export function parkedStorageKey(registerId: string): string {
  return `pos:parked:${registerId}`;
}

const text = (value: unknown) => (typeof value === 'string' ? value : '');
const finite = (value: unknown): number | null =>
  typeof value === 'number' && Number.isFinite(value) ? value : null;

function parseTax(raw: unknown): TaxSettings | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  return { rate: finite(row['rate']), category: text(row['category']) };
}

function parseLineDiscount(raw: unknown): LineDiscount | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  const value = finite(row['value']);
  const kind = row['kind'];
  if (value === null || value < 0) return null;
  if (kind !== 'percent' && kind !== 'amount' && kind !== 'price') return null;
  return { kind, value, reason: text(row['reason']) };
}

function parseCartDiscount(raw: unknown): CartDiscount | null {
  const parsed = parseLineDiscount(raw);
  return parsed && parsed.kind !== 'price' ? { ...parsed, kind: parsed.kind } : null;
}

function parseModifiers(raw: unknown): readonly CartModifier[] | undefined {
  if (!Array.isArray(raw)) return undefined;
  const mods: CartModifier[] = [];
  for (const item of raw) {
    if (!item || typeof item !== 'object') continue;
    const m = item as Record<string, unknown>;
    const id = text(m['id']);
    const name = text(m['name']);
    if (!id || !name) continue;
    mods.push({ id, name, priceDelta: finite(m['priceDelta']) ?? finite(m['price_delta']) ?? 0 });
  }
  return mods.length > 0 ? mods : undefined;
}

/** A parked gift card line keeps its amount and card: it has no catalog price to read again. */
function parseGiftCard(raw: unknown): GiftCardSale | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const row = raw as Record<string, unknown>;
  const amount = finite(row['amount']);
  if (amount === null || amount <= 0) return undefined;
  const number = normalizeCardNumber(text(row['number']));
  return { amount, ...(number ? { number } : {}) };
}

function parseCourse(raw: unknown): CartLine['course'] {
  const c = text(raw);
  return c === 'drinks' || c === 'starter' || c === 'main' || c === 'dessert' || c === 'other'
    ? c
    : undefined;
}

function parseLine(raw: unknown): CartLine | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  const productId = text(row['productId']);
  const isCustom = row['isCustom'] === true;
  const quantity = finite(row['quantity']);
  if ((!productId && !isCustom) || quantity === null || quantity <= 0) return null;
  if (productId === GIFT_CARD_PRODUCT_ID) {
    const giftCard = parseGiftCard(row['giftCard']);
    if (!giftCard) return null;
    return {
      key: text(row['key']) || `${productId}:${giftCard.number ?? ''}`,
      productId,
      name: text(row['name']) || 'Gift card',
      quantity: 1,
      tax: GIFT_CARD_TAX,
      giftCard,
    };
  }
  const variantId = text(row['variantId']) || undefined;
  const categoryId = text(row['categoryId']) || undefined;
  const unit = measuredUnit(row['unit'])?.id;
  const modifiers = parseModifiers(row['modifiers']);
  const course = parseCourse(row['course']);
  const seatRaw = finite(row['seatNumber']);
  const seatNumber = seatRaw !== null && seatRaw >= 1 ? Math.floor(seatRaw) : undefined;
  const kitchenNotes = text(row['kitchenNotes']) || undefined;
  const openRaw = finite(row['openPrice']);
  const listPrice = finite(row['listPrice']);
  const packTiers = parsePackTiers(row['packTiers']);
  const openPrice = openRaw !== null && openRaw > 0 ? openRaw : undefined;
  const firedRaw = finite(row['firedQuantity']);
  const firedQuantity = firedRaw !== null && firedRaw > 0 ? firedRaw : undefined;
  const minAge = finite(row['minAge']);
  const appointmentId = text(row['appointmentId']) || undefined;
  const bookingRaw = finite(row['bookingPrice']);
  const bookingPrice =
    appointmentId && bookingRaw !== null && bookingRaw > 0 ? bookingRaw : undefined;
  const tracks =
    row['tracks'] === 'serial' || row['tracks'] === 'batch' ? row['tracks'] : undefined;
  const picks = tracks ? parsePicks(row['picks']) : undefined;
  const taxable = typeof row['taxable'] === 'boolean' ? row['taxable'] : undefined;
  return {
    key: text(row['key']) || `${productId}:${variantId ?? ''}`,
    productId,
    variantId,
    ...(categoryId ? { categoryId } : {}),
    name: text(row['name']) || 'Item',
    quantity,
    ...(unit ? { unit } : {}),
    tax: parseTax(row['tax']),
    discount: parseLineDiscount(row['discount']),
    note: text(row['note']) || undefined,
    ...(modifiers ? { modifiers } : {}),
    ...(course ? { course } : {}),
    ...(seatNumber !== undefined ? { seatNumber } : {}),
    ...(kitchenNotes ? { kitchenNotes } : {}),
    ...(openPrice !== undefined ? { openPrice } : {}),
    ...(listPrice !== null && listPrice >= 0 ? { listPrice } : {}),
    ...(packTiers ? { packTiers } : {}),
    ...(firedQuantity !== undefined ? { firedQuantity } : {}),
    ...(minAge !== null && minAge > 0 ? { minAge } : {}),
    ...(appointmentId ? { appointmentId, quantity: 1 } : {}),
    ...(bookingPrice !== undefined ? { bookingPrice } : {}),
    ...(tracks ? { tracks } : {}),
    ...(picks ? { picks } : {}),
    ...(isCustom ? { isCustom: true } : {}),
    ...(taxable !== undefined ? { taxable } : {}),
  };
}

function parseTable(raw: unknown): ParkedTable | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const row = raw as Record<string, unknown>;
  const label = text(row['label']).trim();
  if (!label) return undefined;
  const id = text(row['id']) || undefined;
  const guests = finite(row['guestCount']);
  return {
    ...(id ? { id } : {}),
    label,
    guestCount: guests !== null && guests >= 1 ? Math.floor(guests) : 1,
  };
}

function parseExchangeCredit(raw: unknown): ParkedExchangeCredit | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const row = raw as Record<string, unknown>;
  const amount = finite(row['amount']);
  const returnId = text(row['returnId']);
  const originalSaleId = text(row['originalSaleId']);
  const customerId = text(row['customerId']);
  if (amount === null || amount <= 0 || !returnId || !originalSaleId) return undefined;
  return {
    amount,
    returnId,
    originalSaleId,
    returnNumber: text(row['returnNumber']) || 'an earlier return',
    ...(customerId ? { customerId } : {}),
  };
}

function parseOnlineOrder(raw: unknown): OnlineOrderRef | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const row = raw as Record<string, unknown>;
  const id = text(row['id']);
  const total = finite(row['total']);
  if (!id || total === null) return undefined;
  const held = finite(row['held']);
  return { id, number: text(row['number']), total, ...(held !== null && held > 0 ? { held } : {}) };
}

/**
 * What a parked order carries besides its lines, read from this
 * browser's copy or the server row's `order_context`; absent fields are left out.
 */
export function parkedOrderContext(
  raw: unknown,
): Pick<
  ParkedCart,
  | 'couponCode'
  | 'note'
  | 'exchangeCredit'
  | 'table'
  | 'ticketIds'
  | 'orderType'
  | 'salesRepId'
  | 'onlineOrder'
> {
  if (!raw || typeof raw !== 'object') return {};
  const row = raw as Readonly<Record<string, unknown>>;
  const couponCode = text(row['couponCode']).trim();
  const note = text(row['note']).trim();
  const exchangeCredit = parseExchangeCredit(row['exchangeCredit']);
  const table = parseTable(row['table']);
  const ticketIds = Array.isArray(row['ticketIds'])
    ? row['ticketIds'].filter((id): id is string => typeof id === 'string' && id !== '')
    : [];
  const orderType = parseOrderType(row['orderType']);
  const salesRepId = text(row['salesRepId']).trim();
  const onlineOrder = parseOnlineOrder(row['onlineOrder']);
  return {
    ...(couponCode ? { couponCode } : {}),
    ...(note ? { note } : {}),
    ...(exchangeCredit ? { exchangeCredit } : {}),
    ...(table ? { table } : {}),
    ...(ticketIds.length > 0 ? { ticketIds } : {}),
    ...(orderType ? { orderType } : {}),
    ...(salesRepId ? { salesRepId } : {}),
    ...(onlineOrder ? { onlineOrder } : {}),
  };
}

/** The parked carts stored for a register, newest first; junk is dropped, never thrown. */
export function parseParked(raw: string | null, registerId: string): readonly ParkedCart[] {
  if (!raw) return [];
  let list: unknown;
  try {
    list = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(list)) return [];
  const out: ParkedCart[] = [];
  for (const item of list) {
    if (!item || typeof item !== 'object') continue;
    const row = item as Record<string, unknown>;
    const id = text(row['id']);
    const lines = Array.isArray(row['lines'])
      ? row['lines'].map(parseLine).filter((l): l is CartLine => l !== null)
      : [];
    if (!id || lines.length === 0 || text(row['registerId']) !== registerId) continue;
    out.push({
      id,
      registerId,
      label: text(row['label']),
      parkedAt: text(row['parkedAt']),
      customerId: text(row['customerId']),
      customerName: text(row['customerName']),
      lines,
      discount: parseCartDiscount(row['discount']),
      ...parkedOrderContext(row),
      ...parseServer(row['server']),
    });
  }
  return out;
}

/** Parks a cart without evicting an unpaid sale when the register is full. */
export function parkCart(list: readonly ParkedCart[], cart: ParkedCart): readonly ParkedCart[] {
  if (list.length >= MAX_PARKED && !list.some((row) => row.id === cart.id)) return list;
  return [cart, ...list.filter((c) => c.id !== cart.id)];
}

export function removeParked(list: readonly ParkedCart[], id: string): readonly ParkedCart[] {
  return list.filter((c) => c.id !== id);
}

/** A cashier-facing name: their label, the table, the online order, the customer, or the first item. */
export function parkedTitle(cart: ParkedCart): string {
  if (cart.label.trim()) return cart.label.trim();
  if (cart.table?.label.trim()) return cart.table.label.trim();
  if (cart.onlineOrder) return `Online ${cart.onlineOrder.number}`;
  if (cart.customerName.trim()) return cart.customerName.trim();
  const first = cart.lines[0]?.name ?? 'Cart';
  return cart.lines.length > 1 ? `${first} + ${cart.lines.length - 1} more` : first;
}

/** The id a server-parked order takes in the till's list. */
export const SERVER_PARKED_PREFIX = 'server:';

function parseServer(raw: unknown): Pick<ParkedCart, 'server'> {
  if (!raw || typeof raw !== 'object') return {};
  const server = raw as Record<string, unknown>;
  const state = server['state'];
  if (state !== 'pending' && state !== 'confirmed') return {};
  return {
    server: { state, sessionId: text(server['sessionId']), total: finite(server['total']) ?? 0 },
  };
}

export function parkedServerId(cart: ParkedCart): string | null {
  if (cart.id.startsWith(SERVER_PARKED_PREFIX)) return cart.id.slice(SERVER_PARKED_PREFIX.length);
  return cart.server ? cart.id : null;
}

/**
 * This browser's parked carts, then the register's server-parked orders that
 * are not already among them (a server order with no lines is skipped).
 */
export function withServerParked(
  local: readonly ParkedCart[],
  serverRows: readonly Readonly<Record<string, unknown>>[],
  registerId: string,
  now: () => string = () => new Date().toISOString(),
): readonly ParkedCart[] {
  const localIds = new Set(local.map((c) => parkedServerId(c) ?? c.id));
  const remote: ParkedCart[] = [];
  for (const row of serverRows) {
    const id = `${SERVER_PARKED_PREFIX}${String(row['id'] ?? '')}`;
    if (!row['id'] || localIds.has(String(row['id']))) continue;
    const lines = Array.isArray(row['cart'])
      ? row['cart'].map(parseLine).filter((l): l is CartLine => l !== null)
      : [];
    if (lines.length === 0) continue;
    const customer =
      row['customer'] && typeof row['customer'] === 'object'
        ? (row['customer'] as Record<string, unknown>)
        : null;
    remote.push({
      id,
      registerId: String(row['register_id'] ?? registerId),
      label: String(row['name'] ?? ''),
      parkedAt: String(row['parked_at'] ?? row['created_at'] ?? now()),
      customerId: String(customer?.['id'] ?? ''),
      customerName: String(customer?.['name'] ?? ''),
      lines,
      discount: parseCartDiscount(row['cart_discount']),
      ...parkedOrderContext(row['order_context']),
      server: {
        state: 'confirmed',
        sessionId: String(row['session_id'] ?? ''),
        total: Number(row['total']) || 0,
      },
    });
  }
  return [...local, ...remote];
}
