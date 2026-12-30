import type { ItemUnit } from '@erp/kit/itemUnits';
import { once } from '@/lib/utils/pureMemo';

/**
 * The lines of a stock count: one per product and variant, what the books
 * expect, what was counted, and the difference. The server works the
 * difference out again when the count is finished, as of the time each line
 * was counted.
 */

export type CountType = 'full_count' | 'cycle_count' | 'spot_check';

export const COUNT_TYPES: readonly { value: CountType; label: string; hint: string }[] = [
  {
    value: 'full_count',
    label: 'Full count',
    hint: 'Every line is counted. You decide at the end what happens to lines left blank.',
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

export const lineKey = (productId: string, variantId: string) => `${productId}|${variantId}`;

/** Four decimals, as the server stores quantities. */
function roundQty(value: number): number {
  return Math.round(value * 10_000) / 10_000;
}

/** The mark the viewer's locale writes decimals with (read once: every line parses with it). */
const viewerDecimalMark = once(
  () => new Intl.NumberFormat().formatToParts(1.5).find((p) => p.type === 'decimal')?.value ?? '.',
);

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

export type CountView = '' | 'uncounted' | 'differences' | 'issues';

/** Lines for the view and a name/SKU search (`labelOf` gives the searchable text). */
export function filterCountLines<T extends CountLine>(
  lines: readonly T[],
  entries: Entries,
  view: CountView,
  query: string,
  labelOf: (line: T) => string,
  issues?: ReadonlySet<string>,
): T[] {
  const needle = query.trim().toLowerCase();
  return lines.filter((line) => {
    const value = parseCounted(entries[line.key]);
    if (view === 'uncounted' && value !== undefined) return false;
    if (view === 'issues' && !issues?.has(line.key)) return false;
    if (
      view === 'differences' &&
      (typeof value !== 'number' || variance(line.expected, value) === 0)
    ) {
      return false;
    }
    return !needle || labelOf(line).toLowerCase().includes(needle);
  });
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

/** A shared code is ambiguous even when it identifies two different packs on one line. */
export function codeIndex(
  info: ReadonlyMap<string, Scannable> | undefined,
): Map<string, ScannedLine | null> {
  const map = new Map<string, ScannedLine | null>();
  const index = (code: string, match: ScannedLine) => {
    const normalized = code.trim().toLowerCase();
    if (!normalized) return;
    const existing = map.get(normalized);
    if (existing === undefined) map.set(normalized, match);
    else if (existing?.key !== match.key || existing.pack !== match.pack) map.set(normalized, null);
  };
  for (const [key, item] of info ?? []) {
    for (const pack of item.packs ?? []) {
      if (pack.barcode) index(pack.barcode, { key, pack });
    }
    for (const code of item.codes) index(code, { key, pack: null });
  }
  return map;
}
