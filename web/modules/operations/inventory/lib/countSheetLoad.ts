import { catalogPacks, type ItemUnit } from '@erp/kit/itemUnits';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction } from '@erp-platform/api/client';
import { loadBins } from '@erp/hooks/useBins';
import { countLines, type CountLine } from './countSheet';
import { recordsById } from './stockNames';

const PAGE = 200;
const MAX_PAGES = 25;

interface WarehouseStock {
  readonly items?: readonly Record<string, unknown>[];
  readonly total?: number;
  readonly as_of?: string;
  readonly blind?: boolean;
}

interface CountSheetData {
  readonly lines: readonly CountLine[];
  readonly asOf: string;
  readonly complete: boolean;
  /** The company counts blind and this user cannot approve counts: no book quantities came back. */
  readonly blind: boolean;
}

/** What a count line shows and how a scan finds it. */
export interface LineInfo {
  readonly name: string;
  readonly variant: string;
  readonly sku: string;
  /** Where the warehouse keeps it, when that is set. */
  readonly bin: string;
  readonly codes: readonly string[];
  /** The packs it can be counted in. */
  readonly packs: readonly ItemUnit[];
}

/** Every stocked line of a warehouse, read with the time it was read (`as_of`). */
export async function loadCountSheet(
  warehouseId: string,
  signal: AbortSignal,
): Promise<CountSheetData> {
  const items: Record<string, unknown>[] = [];
  let asOf = '';
  let blind = false;
  let total = 0;
  for (let page = 1; page <= MAX_PAGES; page += 1) {
    const res = await callErpFunction<WarehouseStock>(
      'getWarehouseStock',
      { warehouse_id: warehouseId, page, size: PAGE },
      signal,
    );
    if (page === 1) {
      asOf = str(res.as_of);
      blind = res.blind === true;
    }
    const batch = res.items ?? [];
    items.push(...batch);
    total = Math.max(total, res.total ?? 0);
    if (batch.length < PAGE || items.length >= total) break;
  }
  return { lines: countLines(items), asOf, complete: items.length >= total, blind };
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
      packs: catalogPacks(p, v),
    });
  }
  return out;
}
