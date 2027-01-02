import type { LinePicks } from '@erp/kit/trackingPicks';
import { roundMoney, type TaxSettings } from './checkout';
import type { PackTier } from './packTiers';

/**
 * The till's cart and its discounts, priced the way checkout reconciles a
 * sale (sales `reconcileSaleTotals` + `allocateSaleLineDiscounts`): each line
 * is quantity × the server's unit price in minor units; a line's own discount
 * comes off that line; the cart discount is spread over the lines in
 * proportion to what is left of each (largest remainder, `money.Allocate`);
 * each line is taxed on its net. The sale's `discount` is the line discounts
 * plus the cart discount. Checkout cannot raise a price, so a price override
 * is a discount down to the new price, and its reason rides on the line note.
 */

export type LineDiscount =
  | { readonly kind: 'percent'; readonly value: number; readonly reason: string }
  /** An amount off the whole line. */
  | { readonly kind: 'amount'; readonly value: number; readonly reason: string }
  /** A new unit price (an override down from the catalog price). */
  | { readonly kind: 'price'; readonly value: number; readonly reason: string };

export interface CartDiscount {
  readonly kind: 'percent' | 'amount';
  readonly value: number;
  readonly reason: string;
}

/** A gift card line: a new card loaded with `amount`, or a top-up of the card `number`. */
export interface GiftCardSale {
  readonly amount: number;
  /** The card topped up, upper-case; absent for a new card. */
  readonly number?: string | undefined;
}

export interface CartModifier {
  readonly id: string;
  readonly name: string;
  readonly priceDelta: number;
}

/** How a line's units are told apart (`lineTracking.ts`). */
export type LineTracks = 'serial' | 'batch';

export interface CartLine {
  readonly key: string;
  readonly productId: string;
  readonly variantId?: string | undefined;
  readonly categoryId?: string | undefined;
  readonly name: string;
  readonly quantity: number;
  /** The unit a weighed, poured, or cut line is measured in (`measured.ts`); absent for pieces. */
  readonly unit?: string | undefined;
  readonly tax: TaxSettings | null;
  /** The catalog price when it was added: what the line sells for while the server is out of reach. */
  readonly listPrice?: number | undefined;
  /** Its packs with their own price, for pricing a pack while the server is out of reach. */
  readonly packTiers?: readonly PackTier[] | undefined;
  readonly discount?: LineDiscount | null | undefined;
  /** The age a buyer must have, for a product that needs an age check. */
  readonly minAge?: number | undefined;
  /** The cashier's note on the line (prints under it on the receipt). */
  readonly note?: string | undefined;
  /** Hospitality modifiers with verified server price deltas. */
  readonly modifiers?: readonly CartModifier[] | undefined;
  readonly course?: 'drinks' | 'starter' | 'main' | 'dessert' | 'other' | undefined;
  readonly seatNumber?: number | undefined;
  readonly kitchenNotes?: string | undefined;
  /** Open-price override for zero-base catalog items. */
  readonly openPrice?: number | undefined;
  /** Quantity already fired to KDS so re-firing sends only newly added items. */
  readonly firedQuantity?: number | undefined;
  /** Sells gift card value (`giftCardSale.ts`): one card, never discounted or taxed. */
  readonly giftCard?: GiftCardSale | undefined;
  /** Charges a booking (`bookingCharge.ts`): one unit, billed to the booking once. */
  readonly appointmentId?: string | undefined;
  /** The booking's price, charged instead of the catalog price, as the server does. */
  readonly bookingPrice?: number | undefined;
  /** Set when its units have serial numbers or batches to choose from. */
  readonly tracks?: LineTracks | undefined;
  /** The serial numbers or batches chosen by hand. */
  readonly picks?: LinePicks | undefined;
  /** Ad-hoc non-inventory custom/misc line rung up at the till. */
  readonly isCustom?: boolean | undefined;
  /** Whether a custom line is taxable at the company standard rate (default true). */
  readonly taxable?: boolean | undefined;
}

export interface TaxExemptOverride {
  readonly reason: string;
  readonly certificate: string;
  readonly approvalToken: string;
}

/** Creates an ad-hoc custom/open-price line with a unique key. */
export function customCartLine(input: {
  readonly name: string;
  readonly unitPrice: number;
  readonly quantity?: number | undefined;
  readonly taxable?: boolean | undefined;
  readonly note?: string | undefined;
}): CartLine {
  const id = `custom-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
  const taxable = input.taxable !== false;
  return {
    key: `custom:${id}`,
    productId: '',
    name: input.name.trim(),
    quantity: input.quantity && input.quantity > 0 ? input.quantity : 1,
    listPrice: input.unitPrice,
    tax: taxable ? null : { rate: 0, category: 'exempt' },
    isCustom: true,
    taxable,
    ...(input.note?.trim() ? { note: input.note.trim() } : {}),
  };
}

/** Duplicates a cart line (bumps qty by 1 for regular SKU, or clones custom/distinct line). */
export function duplicateCartLine(lines: readonly CartLine[], key: string): readonly CartLine[] {
  const target = lines.find((l) => l.key === key);
  if (!target || target.giftCard || target.appointmentId || target.tracks === 'serial')
    return lines;
  if (target.isCustom) {
    const { firedQuantity: _fired, picks: _picks, ...rest } = target;
    const clone: CartLine = {
      ...rest,
      key: `custom:${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
      quantity: 1,
    };
    const idx = lines.findIndex((l) => l.key === key);
    return [...lines.slice(0, idx + 1), clone, ...lines.slice(idx + 1)];
  }
  return addToCart(lines, target, 1);
}

export function cartLineSignatureKey(
  line: Pick<
    CartLine,
    'productId' | 'variantId' | 'modifiers' | 'course' | 'seatNumber' | 'kitchenNotes' | 'openPrice'
  > & { readonly appointmentId?: string | undefined },
): string {
  if (line.appointmentId) return `booking:${line.appointmentId}`;
  const base = `${line.productId}:${line.variantId ?? ''}`;
  const modIds = (line.modifiers ?? [])
    .map((m) => m.id)
    .sort()
    .join('+');
  const course = line.course ?? 'main';
  const seat = line.seatNumber ?? 1;
  const kNotes = line.kitchenNotes?.trim() ?? '';
  const open = line.openPrice !== undefined ? String(line.openPrice) : '';
  if (!modIds && course === 'main' && seat === 1 && !kNotes && !open) {
    return base;
  }
  return `${base}:s${seat}:${course}:m${modIds}:p${open}:n${kNotes}`;
}

export function toMinor(value: number, decimals: number): number {
  if (!Number.isFinite(value)) return 0;
  return Math.round(roundMoney(value, decimals) * 10 ** decimals);
}

export function fromMinor(minor: number, decimals: number): number {
  return roundMoney(minor / 10 ** decimals, decimals);
}

/** Half away from zero for a non-negative minor figure computed with a fraction. */
function roundMinor(value: number): number {
  return Math.max(0, roundMoney(value, 0));
}

const clampPercent = (value: number) => Math.min(100, Math.max(0, value));

/** A line's own discount in minor units, never more than the line. */
export function lineDiscountMinor(
  grossMinor: number,
  quantity: number,
  discount: LineDiscount | null | undefined,
  decimals: number,
): number {
  if (!discount || !Number.isFinite(discount.value) || discount.value <= 0) {
    return discount?.kind === 'price' && discount.value === 0 ? grossMinor : 0;
  }
  let off: number;
  switch (discount.kind) {
    case 'percent':
      off = roundMinor((grossMinor * clampPercent(discount.value)) / 100);
      break;
    case 'amount':
      off = toMinor(discount.value, decimals);
      break;
    case 'price':
      off = grossMinor - toMinor(roundMoney(quantity * discount.value, decimals), decimals);
      break;
  }
  return Math.min(grossMinor, Math.max(0, off));
}

/**
 * Splits `total` over `weights` in proportion, whole units only, the
 * remainder going to the largest fractions first (backend `money.Allocate`).
 */
export function allocateMinor(total: number, weights: readonly number[]): number[] {
  const out = weights.map(() => 0);
  if (weights.length === 0 || total === 0) return out;
  const valid = weights.map((w) => (w > 0 && Number.isFinite(w) ? w : 0));
  let sum = valid.reduce((a, b) => a + b, 0);
  const effective = sum > 0 ? valid : valid.map(() => 1);
  if (sum <= 0) sum = weights.length;
  const magnitude = Math.abs(total);
  let remaining = magnitude;
  const rems: { idx: number; frac: number }[] = [];
  effective.forEach((w, idx) => {
    if (w <= 0) return;
    const exact = (magnitude * w) / sum;
    const base = Math.floor(exact);
    remaining -= base;
    out[idx] = total < 0 ? -base : base;
    rems.push({ idx, frac: exact - base });
  });
  // Array.prototype.sort is stable, like the server's SliceStable.
  rems.sort((a, b) => b.frac - a.frac);
  for (let k = 0; k < remaining && k < rems.length; k += 1) {
    const at = rems[k]?.idx ?? 0;
    out[at] = (out[at] ?? 0) + (total < 0 ? -1 : 1);
  }
  return out;
}

export interface PricedCartLine {
  readonly quantity: number;
  /** The server's unit price (`resolveBulkPrices` final_price). */
  readonly unitPrice: number;
  readonly taxRate: number;
  readonly discount?: LineDiscount | null | undefined;
  /** False for gift card value: no discount of its own and no share of the cart's. */
  readonly discountable?: boolean | undefined;
  /** The promotions the server places on this line (`applyPromotions` lines). */
  readonly promotion?: number | undefined;
}

interface CartLineTotals {
  readonly gross: number;
  /** The line's own discount. */
  readonly lineDiscount: number;
  /** Its share of the cart discount: the promotions placed on it and its part of the rest. */
  readonly cartShare: number;
  /** What the line sells for before tax is added: gross less both discounts. */
  readonly net: number;
  readonly tax: number;
}

export interface CartTotals {
  readonly lines: readonly CartLineTotals[];
  readonly subtotal: number;
  readonly lineDiscounts: number;
  readonly cartDiscount: number;
  readonly promoDiscount?: number | undefined;
  /** The sale's `discount`: line discounts plus the cart and promotion/coupon discounts. */
  readonly discount: number;
  /** What a cart discount can come off: the discountable lines after their own discounts. */
  readonly discountable?: number | undefined;
  /** What an order at a table (or the types the company chose) adds, and the tax on it. */
  readonly serviceCharge?:
    | { readonly pct: number; readonly amount: number; readonly tax: number }
    | undefined;
  readonly tax: number;
  readonly total: number;
}

export function cartTotals(
  lines: readonly PricedCartLine[],
  cartDiscount: CartDiscount | null | undefined,
  pricing: {
    readonly decimals: number;
    readonly pricesIncludeTax: boolean;
    readonly promoDiscount?: number | undefined;
    /** A percentage of the goods after every discount, gift card value left out (`serviceChargeFor`). */
    readonly serviceCharge?: { readonly pct: number; readonly taxRate: number } | null | undefined;
  },
): CartTotals {
  const { decimals, pricesIncludeTax, promoDiscount = 0, serviceCharge } = pricing;
  const taxOn = (net: number, rate: number) =>
    rate > 0
      ? roundMoney(Math.max(0, net * (rate / (pricesIncludeTax ? 100 + rate : 100))), decimals)
      : 0;
  const gross = lines.map((line) =>
    toMinor(roundMoney(line.quantity * line.unitPrice, decimals), decimals),
  );
  const discountable = lines.map((line) => line.discountable !== false);
  const own = lines.map((line, i) =>
    discountable[i] ? lineDiscountMinor(gross[i] ?? 0, line.quantity, line.discount, decimals) : 0,
  );
  const subtotalMinor = gross.reduce((a, b) => a + b, 0);
  const ownMinor = own.reduce((a, b) => a + b, 0);
  // Gift card value is loaded in full: a cart discount comes off the goods only.
  const weights = gross.map((g, i) => (discountable[i] ? g - (own[i] ?? 0) : 0));
  const left = weights.reduce((a, b) => a + b, 0);
  let cartMinor = 0;
  if (cartDiscount && Number.isFinite(cartDiscount.value) && cartDiscount.value > 0) {
    cartMinor =
      cartDiscount.kind === 'percent'
        ? roundMinor((left * clampPercent(cartDiscount.value)) / 100)
        : toMinor(cartDiscount.value, decimals);
    cartMinor = Math.min(left, Math.max(0, cartMinor));
  }
  const promoMinor =
    Number.isFinite(promoDiscount) && promoDiscount > 0
      ? Math.min(Math.max(0, left - cartMinor), toMinor(promoDiscount, decimals))
      : 0;
  const orderDiscountMinor = cartMinor + promoMinor;
  // As the server books it (allocateSaleLineDiscounts): each promotion on the
  // lines it applies to, as far as they and the order discount reach; the
  // rest (cart discount, coupon) in proportion to what is left of each line.
  let placed = lines.map((line, i) =>
    discountable[i]
      ? Math.min(Math.max(0, toMinor(line.promotion ?? 0, decimals)), weights[i] ?? 0)
      : 0,
  );
  let placedMinor = placed.reduce((a, b) => a + b, 0);
  if (placedMinor > orderDiscountMinor) {
    placed = allocateMinor(orderDiscountMinor, placed);
    placedMinor = orderDiscountMinor;
  }
  const rest = allocateMinor(
    orderDiscountMinor - placedMinor,
    weights.map((w, i) => w - (placed[i] ?? 0)),
  );
  const shares = rest.map((r, i) => r + (placed[i] ?? 0));
  let taxMinor = 0;
  const out = lines.map((line, i) => {
    const netMinor = (gross[i] ?? 0) - (own[i] ?? 0) - (shares[i] ?? 0);
    const net = fromMinor(netMinor, decimals);
    const tax = taxOn(net, line.taxRate);
    taxMinor += toMinor(tax, decimals);
    return {
      gross: fromMinor(gross[i] ?? 0, decimals),
      lineDiscount: fromMinor(own[i] ?? 0, decimals),
      cartShare: fromMinor(shares[i] ?? 0, decimals),
      net,
      tax,
    };
  });
  const discountMinor = ownMinor + orderDiscountMinor;
  const goodsMinor = left - orderDiscountMinor;
  const charge =
    serviceCharge && serviceCharge.pct > 0
      ? roundMoney((fromMinor(goodsMinor, decimals) * serviceCharge.pct) / 100, decimals)
      : 0;
  const chargeTax = taxOn(charge, serviceCharge?.taxRate ?? 0);
  taxMinor += toMinor(chargeTax, decimals);
  const totalMinor =
    subtotalMinor - discountMinor + toMinor(charge, decimals) + (pricesIncludeTax ? 0 : taxMinor);
  return {
    lines: out,
    subtotal: fromMinor(subtotalMinor, decimals),
    lineDiscounts: fromMinor(ownMinor, decimals),
    cartDiscount: fromMinor(cartMinor, decimals),
    ...(promoMinor > 0 ? { promoDiscount: fromMinor(promoMinor, decimals) } : {}),
    discount: fromMinor(discountMinor, decimals),
    discountable: fromMinor(left, decimals),
    ...(serviceCharge && charge > 0
      ? { serviceCharge: { pct: serviceCharge.pct, amount: charge, tax: chargeTax } }
      : {}),
    tax: fromMinor(taxMinor, decimals),
    total: fromMinor(totalMinor, decimals),
  };
}

/** The note a discounted or modified line carries to the receipt. */
export function lineNote(
  line: Pick<CartLine, 'discount' | 'note' | 'modifiers' | 'kitchenNotes'>,
  formatAmount: (n: number) => string,
): string {
  const parts: string[] = [];
  if (line.modifiers && line.modifiers.length > 0) {
    parts.push(line.modifiers.map((m) => `+ ${m.name}`).join(', '));
  }
  const d = line.discount;
  // A price override to zero is a real discount; a zero percent or amount is none.
  if (d && (d.kind === 'price' ? d.value >= 0 : d.value > 0)) {
    const what =
      d.kind === 'percent'
        ? `${d.value}% off`
        : d.kind === 'amount'
          ? `${formatAmount(d.value)} off`
          : `Price override to ${formatAmount(d.value)}`;
    parts.push(d.reason.trim() ? `${what}: ${d.reason.trim()}` : what);
  }
  if (line.kitchenNotes?.trim()) parts.push(line.kitchenNotes.trim());
  if (line.note?.trim()) parts.push(line.note.trim());
  return parts.join(' · ');
}

/** A short badge for a line's discount ("−10%", "−2.00", "@ 8.00"). */
export function discountBadge(
  discount: LineDiscount | CartDiscount | null | undefined,
  formatAmount: (n: number) => string,
): string {
  if (!discount) return '';
  if (discount.kind === 'percent') return `−${discount.value}%`;
  if (discount.kind === 'amount') return `−${formatAmount(discount.value)}`;
  return `@ ${formatAmount(discount.value)}`;
}

const roundQty = (q: number) => Math.round(q * 1000) / 1000;

/** The picks of two lines that become one. Batches chosen by hand no longer add up, so they go. */
function joinPicks(a: LinePicks | undefined, b: LinePicks | undefined): LinePicks | undefined {
  const serials = [...new Set([...(a?.serials ?? []), ...(b?.serials ?? [])])];
  return serials.length > 0 ? { serials, batches: null } : undefined;
}

/** Adds `quantity` of a product to the cart, or increments a line already there. */
export function addToCart(
  lines: readonly CartLine[],
  line: CartLine,
  quantity = 1,
): readonly CartLine[] {
  const qty = roundQty(quantity);
  return lines.some((l) => l.key === line.key)
    ? lines.map((l) => {
        if (l.key !== line.key) return l;
        const picks = line.picks ? joinPicks(l.picks, line.picks) : l.picks;
        return { ...l, quantity: roundQty(l.quantity + qty), ...(picks ? { picks } : {}) };
      })
    : [...lines, { ...line, quantity: qty }];
}

export function setLineQuantity(
  lines: readonly CartLine[],
  key: string,
  quantity: number,
): readonly CartLine[] {
  const qty = roundQty(quantity);
  return qty <= 0
    ? lines.filter((l) => l.key !== key)
    : lines.map((l) => (l.key === key ? { ...l, quantity: qty } : l));
}

/** How many items the cart holds: a weighed line is one item, whatever it weighs. */
export function itemsInCart(
  lines: readonly { readonly quantity: number; readonly unit?: string | undefined }[],
): number {
  return lines.reduce(
    (sum, l) => sum + (l.unit || !Number.isInteger(l.quantity) ? 1 : l.quantity),
    0,
  );
}

/**
 * Puts an edited line back in the cart. An edit that changes the line's key
 * (seat, course, modifiers, open price) can land on a line already there: the
 * two merge, adding their quantities and what was already fired to the kitchen.
 */
export function replaceCartLine(
  lines: readonly CartLine[],
  oldKey: string,
  next: CartLine,
): readonly CartLine[] {
  const twin = next.key === oldKey ? undefined : lines.find((l) => l.key === next.key);
  if (!twin) return lines.map((l) => (l.key === oldKey ? next : l));
  const fired = roundQty((twin.firedQuantity ?? 0) + (next.firedQuantity ?? 0));
  const { firedQuantity: _fired, picks: _picks, ...merged } = next;
  const picks = joinPicks(twin.picks, next.picks);
  return lines
    .filter((l) => l.key !== oldKey)
    .map((l) =>
      l.key === next.key
        ? {
            ...merged,
            quantity: roundQty(twin.quantity + next.quantity),
            ...(fired > 0 ? { firedQuantity: fired } : {}),
            ...(picks ? { picks } : {}),
          }
        : l,
    );
}

/** What has not gone to the kitchen yet: each line with the quantity still to fire (never a gift card). */
export function unfiredLines(
  lines: readonly CartLine[],
): readonly { readonly line: CartLine; readonly quantity: number }[] {
  return lines
    .filter((line) => !line.giftCard)
    .map((line) => ({ line, quantity: roundQty(line.quantity - (line.firedQuantity ?? 0)) }))
    .filter((entry) => entry.quantity > 0);
}

/**
 * Records what a kitchen ticket carried, by line key. Only the quantities sent
 * count as fired: a line added while the ticket was on its way still fires next.
 */
export function markFired(
  lines: readonly CartLine[],
  sent: ReadonlyMap<string, number>,
): readonly CartLine[] {
  return lines.map((l) => {
    const quantity = sent.get(l.key);
    return quantity && quantity > 0
      ? { ...l, firedQuantity: roundQty((l.firedQuantity ?? 0) + quantity) }
      : l;
  });
}
