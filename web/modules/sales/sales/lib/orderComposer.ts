import { packValues, unitsIn, type ItemUnit } from '@erp/kit/itemUnits';
import { nextKey } from './priceListItems';

export interface LineDraft {
  readonly id: string;
  readonly productId: string;
  readonly variantId: string;
  /** The catalog name of the picked product (an invoice line's fallback description). */
  readonly productName: string;
  readonly description: string;
  /** In `unit` when the line is in packs, else in the product's own unit. */
  readonly quantity: number;
  readonly unit: ItemUnit | null;
  /** For one of what `quantity` counts. */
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
  unit: null,
  unitPrice: 0,
  manualPrice: false,
});

export const lineAmount = (line: LineDraft) =>
  (Number(line.quantity) || 0) * (Number(line.unitPrice) || 0);

/** How much of the product's own unit the line comes to, which is what prices break on. */
export const lineUnits = (line: LineDraft) =>
  line.unit ? unitsIn(line.quantity, line.unit.units) : line.quantity;

/** The quantity and price a line saves: a pack's price stays the price of the pack. */
export const linePricing = (line: LineDraft): Record<string, unknown> => ({
  ...packValues(line.quantity, line.unit),
  [line.unit ? 'pack_price' : 'unit_price']: line.unitPrice,
});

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
    lines.map((l) => [
      l.productId,
      l.variantId,
      l.description.trim(),
      l.quantity,
      l.unit?.name,
      l.unitPrice,
    ]),
  ]);
}
