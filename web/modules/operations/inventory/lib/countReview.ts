import type { ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { matchTerms } from '@erp/kit/termSearch';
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

export function hasDifference(line: ReviewLine): boolean {
  return line.counted !== null && ((line.variance ?? 0) !== 0 || line.units.length > 0);
}

export const VIEWS = [
  { value: '', label: 'All lines' },
  { value: 'differences', label: 'Differences' },
  { value: 'short', label: 'Missing' },
  { value: 'over', label: 'Surplus' },
  { value: 'units', label: 'Serials or batches' },
  { value: 'uncounted', label: 'Not counted' },
] as const;
export type View = (typeof VIEWS)[number]['value'];
const SORT_KEYS = {
  name: (r: ReviewLine) => `${r.name} ${r.variant}`,
  expected: (r: ReviewLine) => r.expected,
  counted: (r: ReviewLine) => r.counted,
  variance: (r: ReviewLine) => r.variance,
  value: (r: ReviewLine) => (r.variance === null ? null : r.variance * r.cost),
};

export function reviewRows(
  rows: readonly ReviewLine[],
  view: View,
  query: string,
  sort: string | undefined,
  blind: boolean,
) {
  const matches = matchTerms(query);
  const filtered = rows.filter((row) => {
    if (view === 'uncounted' && row.counted !== null) return false;
    if (!matches(row.name, row.variant, row.sku, ...(blind ? [] : row.units))) return false;
    if (blind) return true;
    if (view === 'differences') return hasDifference(row);
    if (view === 'short') return row.variance !== null && row.variance < 0;
    if (view === 'over') return row.variance !== null && row.variance > 0;
    if (view === 'units') return row.units.length > 0;
    return true;
  });
  const visible = blind
    ? filtered.map((row) => ({
        ...row,
        expected: null,
        variance: null,
        units: [],
        cost: 0,
        added: false,
      }))
    : filtered.sort((a, b) => weightOf(b) - weightOf(a));
  return sortRowsBy(visible, sort, SORT_KEYS);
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
  const counted = row['counted_quantity'] == null ? null : num(row['counted_quantity']);
  const variantCost = variant?.['cost_price'];
  return {
    id: String(row.id),
    name,
    variant: variantName.startsWith(`${name} - `)
      ? variantName.slice(name.length + 3)
      : variantName,
    sku: str(variant?.['sku']) || str(product?.['sku']),
    expected: row['expected_quantity'] == null ? null : num(row['expected_quantity']),
    counted,
    variance: counted === null || row['variance'] == null ? null : num(row['variance']),
    cost:
      variantCost == null || variantCost === '' ? num(product?.['cost_price']) : num(variantCost),
    added: row['added'] === true,
    units: counted === null ? [] : unitWords(row['differences']),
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
    if (!res.hasMore && rows.length >= res.total) break;
    if (res.items.length === 0 || page === MAX_PAGES)
      throw new Error('The count is incomplete. Reload the lines before reviewing it.');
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
