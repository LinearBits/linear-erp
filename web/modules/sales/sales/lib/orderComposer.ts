import { nextKey } from './priceListItems';

export interface LineDraft {
  readonly id: string;
  readonly productId: string;
  readonly variantId: string;
  /** The catalog name of the picked product (an invoice line's fallback description). */
  readonly productName: string;
  readonly description: string;
  readonly quantity: number;
  readonly unitPrice: number;
  /** The price was typed: a new quote (customer, quantity, variant) no longer replaces it. */
  readonly manualPrice: boolean;
}

export const newLine = (): LineDraft => ({
  id: nextKey('line'),
  productId: '',
  variantId: '',
  productName: '',
  description: '',
  quantity: 1,
  unitPrice: 0,
  manualPrice: false,
});

export const lineAmount = (line: LineDraft) =>
  (Number(line.quantity) || 0) * (Number(line.unitPrice) || 0);

/** What a draft holds that a save would keep; a fresh form reads the same as a saved one. */
export function draftSignature(
  customerId: string,
  discount: string,
  notes: string,
  lines: readonly LineDraft[],
): string {
  return JSON.stringify([
    customerId,
    Number(discount) || 0,
    notes.trim(),
    lines.map((l) => [l.productId, l.variantId, l.description.trim(), l.quantity, l.unitPrice]),
  ]);
}
