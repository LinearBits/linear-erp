import type { CurrencyCode, Product } from '../types';
import { importChunk } from './chunkLoad';
import { PRODUCT_FIELDS, type ProductField } from './csvImport';
import { CURRENCIES } from './pricing';
import { escapeXml } from './xmlScan';

export const XLSX_MIME = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

const MAIN_NS = 'http://schemas.openxmlformats.org/spreadsheetml/2006/main';
const REL_NS = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';
const PKG_REL_NS = 'http://schemas.openxmlformats.org/package/2006/relationships';
const OOXML = 'http://schemas.openxmlformats.org/officeDocument/2006';
const DECLARATION = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>';

/** cellXfs slots the sheet writes with; see stylesXml below. */
const STYLE_DEFAULT = 0;
const STYLE_HEADER = 1;
const STYLE_MONEY = 2;
const STYLE_TEXT = 3;
const STYLE_INTEGER = 4;

/** Amounts in the project's currency, written as real numbers. */
const MONEY_FIELDS: ReadonlySet<ProductField> = new Set(['price', 'oldPrice', 'multiBuyPrice']);
/** Whole counts, written as real numbers with no decimals. */
const COUNT_FIELDS: ReadonlySet<ProductField> = new Set(['multiBuyQty', 'copies']);
/** A pack can be 1.5 l, so it keeps the general number format. */
const NUMBER_FIELDS: ReadonlySet<ProductField> = new Set(['packQty']);

const COLUMN_WIDTHS: Partial<Record<ProductField, number>> = {
  name: 32,
  nameAr: 26,
  price: 12,
  oldPrice: 12,
  packQty: 10,
  unit: 8,
  sku: 16,
  barcode: 18,
  category: 16,
  sizes: 16,
  brand: 16,
  origin: 14,
  note: 28,
  validFrom: 13,
  validUntil: 13,
  multiBuyQty: 13,
  multiBuyPrice: 15,
  multiBuyLabel: 22,
  copies: 12,
};

export interface XlsxPart {
  path: string;
  content: string;
}

export interface ProductsSheetOptions {
  /** Opens the sheet right to left, as Excel does for an Arabic project. */
  rightToLeft?: boolean | undefined;
  sheetName?: string | undefined;
}

/** `0` → A, `26` → AA. */
export function columnName(index: number): string {
  let name = '';
  let value = index;
  do {
    name = String.fromCharCode(65 + (value % 26)) + name;
    value = Math.floor(value / 26) - 1;
  } while (value >= 0);
  return name;
}

/** An amount as its decimal number, with exactly the currency's places. */
export function moneyCellValue(minor: number, minorUnits: number): string {
  const rounded = Math.round(minor);
  if (minorUnits === 0) return String(rounded);
  const sign = rounded < 0 ? '-' : '';
  const abs = Math.abs(rounded);
  const scale = 10 ** minorUnits;
  return `${sign}${Math.floor(abs / scale)}.${String(abs % scale).padStart(minorUnits, '0')}`;
}

type CellKind = 'text' | 'money' | 'count' | 'number';

function cellKind(field: ProductField): CellKind {
  if (MONEY_FIELDS.has(field)) return 'money';
  if (COUNT_FIELDS.has(field)) return 'count';
  if (NUMBER_FIELDS.has(field)) return 'number';
  return 'text';
}

/** The value of one field as the sheet stores it, or "" for nothing to write. */
export function productCellText(product: Product, field: ProductField, minorUnits: number): string {
  switch (field) {
    case 'price':
      return moneyCellValue(product.price, minorUnits);
    case 'oldPrice':
      return product.oldPrice === undefined ? '' : moneyCellValue(product.oldPrice, minorUnits);
    case 'packQty':
      return product.packQty === undefined ? '' : String(product.packQty);
    case 'multiBuyQty':
      return product.multiBuy === undefined ? '' : String(product.multiBuy.qty);
    case 'multiBuyPrice':
      return product.multiBuy === undefined
        ? ''
        : moneyCellValue(product.multiBuy.price, minorUnits);
    case 'multiBuyLabel':
      return product.multiBuy?.label ?? '';
    case 'sizes':
      return product.sizes === undefined ? '' : product.sizes.join('/');
    case 'copies':
      return product.copies === undefined ? '' : String(product.copies);
    default:
      return product[field] ?? '';
  }
}

function moneyFormatCode(minorUnits: number): string {
  return minorUnits <= 0 ? '0' : `0.${'0'.repeat(minorUnits)}`;
}

function stylesXml(minorUnits: number): string {
  return (
    `${DECLARATION}<styleSheet xmlns="${MAIN_NS}">` +
    `<numFmts count="1"><numFmt numFmtId="164" formatCode="${escapeXml(moneyFormatCode(minorUnits))}"/></numFmts>` +
    '<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font>' +
    '<font><b/><sz val="11"/><name val="Calibri"/></font></fonts>' +
    '<fills count="2"><fill><patternFill patternType="none"/></fill>' +
    '<fill><patternFill patternType="gray125"/></fill></fills>' +
    '<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>' +
    '<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>' +
    '<cellXfs count="5">' +
    '<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>' +
    '<xf numFmtId="49" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1" applyNumberFormat="1"/>' +
    '<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>' +
    '<xf numFmtId="49" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>' +
    '<xf numFmtId="1" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>' +
    '</cellXfs>' +
    '<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>' +
    '</styleSheet>'
  );
}

function contentTypesXml(): string {
  return (
    `${DECLARATION}<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
    '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>' +
    '<Default Extension="xml" ContentType="application/xml"/>' +
    `<Override PartName="/xl/workbook.xml" ContentType="${XLSX_MIME}.main+xml"/>` +
    '<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>' +
    '<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>' +
    '<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>' +
    '</Types>'
  );
}

function rootRelsXml(): string {
  return (
    `${DECLARATION}<Relationships xmlns="${PKG_REL_NS}">` +
    `<Relationship Id="rId1" Type="${OOXML}/relationships/officeDocument" Target="xl/workbook.xml"/>` +
    '</Relationships>'
  );
}

function workbookRelsXml(): string {
  return (
    `${DECLARATION}<Relationships xmlns="${PKG_REL_NS}">` +
    `<Relationship Id="rId1" Type="${OOXML}/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
    `<Relationship Id="rId2" Type="${OOXML}/relationships/styles" Target="styles.xml"/>` +
    `<Relationship Id="rId3" Type="${OOXML}/relationships/sharedStrings" Target="sharedStrings.xml"/>` +
    '</Relationships>'
  );
}

/** Excel refuses a sheet name over 31 characters or holding : \\ / ? * [ ] */
export function safeSheetName(name: string, fallback = 'Products'): string {
  const cleaned = name
    .replace(/[:\\/?*[\]]/g, ' ')
    .trim()
    .slice(0, 31);
  return cleaned === '' ? fallback : cleaned;
}

function workbookXml(sheetName: string): string {
  return (
    `${DECLARATION}<workbook xmlns="${MAIN_NS}" xmlns:r="${REL_NS}">` +
    `<sheets><sheet name="${escapeXml(sheetName)}" sheetId="1" r:id="rId1"/></sheets>` +
    '</workbook>'
  );
}

function sharedStringsXml(strings: readonly string[]): string {
  const items = strings
    .map((value) => `<si><t xml:space="preserve">${escapeXml(value)}</t></si>`)
    .join('');
  return (
    `${DECLARATION}<sst xmlns="${MAIN_NS}" count="${strings.length}" uniqueCount="${strings.length}">` +
    `${items}</sst>`
  );
}

interface SheetCell {
  ref: string;
  style: number;
  /** A shared-string index, or a literal number. */
  shared?: number | undefined;
  number?: string | undefined;
}

function cellXml(cell: SheetCell): string {
  if (cell.shared !== undefined) {
    return `<c r="${cell.ref}" s="${cell.style}" t="s"><v>${cell.shared}</v></c>`;
  }
  if (cell.number !== undefined) {
    return `<c r="${cell.ref}" s="${cell.style}"><v>${cell.number}</v></c>`;
  }
  return `<c r="${cell.ref}" s="${cell.style}"/>`;
}

/**
 * Builds every part of a products workbook. Values only ever become shared
 * strings or numbers — the writer never emits a formula element — so a cell
 * reading `=HYPERLINK(...)` opens as the text it is.
 */
export function buildProductsWorkbook(
  products: readonly Product[],
  currency: CurrencyCode,
  options: ProductsSheetOptions = {},
): XlsxPart[] {
  const minorUnits = CURRENCIES[currency].minorUnits;
  const fields = PRODUCT_FIELDS.map((field) => field.id);
  const strings: string[] = [];
  const stringIndex = new Map<string, number>();
  const share = (value: string): number => {
    const existing = stringIndex.get(value);
    if (existing !== undefined) return existing;
    const index = strings.length;
    strings.push(value);
    stringIndex.set(value, index);
    return index;
  };

  const rows: string[] = [];
  const headerCells = fields.map((field, column) =>
    cellXml({
      ref: `${columnName(column)}1`,
      style: STYLE_HEADER,
      shared: share(field),
    }),
  );
  rows.push(`<row r="1">${headerCells.join('')}</row>`);

  products.forEach((product, index) => {
    const rowNumber = index + 2;
    const cells: string[] = [];
    fields.forEach((field, column) => {
      const text = productCellText(product, field, minorUnits);
      if (text === '') return;
      const ref = `${columnName(column)}${rowNumber}`;
      const kind = cellKind(field);
      if (kind === 'text' || !Number.isFinite(Number(text))) {
        cells.push(cellXml({ ref, style: STYLE_TEXT, shared: share(text) }));
        return;
      }
      cells.push(
        cellXml({
          ref,
          style: kind === 'money' ? STYLE_MONEY : kind === 'count' ? STYLE_INTEGER : STYLE_DEFAULT,
          number: text,
        }),
      );
    });
    rows.push(`<row r="${rowNumber}">${cells.join('')}</row>`);
  });

  const lastColumn = columnName(Math.max(0, fields.length - 1));
  const lastRow = products.length + 1;
  const cols = fields
    .map(
      (field, column) =>
        `<col min="${column + 1}" max="${column + 1}" width="${COLUMN_WIDTHS[field] ?? 14}" customWidth="1"/>`,
    )
    .join('');
  const rtl = options.rightToLeft ? ' rightToLeft="1"' : '';
  const sheet =
    `${DECLARATION}<worksheet xmlns="${MAIN_NS}">` +
    `<dimension ref="A1:${lastColumn}${lastRow}"/>` +
    `<sheetViews><sheetView workbookViewId="0"${rtl}>` +
    '<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/>' +
    '<selection pane="bottomLeft" activeCell="A2" sqref="A2"/>' +
    '</sheetView></sheetViews>' +
    '<sheetFormatPr defaultRowHeight="15"/>' +
    `<cols>${cols}</cols>` +
    `<sheetData>${rows.join('')}</sheetData>` +
    '</worksheet>';

  return [
    { path: '[Content_Types].xml', content: contentTypesXml() },
    { path: '_rels/.rels', content: rootRelsXml() },
    {
      path: 'xl/workbook.xml',
      content: workbookXml(safeSheetName(options.sheetName ?? 'Products')),
    },
    { path: 'xl/_rels/workbook.xml.rels', content: workbookRelsXml() },
    { path: 'xl/styles.xml', content: stylesXml(minorUnits) },
    { path: 'xl/sharedStrings.xml', content: sharedStringsXml(strings) },
    { path: 'xl/worksheets/sheet1.xml', content: sheet },
  ];
}

/** The workbook as the bytes of a .xlsx file. */
export async function productsToXlsx(
  products: readonly Product[],
  currency: CurrencyCode,
  options: ProductsSheetOptions = {},
): Promise<Uint8Array> {
  const { default: JSZip } = await importChunk(() => import('jszip'));
  const zip = new JSZip();
  for (const part of buildProductsWorkbook(products, currency, options)) {
    zip.file(part.path, part.content);
  }
  return zip.generateAsync({
    type: 'uint8array',
    mimeType: XLSX_MIME,
    compression: 'DEFLATE',
    compressionOptions: { level: 6 },
  });
}
