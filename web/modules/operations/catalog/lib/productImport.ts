import JSZip from 'jszip';

export type ProductImportFieldKey =
  | ''
  | 'name'
  | 'sku'
  | 'barcode'
  | 'category_name'
  | 'price'
  | 'cost_price'
  | 'initial_stock'
  | 'warehouse_name'
  | 'unit_of_measure'
  | 'reorder_level'
  | 'image_url'
  | 'description';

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
  { key: 'initial_stock', label: 'Opening stock qty' },
  { key: 'warehouse_name', label: 'Location / Warehouse' },
  { key: 'unit_of_measure', label: 'Unit of measure' },
  { key: 'reorder_level', label: 'Reorder level' },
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
  readonly initial_stock?: number;
  readonly warehouse_name?: string;
  readonly stock_by_location?: Readonly<Record<string, number>>;
  readonly unit_of_measure?: string;
  readonly reorder_level?: number;
  readonly image_url?: string;
  readonly description?: string;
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
  'name,sku,barcode,category,price,cost_price,initial_stock,location,unit,reorder_level,image_url',
  'Arabica Espresso Beans 1kg,COF-ESP-001,6220001000011,Beverages,24.50,14.00,40,Main Store,bag,10,',
  'Cold Brew Bottle 330ml,COF-CB-002,6220001000028,Beverages,4.75,2.10,120,Main Store,bottle,24,',
  'Ceramic Pour-Over Dripper,EQP-DRP-003,6220001000035,Equipment,38.00,19.50,15,Main Store,piece,5,',
].join('\n');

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
  reorder: 'reorder_level',
  reorderlevel: 'reorder_level',
  minstock: 'reorder_level',
  image: 'image_url',
  imageurl: 'image_url',
  photo: 'image_url',
  description: 'description',
  notes: 'description',
};

function normalizeHeader(header: string): string {
  return header.toLowerCase().replace(/[^a-z0-9]/g, '');
}

/**
 * Recognizes dynamic per-location stock headers such as `stock:Downtown` or
 * `stock_Mall`. Returns the location label, or null for regular columns.
 */
export function locationStockColumnOf(header: string): string | null {
  const match = header.trim().match(/^stock[:_\s-]+(.+)$/i);
  return match?.[1]?.trim() || null;
}

export function autoMapProductHeaders(headers: readonly string[]): ProductImportFieldKey[] {
  const used = new Set<ProductImportFieldKey>();
  return headers.map((header) => {
    if (locationStockColumnOf(header)) return '';
    const candidate = HEADER_ALIASES[normalizeHeader(header)] ?? '';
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
  const text = raw.replace(/^\uFEFF/, '');
  const matrix: string[][] = [];
  let row: string[] = [];
  let cell = '';
  let inQuotes = false;

  for (let i = 0; i < text.length; i++) {
    const ch = text[i]!;
    if (inQuotes) {
      if (ch === '"') {
        if (text[i + 1] === '"') {
          cell += '"';
          i++;
        } else {
          inQuotes = false;
        }
      } else {
        cell += ch;
      }
      continue;
    }
    if (ch === '"') {
      inQuotes = true;
    } else if (ch === ',') {
      row.push(cell.trim());
      cell = '';
    } else if (ch === '\r' || ch === '\n') {
      if (ch === '\r' && text[i + 1] === '\n') i++;
      row.push(cell.trim());
      if (row.some((c) => c !== '')) matrix.push(row);
      row = [];
      cell = '';
    } else {
      cell += ch;
    }
  }
  row.push(cell.trim());
  if (row.some((c) => c !== '')) matrix.push(row);
  if (matrix.length === 0) return { headers: [], rows: [] };
  return { headers: matrix[0]!, rows: matrix.slice(1) };
}

function colRefToIndex(ref: string): number {
  const letters = ref.replace(/\d+$/, '').toUpperCase();
  let index = 0;
  for (let i = 0; i < letters.length; i++) {
    index = index * 26 + (letters.charCodeAt(i) - 64);
  }
  return Math.max(0, index - 1);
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

export function buildProductImportItems(
  headers: readonly string[],
  rows: readonly (readonly string[])[],
  mapping: readonly ProductImportFieldKey[],
): ProductImportItemPayload[] {
  return rows.map((row) => {
    const item: Record<string, unknown> = {};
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
      if (
        field === 'price' ||
        field === 'cost_price' ||
        field === 'initial_stock' ||
        field === 'reorder_level'
      ) {
        const num = parseOptionalNumber(rawValue);
        if (num !== undefined) item[field] = num;
      } else {
        item[field] = rawValue;
      }
    });

    if (Object.keys(stockByLocation).length > 0) {
      item['stock_by_location'] = stockByLocation;
    }
    return {
      name: String(item['name'] ?? ''),
      ...(item as Omit<ProductImportItemPayload, 'name'>),
    };
  });
}
