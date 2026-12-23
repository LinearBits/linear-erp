import type { ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { recordsById } from './stockNames';

/** One recorded count line, named and costed for review. */
export interface ReviewLine {
  readonly id: string;
  readonly name: string;
  readonly variant: string;
  readonly sku: string;
  /** Null while it is counted, and on a blind count shown to someone who cannot approve it. */
  readonly expected: number | null;
  /** Null when nobody counted the line: its stock stays as it is. */
  readonly counted: number | null;
  readonly variance: number | null;
  readonly cost: number;
  /** Found by a counter where the books had none. */
  readonly added: boolean;
  /** Which serial numbers or batches make the difference, in words. */
  readonly units: readonly string[];
}

interface UnitDifference {
  readonly serials_missing?: readonly string[];
  readonly serials_found?: readonly string[];
  readonly batches?: readonly { readonly batch_number: string; readonly quantity: number }[];
}

/** The serial numbers and batches behind a difference, in words. */
export function unitWords(value: unknown): string[] {
  if (!value || typeof value !== 'object') return [];
  const { serials_missing = [], serials_found = [], batches = [] } = value as UnitDifference;
  return [
    ...(serials_missing.length > 0 ? [`Missing: ${serials_missing.join(', ')}`] : []),
    ...(serials_found.length > 0 ? [`Found: ${serials_found.join(', ')}`] : []),
    ...batches.map(
      (b) =>
        `Batch ${b.batch_number}: ${b.quantity > 0 ? '+' : '−'}${formatQuantity(Math.abs(b.quantity))}`,
    ),
  ];
}

/** How much a line's difference matters: its size, weighted by cost when known. */
export function weightOf(line: ReviewLine): number {
  return Math.abs(line.variance ?? 0) * (line.cost || 1);
}

/** Units found over and short of the books, and the net difference at cost. */
export function varianceTotals(lines: readonly ReviewLine[]): {
  readonly over: number;
  readonly short: number;
  readonly value: number;
} {
  let over = 0;
  let short = 0;
  let value = 0;
  for (const line of lines) {
    const v = line.variance ?? 0;
    if (v > 0) over += v;
    else short -= v;
    value += v * line.cost;
  }
  return { over, short, value };
}

/**
 * A count item with its product and variant: the variant's name loses the
 * product prefix it repeats, its SKU and cost win over the product's, and a
 * line without expected quantity or variance is a blind one, or not compared
 * with the books yet.
 */
export function toReviewLine(
  row: ErpRecord,
  product: ErpRecord | undefined,
  variant: ErpRecord | undefined,
): ReviewLine {
  const name = str(product?.['name']) || 'Product unavailable';
  const variantName = str(variant?.['name']);
  const hidden = row['expected_quantity'] == null && row['variance'] == null;
  return {
    id: String(row.id),
    name,
    variant: variantName.startsWith(`${name} - `)
      ? variantName.slice(name.length + 3)
      : variantName,
    sku: str(variant?.['sku']) || str(product?.['sku']),
    expected: hidden ? null : num(row['expected_quantity']),
    counted: row['counted_quantity'] == null ? null : num(row['counted_quantity']),
    variance: hidden ? null : num(row['variance']),
    cost: num(variant?.['cost_price']) || num(product?.['cost_price']),
    added: row['added'] === true,
    units: unitWords(row['differences']),
  };
}

/** The most pages of 1,000 lines read, against an answer that never ends. */
const MAX_PAGES = 100;

/**
 * Every line of a count with its product and variant names and costs, so the
 * review's totals cover what approval posts.
 */
export async function loadReviewLines(countId: string, signal: AbortSignal): Promise<ReviewLine[]> {
  const rows: ErpRecord[] = [];
  for (let page = 1; page <= MAX_PAGES; page += 1) {
    const res = await listEntities('StockCountItem', {
      page,
      size: 1000,
      filter: { stock_count_id: countId },
      fields: [
        'id',
        'product_id',
        'product_variant_id',
        'expected_quantity',
        'counted_quantity',
        'variance',
        'differences',
        'added',
      ],
      signal,
    });
    rows.push(...res.items);
    if (!res.hasMore || res.items.length === 0) break;
  }
  const [products, variants] = await Promise.all([
    recordsById(
      'Product',
      rows.map((r) => str(r['product_id'])),
      ['id', 'name', 'sku', 'cost_price'],
      signal,
    ),
    recordsById(
      'ProductVariant',
      rows.map((r) => str(r['product_variant_id'])),
      ['id', 'name', 'sku', 'cost_price'],
      signal,
    ),
  ]);
  return rows.map((r) =>
    toReviewLine(r, products.get(str(r['product_id'])), variants.get(str(r['product_variant_id']))),
  );
}
