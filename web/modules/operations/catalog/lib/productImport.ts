import JSZip from 'jszip';
import Papa from 'papaparse';
import { customChoiceOf } from '@erp/kit/customFields';
import type { ErpEntityField } from '@erp/kit/entity';
import { isCustomFieldKey } from '@erp-platform/api/customFields';

export type ProductImportFieldKey =
  | ''
  | 'name'
  | 'sku'
  | 'barcode'
  | 'category_name'
  | 'price'
  | 'cost_price'
  | 'tax_category'
  | 'tax_rate'
  | 'initial_stock'
  | 'warehouse_name'
  | 'unit_of_measure'
  | 'item_code'
  | 'item_code_list'
  | 'reorder_level'
  | 'reorder_quantity'
  | 'max_stock_level'
  | 'supplier_name'
  | 'lead_time_days'
  | 'track_serial_numbers'
  | 'track_batches'
  | 'allow_negative_stock'
  | 'image_url'
  | 'description'
  | `custom_fields.${string}`;

export interface ProductImportFieldOption {
  readonly key: ProductImportFieldKey;
  readonly label: string;
}

export const PRODUCT_IMPORT_FIELDS: readonly ProductImportFieldOption[] = [
  { key: '', label: 'Skip column' },
  { key: 'name', label: 'Product name (required)' },
  { key: 'sku', label: 'SKU' },
  { key: 'barcode', label: 'Barcode' },
  { key: 'category_name', label: 'Category' },
  { key: 'price', label: 'Selling price' },
  { key: 'cost_price', label: 'Cost price' },
  { key: 'tax_category', label: 'Tax category' },
  { key: 'tax_rate', label: 'Tax rate (%)' },
  { key: 'initial_stock', label: 'Opening stock qty' },
  { key: 'warehouse_name', label: 'Location / Warehouse' },
  { key: 'unit_of_measure', label: 'Unit of measure' },
  { key: 'item_code', label: 'Classification code' },
  { key: 'item_code_list', label: 'List of that code (hs, cpv, unspsc, other)' },
  { key: 'reorder_level', label: 'Reorder level' },
  { key: 'reorder_quantity', label: 'Reorder quantity' },
  { key: 'max_stock_level', label: 'Most to keep' },
  { key: 'supplier_name', label: 'Supplier name or code' },
  { key: 'lead_time_days', label: 'Lead time in days' },
  { key: 'track_serial_numbers', label: 'Track serial numbers (yes/no)' },
  { key: 'track_batches', label: 'Track batches (yes/no)' },
  { key: 'allow_negative_stock', label: 'Sell when out of stock (yes/no)' },
  { key: 'image_url', label: 'Image URL' },
  { key: 'description', label: 'Description' },
];

export interface ProductImportItemPayload {
  readonly name: string;
  readonly sku?: string;
  readonly barcode?: string;
  readonly category_name?: string;
  readonly price?: number;
  readonly cost_price?: number;
  readonly tax_category?: string;
  readonly tax_rate?: number;
  readonly initial_stock?: number;
  readonly warehouse_name?: string;
  readonly stock_by_location?: Readonly<Record<string, number>>;
  readonly unit_of_measure?: string;
  readonly item_code?: string;
  readonly item_code_list?: string;
  readonly reorder_level?: number;
  readonly reorder_quantity?: number;
  readonly max_stock_level?: number;
  readonly supplier_name?: string;
  readonly lead_time_days?: number;
  readonly track_serial_numbers?: boolean;
  readonly track_batches?: boolean;
  readonly allow_negative_stock?: boolean;
  readonly image_url?: string;
  readonly description?: string;
  /** The company's own fields, by their key. */
  readonly custom_fields?: Readonly<Record<string, unknown>>;
}

export interface ProductImportRowOutcome {
  readonly row: number;
  readonly sku?: string;
  readonly name?: string;
  readonly action: 'create' | 'update' | 'skip' | 'error';
  readonly product_id?: string;
  readonly category_created?: string;
  readonly stock_seeded?: number;
  readonly note?: string;
  readonly error?: string;
}

export interface ProductImportResult {
  readonly dry_run: boolean;
  readonly total: number;
  readonly created: number;
  readonly updated: number;
  readonly skipped: number;
  readonly failed: number;
  readonly categories_created?: readonly string[];
  readonly stock_lines_posted?: number;
  readonly rows: readonly ProductImportRowOutcome[];
}

export const PRODUCT_TEMPLATE_CSV = [
  'name,sku,barcode,category,price,cost_price,tax_category,initial_stock,location,unit,reorder_level,reorder_quantity,lead_time_days,image_url',
  'Arabica Espresso Beans 1kg,COF-ESP-001,6220001000011,Beverages,24.50,14.00,Food,40,Main Store,bag,10,40,7,',
  'Cold Brew Bottle 330ml,COF-CB-002,6220001000028,Beverages,4.75,2.10,Food,120,Main Store,bottle,24,120,3,',
  'Ceramic Pour-Over Dripper,EQP-DRP-003,6220001000035,Equipment,38.00,19.50,,15,Main Store,piece,5,10,21,',
].join('\n');

const csvCell = (text: string) => (/[",\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text);

/** The template with a column for each of the company's own product fields. */
export function productTemplateCsv(own: readonly ErpEntityField[]): string {
  if (own.length === 0) return PRODUCT_TEMPLATE_CSV;
  const [header = '', ...rows] = PRODUCT_TEMPLATE_CSV.split('\n');
  return [
    [header, ...own.map((field) => csvCell(field.label))].join(','),
    ...rows.map((row) => row + ','.repeat(own.length)),
  ].join('\n');
}

/** What a column can be: a product's fields, then the company's own ones. */
export function productImportFields(
  own: readonly ErpEntityField[],
): readonly ProductImportFieldOption[] {
  return [
    ...PRODUCT_IMPORT_FIELDS,
    ...own.map(({ key, label, required }) => ({
      key: key as ProductImportFieldKey,
      label: required ? `${label} (required)` : label,
    })),
  ];
}

const HEADER_ALIASES: Readonly<Record<string, ProductImportFieldKey>> = {
  name: 'name',
  product: 'name',
  productname: 'name',
  title: 'name',
  item: 'name',
  itemname: 'name',
  sku: 'sku',
  code: 'sku',
  itemcode: 'sku',
  productcode: 'sku',
  barcode: 'barcode',
  ean: 'barcode',
  upc: 'barcode',
  gtin: 'barcode',
  category: 'category_name',
  categoryname: 'category_name',
  department: 'category_name',
  price: 'price',
  sellingprice: 'price',
  unitprice: 'price',
  retailprice: 'price',
  cost: 'cost_price',
  costprice: 'cost_price',
  purchaseprice: 'cost_price',
  taxcategory: 'tax_category',
  taxclass: 'tax_category',
  vatcategory: 'tax_category',
  taxrate: 'tax_rate',
  taxpercent: 'tax_rate',
  vatrate: 'tax_rate',
  vatpercent: 'tax_rate',
  stock: 'initial_stock',
  qty: 'initial_stock',
  quantity: 'initial_stock',
  initialstock: 'initial_stock',
  openingstock: 'initial_stock',
  onhand: 'initial_stock',
  warehouse: 'warehouse_name',
  warehousename: 'warehouse_name',
  location: 'warehouse_name',
  branch: 'warehouse_name',
  store: 'warehouse_name',
  unit: 'unit_of_measure',
  uom: 'unit_of_measure',
  unitofmeasure: 'unit_of_measure',
  classificationcode: 'item_code',
  hscode: 'item_code',
  tariffcode: 'item_code',
  itemcodelist: 'item_code_list',
  codelist: 'item_code_list',
  reorder: 'reorder_level',
  reorderlevel: 'reorder_level',
  minstock: 'reorder_level',
  reorderqty: 'reorder_quantity',
  reorderquantity: 'reorder_quantity',
  maxstock: 'max_stock_level',
  maxstocklevel: 'max_stock_level',
  maximumstock: 'max_stock_level',
  supplier: 'supplier_name',
  suppliername: 'supplier_name',
  suppliercode: 'supplier_name',
  vendor: 'supplier_name',
  leadtime: 'lead_time_days',
  leadtimedays: 'lead_time_days',
  serialtracked: 'track_serial_numbers',
  trackserials: 'track_serial_numbers',
  trackserialnumbers: 'track_serial_numbers',
  batchtracked: 'track_batches',
  trackbatches: 'track_batches',
  allownegativestock: 'allow_negative_stock',
  image: 'image_url',
  imageurl: 'image_url',
  photo: 'image_url',
  description: 'description',
  notes: 'description',
};

/** "VAT %": without the sign, a column of that name may hold amounts. */
const TAX_PERCENT_HEADER = /^(?:tax|vat|gst)\W*%\W*$/i;

function normalizeHeader(header: string): string {
  return header.toLowerCase().replace(/[^\p{L}\p{M}\p{N}]/gu, '');
}

/**
 * Recognizes dynamic per-location stock headers such as `stock:Downtown` or
 * `stock_Mall`. Returns the location label, or null for regular columns.
 */
export function locationStockColumnOf(header: string): string | null {
  const match = header.trim().match(/^stock[:_\s-]+(.+)$/i);
  return match?.[1]?.trim() || null;
}

export function autoMapProductHeaders(
  headers: readonly string[],
  own: readonly ErpEntityField[] = [],
): ProductImportFieldKey[] {
  const named = (header: string) =>
    own.find(
      ({ key, label }) =>
        normalizeHeader(label) === header ||
        normalizeHeader(key.slice(key.indexOf('.') + 1)) === header,
    )?.key as ProductImportFieldKey | undefined;
  const used = new Set<ProductImportFieldKey>();
  return headers.map((header) => {
    if (locationStockColumnOf(header)) return '';
    const name = normalizeHeader(header);
    const candidate =
      (name && named(name)) ||
      (TAX_PERCENT_HEADER.test(header.trim()) ? 'tax_rate' : HEADER_ALIASES[name]) ||
      '';
    if (!candidate || used.has(candidate)) return '';
    used.add(candidate);
    return candidate;
  });
}

/** RFC-4180 CSV parser returning `[headers, ...dataRows]`. */
export function parseCsvTable(raw: string): {
  readonly headers: readonly string[];
  readonly rows: readonly (readonly string[])[];
} {
  const { data, errors } = Papa.parse<string[]>(raw, { delimiter: ',', skipEmptyLines: 'greedy' });
  if (errors[0]) throw new Error(errors[0].message);
  const [headers = [], ...rows] = data.map((row) => row.map((cell) => cell.trim()));
  const extra = rows.findIndex((row) => row.slice(headers.length).some(Boolean));
  if (extra >= 0) throw new Error(`Row ${extra + 2} has more columns than the header.`);
  return { headers, rows };
}

function colRefToIndex(ref: string): number {
  const letters = ref.replace(/\d+$/, '').toUpperCase();
  let index = 0;
  for (let i = 0; i < letters.length; i++) {
    index = index * 26 + (letters.charCodeAt(i) - 64);
  }
  return Math.max(0, index - 1);
}

/** The cell styles of a workbook that show their number as a percentage. */
async function percentStyles(zip: JSZip): Promise<ReadonlySet<number>> {
  const xml = await zip.file('xl/styles.xml')?.async('text');
  if (!xml) return new Set();
  const doc = new DOMParser().parseFromString(xml, 'application/xml');
  // Excel's own 0% and 0.00%, then the workbook's.
  const formats = new Set(['9', '10']);
  for (const format of Array.from(doc.getElementsByTagName('numFmt'))) {
    if (format.getAttribute('formatCode')?.includes('%'))
      formats.add(format.getAttribute('numFmtId') ?? '');
  }
  const styles = doc.getElementsByTagName('cellXfs')[0]?.getElementsByTagName('xf') ?? [];
  return new Set(
    Array.from(styles).flatMap((style, index) =>
      formats.has(style.getAttribute('numFmtId') ?? '') ? [index] : [],
    ),
  );
}

/** Lightweight `.xlsx` parser for the workbook's first worksheet using JSZip. */
export async function parseXlsxTable(buffer: ArrayBuffer): Promise<{
  readonly headers: readonly string[];
  readonly rows: readonly (readonly string[])[];
}> {
  const zip = await JSZip.loadAsync(buffer);
  const sharedStrings: string[] = [];
  const sharedFile = zip.file('xl/sharedStrings.xml');
  if (sharedFile) {
    const xml = await sharedFile.async('text');
    const doc = new DOMParser().parseFromString(xml, 'application/xml');
    const siNodes = doc.getElementsByTagName('si');
    for (let i = 0; i < siNodes.length; i++) {
      sharedStrings.push((siNodes[i]?.textContent ?? '').trim());
    }
  }

  const sheetFile =
    zip.file('xl/worksheets/sheet1.xml') ??
    Object.values(zip.files).find((f) => /^xl\/worksheets\/sheet\d+\.xml$/i.test(f.name));
  if (!sheetFile) {
    throw new Error('No worksheet found inside this .xlsx workbook.');
  }

  const percent = await percentStyles(zip);
  const sheetXml = await sheetFile.async('text');
  const doc = new DOMParser().parseFromString(sheetXml, 'application/xml');
  const rowNodes = doc.getElementsByTagName('row');
  const matrix: string[][] = [];

  for (let r = 0; r < rowNodes.length; r++) {
    const rowNode = rowNodes[r]!;
    const cells = rowNode.getElementsByTagName('c');
    const values: string[] = [];
    for (let c = 0; c < cells.length; c++) {
      const cell = cells[c]!;
      const ref = cell.getAttribute('r') ?? '';
      const colIdx = ref ? colRefToIndex(ref) : c;
      const type = cell.getAttribute('t') ?? '';
      let value = '';
      if (type === 's') {
        const idx = Number.parseInt(cell.getElementsByTagName('v')[0]?.textContent ?? '', 10);
        value = Number.isFinite(idx) ? (sharedStrings[idx] ?? '') : '';
      } else if (type === 'inlineStr') {
        value = (cell.getElementsByTagName('is')[0]?.textContent ?? '').trim();
      } else {
        value = (cell.getElementsByTagName('v')[0]?.textContent ?? '').trim();
        // A cell that shows 14% holds 0.14.
        if (
          value &&
          percent.has(Number(cell.getAttribute('s') ?? 0)) &&
          !type.match(/^(?:str|b|e)$/)
        )
          value = `${Number((Number(value) * 100).toPrecision(12))}%`;
      }
      values[colIdx] = value;
    }
    for (let i = 0; i < values.length; i++) {
      if (values[i] === undefined) values[i] = '';
    }
    if (values.some((v) => v !== '')) matrix.push(values);
  }

  if (matrix.length === 0) return { headers: [], rows: [] };
  return { headers: matrix[0]!, rows: matrix.slice(1) };
}

function parseOptionalNumber(raw: string): number | undefined {
  const clean = raw.replace(/[$,\s]/g, '');
  if (!clean) return undefined;
  const num = Number(clean);
  return Number.isFinite(num) ? num : Number.NaN;
}

/** The number in a cell; a tax rate or a number of the company's own may carry a percent sign. */
const numberIn = (field: string, raw: string) =>
  parseOptionalNumber(
    field === 'tax_rate' || isCustomFieldKey(field) ? raw.replace(/%\s*$/, '') : raw,
  );

const NUMBER_FIELDS: ReadonlySet<ProductImportFieldKey> = new Set([
  'price',
  'cost_price',
  'tax_rate',
  'initial_stock',
  'reorder_level',
  'reorder_quantity',
  'max_stock_level',
  'lead_time_days',
]);
const YES_NO_FIELDS: ReadonlySet<ProductImportFieldKey> = new Set([
  'track_serial_numbers',
  'track_batches',
  'allow_negative_stock',
]);
/** Column names that say which list their code is from. */
const HS_HEADERS = new Set(['hscode', 'tariffcode']);
const YES = new Set(['yes', 'y', 'true', '1', 'on']);
const NO = new Set(['no', 'n', 'false', '0', 'off']);

function ownCellProblem(field: ErpEntityField, raw: string): string {
  if (field.type === 'number') return Number.isNaN(numberIn(field.key, raw)) ? 'a number' : '';
  if (field.type === 'date') return /^\d{4}-\d{2}-\d{2}$/.test(raw) ? '' : 'a date like 2026-01-31';
  if (field.type === 'enum' && customChoiceOf(field, raw) === undefined)
    return `one of: ${(field.options ?? []).map((option) => option.label).join(', ')}`;
  return '';
}

function ownCellValue(field: ErpEntityField, raw: string): unknown {
  if (field.type === 'number') return numberIn(field.key, raw);
  return field.type === 'enum' ? customChoiceOf(field, raw) : raw;
}

/** The cells that cannot be read as their column's kind, in words. */
export function unreadableCells(
  headers: readonly string[],
  rows: readonly (readonly string[])[],
  mapping: readonly ProductImportFieldKey[],
  own: readonly ErpEntityField[] = [],
): string[] {
  const label = new Map(PRODUCT_IMPORT_FIELDS.map((f) => [f.key, f.label]));
  const ownBy = new Map(own.map((field) => [field.key, field]));
  return rows.flatMap((row, r) =>
    headers.flatMap((header, idx) => {
      const field = mapping[idx] ?? '';
      const raw = (row[idx] ?? '').trim();
      if (!raw) return [];
      const location = !field && locationStockColumnOf(header);
      if (location) {
        const quantity = parseOptionalNumber(raw);
        return quantity !== undefined && Number.isFinite(quantity) && quantity >= 0
          ? []
          : [`Row ${r + 1}, stock at ${location}: "${raw}" needs a nonnegative quantity.`];
      }
      const mine = ownBy.get(field);
      if (mine) {
        const problem = ownCellProblem(mine, raw);
        return problem ? [`Row ${r + 1}, ${mine.label}: "${raw}" is not ${problem}.`] : [];
      }
      const what =
        NUMBER_FIELDS.has(field) && Number.isNaN(numberIn(field, raw))
          ? 'a number'
          : YES_NO_FIELDS.has(field) && !YES.has(raw.toLowerCase()) && !NO.has(raw.toLowerCase())
            ? 'yes or no'
            : '';
      return what ? [`Row ${r + 1}, ${label.get(field)}: "${raw}" is not ${what}.`] : [];
    }),
  );
}

/** No two source columns may write to the same product property or stock location. */
export function duplicateImportTargets(
  headers: readonly string[],
  mapping: readonly ProductImportFieldKey[],
): string[] {
  const seen = new Set<string>();
  const duplicate = new Set<string>();
  headers.forEach((header, index) => {
    const target = mapping[index];
    const location = !target && locationStockColumnOf(header);
    const key = target || (location ? `stock:${location.toLowerCase()}` : '');
    if (!key) return;
    if (seen.has(key)) duplicate.add(header || `Column ${index + 1}`);
    seen.add(key);
  });
  return [...duplicate];
}

export function buildProductImportItems(
  headers: readonly string[],
  rows: readonly (readonly string[])[],
  mapping: readonly ProductImportFieldKey[],
  own: readonly ErpEntityField[] = [],
): ProductImportItemPayload[] {
  const ownBy = new Map(own.map((field) => [field.key, field]));
  return rows.map((row) => {
    const item: Record<string, unknown> = {};
    const custom: Record<string, unknown> = {};
    const stockByLocation: Record<string, number> = {};

    headers.forEach((header, idx) => {
      const rawValue = (row[idx] ?? '').trim();
      if (!rawValue) return;
      const locCol = locationStockColumnOf(header);
      if (locCol && !mapping[idx]) {
        const qty = parseOptionalNumber(rawValue);
        if (qty !== undefined) stockByLocation[locCol] = qty;
        return;
      }
      const field = mapping[idx];
      if (!field) return;
      const mine = ownBy.get(field);
      if (mine) {
        custom[field.slice(field.indexOf('.') + 1)] = ownCellValue(mine, rawValue);
      } else if (NUMBER_FIELDS.has(field)) {
        const num = numberIn(field, rawValue);
        if (num !== undefined) item[field] = num;
      } else if (YES_NO_FIELDS.has(field)) {
        item[field] = YES.has(rawValue.toLowerCase());
      } else {
        item[field] = rawValue;
        if (field === 'item_code' && HS_HEADERS.has(normalizeHeader(header)))
          item['item_code_list'] ??= 'hs';
      }
    });

    if (Object.keys(custom).length > 0) item['custom_fields'] = custom;
    if (Object.keys(stockByLocation).length > 0) {
      item['stock_by_location'] = stockByLocation;
    }
    return {
      name: String(item['name'] ?? ''),
      ...(item as Omit<ProductImportItemPayload, 'name'>),
    };
  });
}
