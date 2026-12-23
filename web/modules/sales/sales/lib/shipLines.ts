import type { ErpRecord } from '@erp/kit/entity';
import type { LinePicks } from '@erp/kit/trackingPicks';
import { documentLines, num, rawItems, text } from './documents';

/** A document line whose goods ship: the units it names when its product is tracked. */
export interface ShipLine {
  readonly index: number;
  readonly name: string;
  readonly productId: string;
  readonly variantId: string;
  /** The line's own warehouse, else the document's. */
  readonly warehouseId?: string;
  readonly quantity: number;
  /** What the stored line already names. */
  readonly picks?: LinePicks;
}

/** An order's or a draft invoice's product lines, with the serial numbers and batches they name so far. */
export function shipLines(invoice: ErpRecord): readonly ShipLine[] {
  const names = documentLines(invoice).map((line) => line.name);
  return rawItems(invoice['items']).flatMap((raw, index) => {
    const item = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
    const productId = text(item['product_id']);
    if (!productId) return [];
    const serials = Array.isArray(item['serial_numbers']) ? item['serial_numbers'] : [];
    const batches = Array.isArray(item['batches']) ? (item['batches'] as unknown[]) : [];
    return [
      {
        index,
        name: names[index] ?? `Line ${index + 1}`,
        productId,
        variantId: text(item['product_variant_id']) || text(item['variant_id']),
        warehouseId: text(item['warehouse_id']),
        quantity: num(item['quantity'] ?? item['qty']),
        picks: {
          serials: serials.length ? serials.map(String) : null,
          batches: batches.length
            ? Object.fromEntries(
                batches.map((b) => {
                  const batch = (b ?? {}) as Record<string, unknown>;
                  return [text(batch['batch_number']), String(num(batch['quantity']))];
                }),
              )
            : null,
        },
      },
    ];
  });
}

/**
 * A draft invoice's lines with only what issuing it takes out of stock:
 * `delivered` is what its order's deliveries sent and no invoice billed yet,
 * by order line. Lines of one order line share it, the first line first.
 */
export function linesToShip(
  invoice: ErpRecord,
  delivered: ReadonlyMap<number, number> = new Map(),
): readonly ShipLine[] {
  const left = new Map(delivered);
  const items = rawItems(invoice['items']) as readonly Record<string, unknown>[];
  return shipLines(invoice).map((line) => {
    const orderLine = Number(items[line.index]?.['sales_order_line'] ?? -1);
    const covered = Math.min(left.get(orderLine) ?? 0, line.quantity);
    if (covered <= 0) return line;
    left.set(orderLine, (left.get(orderLine) ?? 0) - covered);
    return { ...line, quantity: Math.round((line.quantity - covered) * 1e4) / 1e4 };
  });
}
