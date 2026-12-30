import type { ErpRecord } from '@erp/kit/entity';
import { packsOfLine, packValues } from '@erp/kit/itemUnits';
import { num } from '@erp/kit/supplyStock';

/** A purchase order line's figures as typed: a line ordered in packs counts and prices those. */
export type LineDraft = Readonly<Record<'quantity' | 'price' | 'discount', string>>;

export const validDraftQuantity = (quantity: string) => {
  const value = Number(quantity);
  return value >= 0.0001 && value < 1e10 && value === Number(value.toFixed(4));
};

export const draftOf = (line: ErpRecord): LineDraft => {
  const packs = packsOfLine(line);
  return {
    quantity: String(packs?.count ?? num(line['quantity'])),
    price: String(packs?.price ?? num(line['unit_price'])),
    discount: String(num(line['discount_amount'])),
  };
};

/** The line's new figures, or null while one of them is not a valid amount. */
export function parseDraft(d: LineDraft) {
  const quantity = Number(d.quantity);
  const price = Number(d.price);
  const discount_amount = d.discount.trim() ? Number(d.discount) : 0;
  const valid =
    d.quantity.trim() !== '' &&
    d.price.trim() !== '' &&
    [quantity, price, discount_amount].every(Number.isFinite) &&
    quantity > 0 &&
    price >= 0 &&
    discount_amount >= 0;
  return valid ? { quantity, price, discount_amount } : null;
}

/** The change a saved line's new figures send, in the packs it was ordered in. */
export function lineValues(
  line: ErpRecord,
  next: NonNullable<ReturnType<typeof parseDraft>>,
): Record<string, unknown> {
  const packs = packsOfLine(line);
  return {
    ...packValues(next.quantity, packs?.unit ?? null),
    [packs ? 'pack_price' : 'unit_price']: next.price,
    discount_amount: next.discount_amount,
  };
}

export const isChanged = (line: ErpRecord, d: LineDraft) =>
  JSON.stringify(parseDraft(d)) !== JSON.stringify(parseDraft(draftOf(line)));
