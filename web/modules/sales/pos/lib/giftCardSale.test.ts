import { describe, expect, it } from 'vitest';
import {
  giftCardAmountProblem,
  giftCardLine,
  isGiftCardLine,
  isGiftCardSaleItem,
  issuedGiftCards,
  normalizeCardNumber,
} from './giftCardSale';

const usd = (n: number) => n.toFixed(2);

describe('gift cards sold at the till', () => {
  it('reads a typed or scanned card number as the server stores it', () => {
    expect(normalizeCardNumber('  gc-12ab \n')).toBe('GC-12AB');
    expect(normalizeCardNumber('')).toBe('');
  });

  it('makes each card a line of its own: one card, exempt from tax, its amount rounded', () => {
    const fresh = giftCardLine({ amount: 25.004, decimals: 2 });
    expect(fresh).toMatchObject({
      productId: 'gift_card',
      name: 'New gift card',
      quantity: 1,
      tax: { rate: null, category: 'exempt' },
      giftCard: { amount: 25 },
    });
    expect(fresh.giftCard).not.toHaveProperty('number');
    const topUp = giftCardLine({ amount: 10, number: 'gc-9', decimals: 2 });
    expect(topUp).toMatchObject({ name: 'Gift card top-up · GC-9', giftCard: { number: 'GC-9' } });
    expect(topUp.key).not.toBe(giftCardLine({ amount: 10, number: 'gc-9', decimals: 2 }).key);
    expect(isGiftCardLine(topUp)).toBe(true);
    expect(isGiftCardLine({ giftCard: undefined })).toBe(false);
  });

  it('loads a card with a positive amount up to the server limit', () => {
    expect(giftCardAmountProblem(null, 2, usd)).toBe('Enter the amount to load.');
    expect(giftCardAmountProblem(0.004, 2, usd)).toBe('Enter an amount above zero.');
    expect(giftCardAmountProblem(100_000.01, 2, usd)).toBe('One card holds at most 100000.00.');
    expect(giftCardAmountProblem(100_000, 2, usd)).toBeNull();
  });

  it('knows a booked gift card line by what the server stored, not by a product id', () => {
    // The server rewrites the line to its SYS-GIFT-CARD product.
    expect(isGiftCardSaleItem({ product_id: 'p-sys', is_gift_card: true })).toBe(true);
    expect(isGiftCardSaleItem({ product_id: 'p-sys', sku: 'sys-gift-card' })).toBe(true);
    expect(isGiftCardSaleItem({ product_id: 'p-sys', gift_card_number: 'GC-1' })).toBe(true);
    expect(isGiftCardSaleItem({ product_id: 'p-gc', product_type: 'gift_card' })).toBe(true);
    expect(isGiftCardSaleItem({ product_id: 'gift_card' })).toBe(true);
    expect(isGiftCardSaleItem({ product_id: 'p1', sku: 'MUG-1', is_gift_card: false })).toBe(false);
  });

  it("reads the cards a sale issued with each new card's one-time PIN", () => {
    expect(
      issuedGiftCards({
        sale_id: 's1',
        gift_cards: [
          { card_id: 'c1', card_number: 'GC-1', pin: '4821', amount: 50, balance: 50 },
          { card_id: 'c2', card_number: 'GC-2', amount: 20, balance: 35, reloaded: true },
          { card_id: 'c3', card_number: 'GC-3', amount: 10, balance: 10, pin_withheld: true },
          null,
        ],
      }),
    ).toEqual([
      {
        cardId: 'c1',
        number: 'GC-1',
        amount: 50,
        balance: 50,
        reloaded: false,
        pin: '4821',
        pinWithheld: false,
      },
      {
        cardId: 'c2',
        number: 'GC-2',
        amount: 20,
        balance: 35,
        reloaded: true,
        pin: '',
        pinWithheld: false,
      },
      {
        cardId: 'c3',
        number: 'GC-3',
        amount: 10,
        balance: 10,
        reloaded: false,
        pin: '',
        pinWithheld: true,
      },
    ]);
    expect(issuedGiftCards({ sale_id: 's1' })).toEqual([]);
    expect(issuedGiftCards(null)).toEqual([]);
  });
});
