import type { ErpRecord } from '@erp/kit/entity';
import { num } from '@erp/kit/supplyStock';

/** A purchase order line's figures as typed. */
export type LineDraft = Readonly<Record<'quantity' | 'price' | 'discount', string>>;

export const draftOf = (line: ErpRecord): LineDraft => ({
  quantity: String(num(line['quantity'])),
  price: String(num(line['unit_price'])),
  discount: String(num(line['discount_amount'])),
});

/** The line's new figures, or null while one of them is not a valid amount. */
export function parseDraft(d: LineDraft) {
  const quantity = Number(d.quantity);
  const unit_price = Number(d.price);
  const discount_amount = d.discount.trim() ? Number(d.discount) : 0;
  const valid =
    d.quantity.trim() !== '' &&
    d.price.trim() !== '' &&
    [quantity, unit_price, discount_amount].every(Number.isFinite) &&
    quantity > 0 &&
    unit_price >= 0 &&
    discount_amount >= 0;
  return valid ? { quantity, unit_price, discount_amount } : null;
}

export const isChanged = (line: ErpRecord, d: LineDraft) =>
  JSON.stringify(parseDraft(d)) !== JSON.stringify(parseDraft(draftOf(line)));
