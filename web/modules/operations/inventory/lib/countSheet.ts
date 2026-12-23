import type { ItemUnit } from '@erp/kit/itemUnits';
import { num, str } from '@erp/kit/supplyStock';

/**
 * The stock count sheet: one line per product and variant a warehouse holds,
 * what the books expect, what was counted, and the difference. The server
 * (`createStockCount`) re-reads the expected quantity as of the sheet's
 * snapshot, so the variance shown here is what approval posts.
 */

export type CountType = 'full_count' | 'cycle_count' | 'spot_check';

export const COUNT_TYPES: readonly { value: CountType; label: string; hint: string }[] = [
  {
    value: 'full_count',
    label: 'Full count',
    hint: 'Every line is counted; an item not found is counted as 0.',
  },
  {
    value: 'cycle_count',
    label: 'Cycle count',
    hint: 'Count some lines; the ones left blank keep their stock.',
  },
  {
    value: 'spot_check',
    label: 'Spot check',
    hint: 'Check a few items; blank lines are left alone.',
  },
];

export function isCountType(value: unknown): value is CountType {
  return COUNT_TYPES.some((t) => t.value === value);
}

export interface CountLine {
  /** `product|variant`. */
  readonly key: string;
  readonly productId: string;
  readonly variantId: string;
  readonly expected: number;
  readonly unit: string;
}

const lineKey = (productId: string, variantId: string) => `${productId}|${variantId}`;

/**
 * `getWarehouseStock` items as count lines, one per product and variant
 * (rows for the same pair are summed), in the order given.
 */
export function countLines(items: readonly Record<string, unknown>[]): CountLine[] {
  const out = new Map<string, CountLine>();
  for (const item of items) {
    const productId = str(item['product_id']);
    if (!productId) continue;
    const variantId = str(item['variant_id']) || str(item['product_variant_id']);
    const key = lineKey(productId, variantId);
    const current = out.get(key);
    out.set(key, {
      key,
      productId,
      variantId,
      expected: roundQty((current?.expected ?? 0) + num(item['quantity_on_hand'])),
      unit: current?.unit || str(item['uom']),
    });
  }
  return [...out.values()];
}

/** Four decimals, as the server stores quantities. */
function roundQty(value: number): number {
  return Math.round(value * 10_000) / 10_000;
}

let viewerMark: string | undefined;

/** The mark the viewer's locale writes decimals with (read once: every line parses with it). */
function viewerDecimalMark(): string {
  viewerMark ??=
    new Intl.NumberFormat().formatToParts(1.5).find((p) => p.type === 'decimal')?.value ?? '.';
  return viewerMark;
}

/**
 * A typed count: `undefined` when blank, `null` when it is not a quantity
 * (negative, not a number, more than four decimals). A comma is a decimal
 * mark ("2,5"), except where the viewer's locale groups thousands with it:
 * there "1,000" is a thousand, not one.
 */
export function parseCounted(
  raw: string | undefined,
  decimal: string = viewerDecimalMark(),
): number | null | undefined {
  const typed = (raw ?? '').trim();
  const grouped = decimal !== ',' && /^[1-9]\d{0,2}(,\d{3})+(\.\d+)?$/.test(typed);
  const text = grouped ? typed.replace(/,/g, '') : typed.replace(',', '.');
  if (text === '') return undefined;
  if (!/^\d+(\.\d{1,4})?$/.test(text)) return null;
  const n = Number(text);
  return Number.isFinite(n) ? n : null;
}

export function variance(expected: number, counted: number): number {
  return roundQty(counted - expected);
}

export type Entries = Readonly<Record<string, string>>;

/**
 * Whether a count can equal the books: not when they hold the line below
 * zero, which no shelf does and the server refuses as a count.
 */
export function canMatchBooks(line: CountLine): boolean {
  return line.expected >= 0;
}

/**
 * Every blank line filled with what the books expect. Lines the books hold
 * below zero stay blank (`left` counts them): they have to be counted.
 */
export function fillBlankCounts(
  lines: readonly CountLine[],
  entries: Entries,
): { readonly entries: Entries; readonly left: number } {
  const next: Record<string, string> = { ...entries };
  let left = 0;
  for (const line of lines) {
    if (parseCounted(next[line.key]) !== undefined) continue;
    if (canMatchBooks(line)) next[line.key] = String(line.expected);
    else left += 1;
  }
  return { entries: next, left };
}

export interface CountSummary {
  readonly lines: number;
  readonly counted: number;
  readonly invalid: number;
  /** Counted lines whose count differs from what was expected. */
  readonly differences: number;
  readonly unitsOver: number;
  readonly unitsShort: number;
}

export function summarizeCount(lines: readonly CountLine[], entries: Entries): CountSummary {
  let counted = 0;
  let invalid = 0;
  let differences = 0;
  let unitsOver = 0;
  let unitsShort = 0;
  for (const line of lines) {
    const value = parseCounted(entries[line.key]);
    if (value === undefined) continue;
    if (value === null) {
      invalid += 1;
      continue;
    }
    counted += 1;
    const diff = variance(line.expected, value);
    if (diff !== 0) differences += 1;
    if (diff > 0) unitsOver += diff;
    else unitsShort -= diff;
  }
  return {
    lines: lines.length,
    counted,
    invalid,
    differences,
    unitsOver: roundQty(unitsOver),
    unitsShort: roundQty(unitsShort),
  };
}

export type CountView = '' | 'uncounted' | 'differences';

/** Lines for the view and a name/SKU search (`labelOf` gives the searchable text). */
export function filterCountLines(
  lines: readonly CountLine[],
  entries: Entries,
  view: CountView,
  query: string,
  labelOf: (line: CountLine) => string,
): CountLine[] {
  const needle = query.trim().toLowerCase();
  return lines.filter((line) => {
    const value = parseCounted(entries[line.key]);
    if (view === 'uncounted' && value !== undefined) return false;
    if (view === 'differences' && (typeof value !== 'number' || value === line.expected)) {
      return false;
    }
    return !needle || labelOf(line).toLowerCase().includes(needle);
  });
}

export interface CountItem {
  readonly product_id: string;
  readonly product_variant_id?: string;
  readonly counted_quantity: number;
  /** When the line was entered: the server expects the stock the books held then. */
  readonly counted_at?: string;
  /** What of it was counted in packs, and the pieces outside them. */
  readonly unit_of_measure?: string;
  readonly pack_quantity?: number;
  readonly loose_quantity?: number;
}

/**
 * The lines `createStockCount` takes. A full count needs every line counted;
 * a cycle count or spot check sends only the lines filled in, at least one.
 * An error names the first line at fault (`key`) so the sheet can focus it.
 */
export function buildCountItems(
  lines: readonly CountLine[],
  entries: Entries,
  type: CountType,
  countedAt: Readonly<Record<string, string>> = {},
  packsOf: (key: string) => Partial<CountItem> = () => ({}),
): { readonly items: CountItem[] } | { readonly error: string; readonly key?: string } {
  const items: CountItem[] = [];
  for (const line of lines) {
    const value = parseCounted(entries[line.key]);
    if (value === null) {
      return { error: 'A count must be zero or more, with at most 4 decimals.', key: line.key };
    }
    if (value === undefined) {
      if (type === 'full_count') {
        return {
          error: 'A full count counts every line: enter 0 for what is not on the shelf.',
          key: line.key,
        };
      }
      continue;
    }
    items.push({
      product_id: line.productId,
      ...(line.variantId ? { product_variant_id: line.variantId } : {}),
      counted_quantity: value,
      ...packsOf(line.key),
      ...(countedAt[line.key] ? { counted_at: countedAt[line.key] } : {}),
    });
  }
  if (items.length === 0) return { error: 'Count at least one line.' };
  return { items };
}

interface Scannable {
  readonly codes: readonly string[];
  readonly packs?: readonly ItemUnit[] | undefined;
}

/** What a scan code finds: a line, and the pack of it the code is printed on. */
export interface ScannedLine {
  readonly key: string;
  readonly pack: ItemUnit | null;
}

/** Each scan code (lower-cased) to the line it finds; a code two lines share finds the later one. */
export function codeIndex(
  info: ReadonlyMap<string, Scannable> | undefined,
): Map<string, ScannedLine> {
  const map = new Map<string, ScannedLine>();
  for (const [key, item] of info ?? []) {
    for (const pack of item.packs ?? []) {
      if (pack.barcode) map.set(pack.barcode.toLowerCase(), { key, pack });
    }
    for (const code of item.codes) map.set(code.toLowerCase(), { key, pack: null });
  }
  return map;
}
