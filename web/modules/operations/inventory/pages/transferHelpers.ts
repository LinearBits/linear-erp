import type { ErpRecord } from '@erp/kit/entity';
import type { TransferDraft } from '@erp/kit/transferDraft';
import { availableQuantity } from '../lib/stockInsights';
import { text } from './tracking';
import type { TransferLine } from './TransferLineRow';

export const blankTransferLine = (key: number): TransferLine => ({
  key,
  stockId: '',
  quantity: '',
  serials: [],
  batch: '',
});

export const FIRST_TRANSFER_LINE: readonly TransferLine[] = [blankTransferLine(0)];

/** The items another page asked to move, as lines from what the warehouse has; and how many it lacks. */
export function transferLinesAskedFor(
  asked: TransferDraft['items'],
  stockRows: readonly ErpRecord[],
): { readonly lines: readonly TransferLine[]; readonly missing: number; readonly reduced: number } {
  let reduced = 0;
  const lines = asked.flatMap(({ productId, variantId, quantity }, key) => {
    const row = stockRows.find(
      (r) => text(r, 'product_id') === productId && text(r, 'product_variant_id') === variantId,
    );
    if (!row) return [];
    const available = availableQuantity(row);
    if (quantity > available) reduced++;
    return [
      {
        ...blankTransferLine(key),
        stockId: String(row.id),
        quantity: String(Math.min(quantity, available)),
      },
    ];
  });
  return { lines, missing: asked.length - lines.length, reduced };
}
