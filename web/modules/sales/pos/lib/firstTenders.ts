import { roundMoney } from './checkout';
import type { TenderEntry } from './tender';

export const EXCHANGE_ENTRY = 'exchange';
export const PREPAID_ENTRY = 'prepaid';

export const PREPAID_NEEDS_SERVER =
  'This order was paid online. The sale that takes that payment needs a connection: complete it once the till is back online.';

/**
 * The payments a sale starts with. What the guest of an online order paid on
 * the ordering page is taken first and in full: the server refuses any other
 * amount. Goods brought back then pay for the new ones, so the shopper is never
 * asked for that money again.
 */
export function firstTenders(
  total: number,
  prepaid: number,
  exchangeCredit:
    | { readonly amount: number; readonly returnId: string; readonly originalSaleId: string }
    | null
    | undefined,
  decimals: number,
): readonly TenderEntry[] {
  const taken = roundMoney(Math.min(total, Math.max(0, prepaid)), decimals);
  const first: readonly TenderEntry[] =
    taken > 0
      ? [{ id: PREPAID_ENTRY, method: 'prepaid_order', amount: taken, balance: prepaid }]
      : [];
  const covered = exchangeCredit
    ? roundMoney(Math.min(total - taken, exchangeCredit.amount), decimals)
    : 0;
  return exchangeCredit && covered > 0
    ? [
        ...first,
        {
          id: EXCHANGE_ENTRY,
          method: 'exchange_credit',
          amount: covered,
          balance: exchangeCredit.amount,
          returnId: exchangeCredit.returnId,
          originalSaleId: exchangeCredit.originalSaleId,
        },
      ]
    : first;
}

/** What the payment sheet asks for: the sale, less what its guest paid online. */
export function takeTitle(
  due: number,
  prepaid: number,
  decimals: number,
  money: (n: number) => string,
): string {
  if (prepaid <= 0) return `Take ${money(due)}`;
  return due > prepaid ? `Take ${money(roundMoney(due - prepaid, decimals))}` : 'Complete the sale';
}
