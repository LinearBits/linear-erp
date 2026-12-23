import { catalogPacks, type ItemUnit } from '@erp/kit/itemUnits';
import { str } from '@erp/kit/supplyStock';
import { loadBins } from '@erp/hooks/useBins';
import type { CountLine } from './countSheet';
import { recordsById } from './stockNames';

/** What a count line shows and how a scan finds it. */
export interface LineInfo {
  readonly name: string;
  readonly variant: string;
  readonly sku: string;
  /** Where the warehouse keeps it, when that is set. */
  readonly bin: string;
  readonly codes: readonly string[];
  /** The unit it is stocked in. */
  readonly unit: string;
  /** The packs it can be counted in. */
  readonly packs: readonly ItemUnit[];
}

/** Names, SKUs, scan codes and bins of the lines' products and variants. */
export async function loadLineInfo(
  warehouseId: string,
  lines: readonly CountLine[],
  signal: AbortSignal,
): Promise<Map<string, LineInfo>> {
  const [products, variants, binOf] = await Promise.all([
    recordsById(
      'Product',
      lines.map((l) => l.productId),
      ['id', 'name', 'sku', 'barcode', 'unit_of_measure', 'packaging'],
      signal,
    ),
    recordsById(
      'ProductVariant',
      lines.map((l) => l.variantId),
      ['id', 'name', 'sku', 'barcode', 'packaging', 'additional_packages'],
      signal,
    ),
    // Only a help in finding the shelf: the count goes on without it.
    loadBins(
      warehouseId,
      lines.map((l) => l.productId),
      signal,
    ).catch(() => () => ''),
  ]);
  const out = new Map<string, LineInfo>();
  for (const line of lines) {
    const p = products.get(line.productId);
    const v = line.variantId ? variants.get(line.variantId) : undefined;
    const name = str(p?.['name']) || 'Product unavailable';
    const variantName = str(v?.['name']);
    out.set(line.key, {
      name,
      variant: variantName.startsWith(`${name} - `)
        ? variantName.slice(name.length + 3)
        : variantName,
      sku: str(v?.['sku']) || str(p?.['sku']),
      bin: binOf(line.productId, line.variantId),
      codes: (v
        ? [str(v['barcode']), str(v['sku'])]
        : [str(p?.['barcode']), str(p?.['sku'])]
      ).filter(Boolean),
      unit: str(p?.['unit_of_measure']),
      packs: catalogPacks(p, v),
    });
  }
  return out;
}
