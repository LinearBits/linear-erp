import Papa from 'papaparse';
import { countOf, formatCount } from '@erp/kit/format';

/** A record's text field as shown: trimmed text, a number as its digits (a numeric barcode), else ''. */
export function textOf(value: unknown): string {
  if (typeof value === 'string') return value.trim();
  return typeof value === 'number' && Number.isFinite(value) ? String(value) : '';
}

/**
 * A CSV row keyed by its header: a known column by its lower-case name (an
 * alias by the name it stands for), any other column as written.
 */
export type CsvRow = Readonly<Record<string, string>>;

/** Columns the importer reads itself; every other column is an attribute of the variant. */
const KNOWN_COLUMNS = new Set([
  'product_id',
  'product_name',
  'name',
  'sku',
  'barcode',
  'price',
  'cost_price',
  'scale_number',
]);
const COLUMN_ALIASES: Readonly<Record<string, string>> = {
  product: 'product_name',
  cost: 'cost_price',
};
const NUMBER_COLUMNS = ['price', 'cost_price', 'scale_number'] as const;
const NONNEGATIVE = /^(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i;

function columnKey(header: string): string {
  const clean = header.trim();
  const lower = clean.toLowerCase();
  const known = COLUMN_ALIASES[lower] ?? lower;
  return KNOWN_COLUMNS.has(known) ? known : clean;
}

export function parseVariantCsv(csv: string): CsvRow[] {
  const { data, errors } = Papa.parse<string[]>(csv, { delimiter: ',', skipEmptyLines: 'greedy' });
  const [firstError] = errors;
  if (firstError) throw new Error(firstError.message);
  const [head, ...body] = data;
  if (!head || body.length === 0) return [];
  if (body.length > 1000) throw new Error('Import at most 1,000 variants at a time.');
  const headers = head.map(columnKey);
  if (!headers.includes('name') && !headers.includes('sku')) {
    throw new Error('Include a name or sku column.');
  }
  if (
    headers.includes('') ||
    new Set(headers.map((header) => header.toLowerCase())).size !== headers.length
  ) {
    throw new Error('Give each column a unique, nonempty heading.');
  }
  const barcodes = new Set<string>();
  return body.map((cells, index) => {
    const rowNumber = index + 2;
    if (cells.length > headers.length) throw new Error(`Row ${rowNumber} has extra columns.`);
    const row = Object.fromEntries(headers.map((header, i) => [header, cells[i]?.trim() ?? '']));
    if (!row['name'] && !row['sku']) throw new Error(`Row ${rowNumber} needs a name or SKU.`);
    for (const field of NUMBER_COLUMNS) {
      const value = row[field];
      if (value && (!NONNEGATIVE.test(value) || !Number.isFinite(Number(value)))) {
        throw new Error(`Row ${rowNumber} needs a valid nonnegative ${field}.`);
      }
    }
    const barcode = row['barcode'];
    if (
      row['scale_number'] &&
      (!Number.isInteger(Number(row['scale_number'])) || Number(row['scale_number']) <= 0)
    ) {
      throw new Error(`Row ${rowNumber} needs a positive whole scale_number.`);
    }
    if (barcode) {
      if (barcodes.has(barcode)) throw new Error(`Row ${rowNumber} repeats barcode ${barcode}.`);
      barcodes.add(barcode);
    }
    return row;
  });
}

/** Whether every row identifies a parent without the picker. */
export function rowsNameTheirProduct(rows: readonly CsvRow[]): boolean {
  return rows.length > 0 && rows.every((row) => Boolean(row['product_name'] || row['product_id']));
}

/** The barcodes the rows carry, for a uniqueness check. */
export function barcodesOf(rows: readonly CsvRow[]): string[] {
  return rows.map((r) => r['barcode']?.trim() ?? '').filter(Boolean);
}

/** The columns saved as variant attributes (Size, Colour…), as written. */
export function attributeColumnsOf(rows: readonly CsvRow[]): string[] {
  return Object.keys(rows[0] ?? {}).filter((key) => !KNOWN_COLUMNS.has(key));
}

/**
 * `importVariantsFromCsv` rows: a row's own product beats the picked parent;
 * a blank price or cost is left out for the server to fill from the product,
 * and every other filled column becomes an attribute.
 */
export function variantImportPayload(rows: readonly CsvRow[], productId: string) {
  const attributeColumns = attributeColumnsOf(rows);
  return rows.map((row) => {
    const attributes = Object.fromEntries(
      attributeColumns.flatMap((column) => (row[column] ? [[column, row[column]]] : [])),
    );
    return {
      ...(row['product_id'] || (!row['product_name'] && productId)
        ? { product_id: row['product_id'] || productId }
        : {}),
      ...(row['product_name'] ? { product_name: row['product_name'] } : {}),
      name: row['name'] || row['sku'],
      sku: row['sku'] || undefined,
      barcode: row['barcode'] || undefined,
      ...(row['price'] ? { price: Number(row['price']) } : {}),
      ...(row['cost_price'] ? { cost_price: Number(row['cost_price']) } : {}),
      ...(row['scale_number'] ? { scale_number: Number(row['scale_number']) } : {}),
      ...(Object.keys(attributes).length > 0 ? { attributes } : {}),
    };
  });
}

/** A barcode `validateBarcodesUnique` found in use. */
export interface BarcodeHit {
  readonly code?: string;
  readonly barcode?: string;
  readonly product_name?: string;
  readonly variant_name?: string;
  readonly sku?: string;
}

/** "001 (Linen shirt - M)": the clashing code and what already carries it. */
export function describeBarcodeHit(hit: BarcodeHit): string {
  const code = hit.barcode ?? hit.code ?? 'barcode';
  const product = (hit.product_name ?? '').trim();
  const variant = (hit.variant_name ?? '').trim();
  const owner =
    variant && product && !variant.startsWith(product)
      ? `${product} - ${variant}`
      : variant || product || (hit.sku ?? '').trim();
  return owner ? `${code} (${owner})` : code;
}

export function skippedVariantCsv(rows: readonly CsvRow[], skippedRows: readonly number[]): string {
  const skipped = new Set(skippedRows);
  return Papa.unparse(rows.filter((_, index) => skipped.has(index + 1)));
}

/** What `importVariantsFromCsv` reports. */
export interface VariantImportResult {
  readonly created?: number;
  readonly skipped?: number;
  readonly skipped_rows?: readonly number[];
  readonly total?: number;
  readonly errors?: readonly string[];
  readonly not_found_products?: readonly string[];
}

/** The toast after an import: a success only when no row was skipped or refused. */
export function importToast(result: VariantImportResult): {
  readonly message: string;
  readonly tone: 'success' | 'info' | 'error';
} {
  const created = result.created ?? 0;
  const skipped = result.skipped ?? 0;
  const refused = (result.errors?.length ?? 0) + (result.not_found_products?.length ?? 0);
  const message = `Imported ${countOf(created, 'variant')}${skipped ? ` (${formatCount(skipped)} skipped)` : ''}.`;
  const clean = skipped === 0 && refused === 0;
  return {
    message,
    tone: created > 0 ? (clean ? 'success' : 'info') : clean ? 'info' : 'error',
  };
}
