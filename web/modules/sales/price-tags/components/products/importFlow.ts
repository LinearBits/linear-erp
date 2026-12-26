import { countLabel as plural } from '@/lib/utils/plural';
import type { Product } from '../../lib/types';
import {
  PRODUCT_FIELDS,
  type ColumnMapping,
  type ImportResult,
  type ProductField,
  type RowIssue,
} from '../../lib/csvImport';

const MAX_CSV_BYTES = 10 * 1024 * 1024;

export type ImportStep = 'input' | 'mapping' | 'preview';

/** What ⌘↵ does on each import step; null while the step can't move on. */
export function importShortcutAction(
  step: ImportStep,
  state: { hasText: boolean; nameMapped: boolean; importCount: number },
): 'continue' | 'review' | 'import' | null {
  if (step === 'input') return state.hasText ? 'continue' : null;
  if (step === 'mapping') return state.nameMapped ? 'review' : null;
  return state.importCount > 0 ? 'import' : null;
}

export type ImportFocusTarget = 'choose' | 'paste' | 'firstColumn' | 'dialog';

/**
 * The control a step hands focus to when the one that had it goes away:
 * pasted rows keep the paste box (so does a file still being read, while its
 * button is disabled), otherwise Choose file; the first column's mapping;
 * and the dialog itself on review, where Enter must not import by accident.
 */
export function importFocusTarget(
  step: ImportStep,
  input: { reading: boolean; pasted: boolean },
): ImportFocusTarget {
  if (step === 'input') {
    return input.reading || input.pasted ? 'paste' : 'choose';
  }
  return step === 'mapping' ? 'firstColumn' : 'dialog';
}

interface Focusable {
  focus(options?: FocusOptions): void;
}

/**
 * Brings focus back into a dialog after the control that had it unmounted or
 * was disabled, so the dialog's own keys (⌘↵, Tab) keep working. Focus that
 * is still inside is left alone. Returns whether focus moved.
 */
export function keepFocusInside(
  dialog: Focusable & { contains(node: Node | null): boolean },
  active: Element | null,
  target: Focusable | null,
): boolean {
  if (active !== null && dialog.contains(active)) return false;
  (target ?? dialog).focus({ preventScroll: true });
  return true;
}

const CSV_EXTENSIONS = /\.(csv|tsv|txt)$/i;
const XLSX_EXTENSION = /\.xlsx$/i;
const JSON_EXTENSION = /\.json$/i;
const LEGACY_SHEET = /\.(xls|xlsm|xlsb|ods|numbers)$/i;

const XLSX_FILE_TYPE = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

/** The three shapes a price list arrives in; the steps after loading are shared. */
export type PriceListKind = 'csv' | 'xlsx' | 'json';

export const PRICE_LIST_ACCEPT = '.csv,.tsv,.txt,.xlsx,.json';

export const PRICE_LIST_KIND_NAMES: Record<PriceListKind, string> = {
  csv: 'CSV',
  xlsx: 'Excel workbook',
  json: 'JSON',
};

/** What a chosen file will be read as, or null when it is none of them. */
export function priceListKind(file: { name: string; type: string }): PriceListKind | null {
  if (XLSX_EXTENSION.test(file.name) || file.type === XLSX_FILE_TYPE) return 'xlsx';
  if (JSON_EXTENSION.test(file.name) || file.type.includes('json')) return 'json';
  const textType =
    file.type === '' || file.type.startsWith('text/') || file.type === 'application/vnd.ms-excel';
  return CSV_EXTENSIONS.test(file.name) && textType ? 'csv' : null;
}

/**
 * Why a chosen file can't be imported, or null when it can. The message names
 * what to do about it, because "unsupported file" helps nobody.
 */
export function importFileProblem(file: {
  name: string;
  type: string;
  size: number;
}): string | null {
  if (priceListKind(file) === null) {
    if (LEGACY_SHEET.test(file.name)) {
      return `“${file.name}” isn’t a format PriceTag reads. Open it and save a copy as Excel Workbook (.xlsx) or CSV, then try again.`;
    }
    return `“${file.name}” isn’t a price list. Choose a CSV, an Excel .xlsx workbook or a JSON file.`;
  }
  if (file.size === 0) return `“${file.name}” is empty.`;
  if (file.size > MAX_CSV_BYTES) {
    return 'That file is over 10 MB — split it into smaller price lists.';
  }
  return null;
}

/**
 * The price list a drop of several files loads: the first one the import can
 * read (else the first, so its problem is explained), and the rest.
 */
export function pickDroppedPriceList<T extends { name: string; type: string; size: number }>(
  files: readonly T[],
): { file: T | null; skipped: T[] } {
  const file = files.find((candidate) => importFileProblem(candidate) === null) ?? files[0] ?? null;
  return { file, skipped: files.filter((candidate) => candidate !== file) };
}

/**
 * Why the other dropped files didn't load, or null when one was dropped.
 * Only price lists the import can read are worth importing next.
 */
export function skippedFilesNote(
  skipped: ReadonlyArray<{ name: string; type: string; size: number }>,
): string | null {
  if (skipped.length === 0) return null;
  const one = skipped.length === 1;
  const which = one
    ? `“${skipped[0]!.name}” wasn’t loaded`
    : `${skipped.length} other files weren’t loaded`;
  const next = skipped.every((file) => importFileProblem(file) === null)
    ? ` — import ${one ? 'it' : 'them'} next`
    : '';
  return `One price list imports at a time, so ${which}${next}.`;
}

export { plural };
export { formatBytes } from '../../lib/fileSize';

/** Rows below the header line, ignoring blank lines; a quick estimate for the
 * paste box, not a parse. */
export function estimateDataRows(text: string): number {
  const lines = text.split(/\r?\n/).filter((line) => line.trim() !== '');
  return Math.max(0, lines.length - 1);
}

export function columnLetter(index: number): string {
  let label = '';
  let value = index;
  do {
    label = String.fromCharCode(65 + (value % 26)) + label;
    value = Math.floor(value / 26) - 1;
  } while (value >= 0);
  return label;
}

export function columnSamples(rows: readonly string[][], column: number, limit = 3): string[] {
  const samples: string[] = [];
  for (const row of rows) {
    const value = (row[column] ?? '').trim();
    if (value !== '' && !samples.includes(value)) samples.push(value);
    if (samples.length >= limit) break;
  }
  return samples;
}

export function mappedFieldCount(mapping: ColumnMapping): number {
  return Object.values(mapping).filter((value) => value !== undefined).length;
}

export interface IssueGroup {
  field: ProductField;
  label: string;
  count: number;
  issues: RowIssue[];
}

/** Row 0 issues describe the whole file and are returned separately. */
export function groupIssues(issues: readonly RowIssue[]): {
  fileIssues: RowIssue[];
  groups: IssueGroup[];
} {
  const fileIssues = issues.filter((issue) => issue.row === 0);
  const byField = new Map<ProductField, RowIssue[]>();
  for (const issue of issues) {
    if (issue.row === 0) continue;
    const list = byField.get(issue.field) ?? [];
    list.push(issue);
    byField.set(issue.field, list);
  }
  const groups = [...byField.entries()]
    .map(([field, list]) => ({
      field,
      label: PRODUCT_FIELDS.find((definition) => definition.id === field)?.label ?? field,
      count: list.length,
      issues: list,
    }))
    .sort((a, b) => b.count - a.count);
  return { fileIssues, groups };
}

export interface ProductMatch {
  /** What to upsert: a row that updates a product carries that product's id. */
  products: Product[];
  updated: number;
  added: number;
}

export function importSummary(match: Pick<ProductMatch, 'updated' | 'added'>): string {
  return `${plural(match.updated, 'product')} updated · ${plural(match.added, 'product')} added`;
}

/** The result line shown once an import lands, with its Undo. */
export function importNotice(match: Pick<ProductMatch, 'updated' | 'added'>): string {
  const total = plural(match.updated + match.added, 'product');
  if (match.updated === 0) return `Imported ${total}.`;
  if (match.added === 0) return `Updated ${total}.`;
  return `Imported ${total}: ${match.updated} updated, ${match.added} added.`;
}

type DealField = 'multiBuyQty' | 'multiBuyPrice' | 'multiBuyLabel';

const DEAL_FIELDS: readonly ProductField[] = ['multiBuyQty', 'multiBuyPrice', 'multiBuyLabel'];

/** Barcode first; the SKU identifies only a row that has no barcode. */
function matchKey(product: Pick<Product, 'barcode' | 'sku'>): string | null {
  if (product.barcode) return `barcode:${product.barcode}`;
  if (product.sku) return `sku:${product.sku}`;
  return null;
}

/**
 * A mapped column is the file's word on that field, so a blank old price ends
 * the discount. Unmapped columns, cells that could not be read and a blank
 * barcode or SKU leave the product's own value alone, as does its photo.
 */
function mergeRow(
  target: Product,
  row: Product,
  mapping: ColumnMapping,
  unreadable: ReadonlySet<ProductField>,
): Product {
  const merged: Product = { ...target };
  const fields = merged as unknown as Record<string, unknown>;
  const take = (key: Exclude<ProductField, DealField> | 'multiBuy') => {
    if (row[key] === undefined) delete fields[key];
    else fields[key] = row[key];
  };
  for (const { id } of PRODUCT_FIELDS) {
    if (DEAL_FIELDS.includes(id)) continue;
    if (mapping[id] === undefined || unreadable.has(id)) continue;
    const key = id as Exclude<ProductField, DealField>;
    if ((key === 'barcode' || key === 'sku') && row[key] === undefined) {
      continue;
    }
    take(key);
  }
  if (
    mapping.multiBuyQty !== undefined &&
    mapping.multiBuyPrice !== undefined &&
    !unreadable.has('multiBuyQty') &&
    !unreadable.has('multiBuyPrice')
  ) {
    take('multiBuy');
  }
  return merged;
}

/**
 * Re-importing a price list updates the products it created instead of adding
 * them again. A row updates a product only when its barcode (or SKU, for a row
 * without a barcode) belongs to exactly one existing product and exactly one
 * row, so size variants that share a barcode never collapse into one product.
 */
export function matchExistingProducts(
  incoming: Pick<ImportResult, 'products' | 'issues' | 'sourceRows'>,
  existing: readonly Product[],
  mapping: ColumnMapping,
): ProductMatch {
  const rowsPerKey = new Map<string, number>();
  for (const row of incoming.products) {
    const key = matchKey(row);
    if (key !== null) rowsPerKey.set(key, (rowsPerKey.get(key) ?? 0) + 1);
  }

  const productsPerKey = new Map<string, Product[]>();
  for (const product of existing) {
    const keys = [
      product.barcode ? `barcode:${product.barcode}` : null,
      product.sku ? `sku:${product.sku}` : null,
    ];
    for (const key of keys) {
      if (key === null) continue;
      productsPerKey.set(key, [...(productsPerKey.get(key) ?? []), product]);
    }
  }

  const claims = incoming.products.map((row) => {
    const key = matchKey(row);
    if (key === null || rowsPerKey.get(key) !== 1) return null;
    const matches = productsPerKey.get(key);
    return matches?.length === 1 ? matches[0] : null;
  });
  // A product claimed through both its barcode and its SKU stays ambiguous.
  const claimsPerProduct = new Map<string, number>();
  for (const claim of claims) {
    if (claim) {
      claimsPerProduct.set(claim.id, (claimsPerProduct.get(claim.id) ?? 0) + 1);
    }
  }

  const unreadable = new Map<number, Set<ProductField>>();
  for (const issue of incoming.issues) {
    const fields = unreadable.get(issue.row) ?? new Set<ProductField>();
    fields.add(issue.field);
    unreadable.set(issue.row, fields);
  }

  let updated = 0;
  const products = incoming.products.map((row, index) => {
    const target = claims[index];
    if (!target || claimsPerProduct.get(target.id) !== 1) return row;
    updated += 1;
    return mergeRow(target, row, mapping, unreadable.get(incoming.sourceRows[index]!) ?? new Set());
  });
  return { products, updated, added: products.length - updated };
}
