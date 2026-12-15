import type { CartLine, GiftCardSale } from './cart';
import { newIdempotencyKey, roundMoney, type TaxSettings } from './checkout';

/**
 * Gift cards sold at the till (sales `processSaleTransaction` gift card
 * lines): a line with `is_gift_card` issues a new card loaded with the line's
 * amount, or tops up the card in `gift_card_number`. The server records the
 * line against the company's SYS-GIFT-CARD product, loads the card in the sale
 * transaction, and answers each card's number and its one-time PIN in
 * `gift_cards`. A gift card line is one card (quantity 1), is never
 * discounted, taxed or earns points, and needs the server: it never waits in
 * the offline queue.
 */

/** The product id the till sends for an open-value gift card line. */
export const GIFT_CARD_PRODUCT_ID = 'gift_card';
/** The system product the server records gift card lines against. */
const SYSTEM_GIFT_CARD_SKU = 'SYS-GIFT-CARD';
/** The most one card can be loaded with in a sale (`maxGiftCardSaleValue`). */
export const GIFT_CARD_MAX_VALUE = 100_000;
/** Gift card value is tax exempt (the system product's tax category). */
export const GIFT_CARD_TAX: TaxSettings = { rate: null, category: 'exempt' };
const GIFT_CARD_PRODUCT_TYPES = ['gift_card', 'giftcard', 'gift_certificate'];

export const GIFT_CARDS_OFFLINE =
  'The till is offline: gift cards are sold and topped up only online. Try again once it reconnects.';

/** A typed or scanned card number as the server stores it: trimmed, upper-case. */
export function normalizeCardNumber(raw: string): string {
  return raw.trim().toUpperCase();
}

export function isGiftCardLine(line: Pick<CartLine, 'giftCard'>): boolean {
  return !!line.giftCard;
}

/** Why `amount` cannot go on a card, or null when it can. */
export function giftCardAmountProblem(
  amount: number | null,
  decimals: number,
  money: (n: number) => string,
): string | null {
  if (amount === null || !Number.isFinite(amount)) return 'Enter the amount to load.';
  const rounded = roundMoney(amount, decimals);
  if (rounded <= 0) return 'Enter an amount above zero.';
  if (rounded > GIFT_CARD_MAX_VALUE) {
    return `One card holds at most ${money(GIFT_CARD_MAX_VALUE)}.`;
  }
  return null;
}

/** A new card (no number) or a top-up of `number`, as one cart line of its own. */
export function giftCardLine(input: {
  readonly amount: number;
  readonly number?: string | undefined;
  readonly decimals: number;
}): CartLine {
  const number = input.number ? normalizeCardNumber(input.number) : '';
  const giftCard: GiftCardSale = {
    amount: roundMoney(input.amount, input.decimals),
    ...(number ? { number } : {}),
  };
  return {
    key: newIdempotencyKey(GIFT_CARD_PRODUCT_ID),
    productId: GIFT_CARD_PRODUCT_ID,
    name: number ? `Gift card top-up · ${number}` : 'New gift card',
    quantity: 1,
    tax: GIFT_CARD_TAX,
    giftCard,
  };
}

/** The `processSaleTransaction` item for a gift card line: its amount in full, nothing off, no tax. */
export function giftCardSaleItem(
  line: CartLine & { readonly giftCard: GiftCardSale },
  decimals: number,
): Record<string, unknown> {
  const amount = roundMoney(line.giftCard.amount, decimals);
  return {
    product_id: GIFT_CARD_PRODUCT_ID,
    product_name: line.name,
    quantity: 1,
    unit_price: amount,
    discount_total: 0,
    tax_total: 0,
    line_total: amount,
    is_gift_card: true,
    ...(line.giftCard.number ? { gift_card_number: line.giftCard.number } : {}),
  };
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

/**
 * Whether a line of a booked sale (its `items` JSON) sold gift card value: the
 * server marks it `is_gift_card` and records it against the SYS-GIFT-CARD
 * product; a top-up also carries the card number. Such a line cannot be returned.
 */
export function isGiftCardSaleItem(item: Readonly<Record<string, unknown>>): boolean {
  return (
    item['is_gift_card'] === true ||
    text(item['gift_card_number']) !== '' ||
    text(item['sku']).toUpperCase() === SYSTEM_GIFT_CARD_SKU ||
    text(item['product_id']).toLowerCase() === GIFT_CARD_PRODUCT_ID ||
    GIFT_CARD_PRODUCT_TYPES.includes(text(item['product_type']).toLowerCase())
  );
}

/** A card the sale issued or topped up. The PIN is only on the answer that first issued it. */
export interface IssuedGiftCard {
  readonly cardId: string;
  readonly number: string;
  readonly amount: number;
  readonly balance: number;
  readonly reloaded: boolean;
  /** Shown here once; it is not kept anywhere. Empty for a top-up or a withheld PIN. */
  readonly pin: string;
  /** A retried sale cannot show a new card's PIN again: a manager resets it. */
  readonly pinWithheld: boolean;
}

/** The `gift_cards` of a `processSaleTransaction` answer. */
export function issuedGiftCards(res: unknown): readonly IssuedGiftCard[] {
  const list =
    res && typeof res === 'object' ? (res as Record<string, unknown>)['gift_cards'] : null;
  if (!Array.isArray(list)) return [];
  return list.flatMap((raw) => {
    if (!raw || typeof raw !== 'object') return [];
    const row = raw as Record<string, unknown>;
    const number = text(row['card_number']);
    const cardId = text(row['card_id']);
    if (!number && !cardId) return [];
    const reloaded = row['reloaded'] === true;
    const pin = reloaded ? '' : text(row['pin']);
    return [
      {
        cardId,
        number,
        amount: Number(row['amount']) || 0,
        balance: Number(row['balance']) || 0,
        reloaded,
        pin,
        pinWithheld: !reloaded && (row['pin_withheld'] === true || pin === ''),
      },
    ];
  });
}
