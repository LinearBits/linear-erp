import Papa from 'papaparse';
import type { CurrencyCode, Minor, Product } from '../types';
import {
  CURRENCIES,
  MIN_DEAL_QTY,
  parsePriceInput,
  splitNumberInput,
  toWesternDigits,
} from './pricing';
import { parseDateText } from './dates';
import { normalizeUnit } from './importUnits';
import { isPrintCopies, MAX_PRINT_COPIES } from './sheetMath';

export type ProductField =
  | 'name'
  | 'nameAr'
  | 'price'
  | 'oldPrice'
  | 'packQty'
  | 'unit'
  | 'sku'
  | 'barcode'
  | 'category'
  | 'sizes'
  | 'brand'
  | 'origin'
  | 'note'
  | 'validFrom'
  | 'validUntil'
  | 'multiBuyQty'
  | 'multiBuyPrice'
  | 'multiBuyLabel'
  | 'copies';

export const PRODUCT_FIELDS: ReadonlyArray<{
  id: ProductField;
  label: string;
  required: boolean;
  hint: string;
}> = [
  {
    id: 'name',
    label: 'Name',
    required: true,
    hint: 'Product name shown on the label',
  },
  {
    id: 'nameAr',
    label: 'Arabic name',
    required: false,
    hint: 'Arabic product name',
  },
  {
    id: 'price',
    label: 'Price',
    required: true,
    hint: 'Selling price, e.g. 19.99',
  },
  {
    id: 'oldPrice',
    label: 'Was price',
    required: false,
    hint: 'Crossed-out price before the discount',
  },
  {
    id: 'packQty',
    label: 'Pack quantity',
    required: false,
    hint: 'Package content for the unit price, e.g. 500',
  },
  {
    id: 'unit',
    label: 'Unit',
    required: false,
    hint: 'kg, g, l, ml, pc, pack or m',
  },
  { id: 'sku', label: 'SKU', required: false, hint: 'Internal product code' },
  {
    id: 'barcode',
    label: 'Barcode',
    required: false,
    hint: 'EAN / UPC digits',
  },
  {
    id: 'category',
    label: 'Category',
    required: false,
    hint: 'Department or product group',
  },
  {
    id: 'sizes',
    label: 'Sizes',
    required: false,
    hint: 'Size run separated by /, e.g. S/M/L',
  },
  {
    id: 'brand',
    label: 'Brand',
    required: false,
    hint: 'Brand or manufacturer',
  },
  { id: 'origin', label: 'Origin', required: false, hint: 'Country of origin' },
  {
    id: 'note',
    label: 'Note',
    required: false,
    hint: 'Small print shown on the label',
  },
  {
    id: 'validFrom',
    label: 'Valid from',
    required: false,
    hint: 'Offer start date, e.g. 2026-09-12 or 12/09/2026',
  },
  {
    id: 'validUntil',
    label: 'Valid until',
    required: false,
    hint: 'Offer end date, e.g. 2026-09-18 or 18/09/2026',
  },
  {
    id: 'multiBuyQty',
    label: 'Multi-buy qty',
    required: false,
    hint: 'Units in the deal (2 or more), e.g. 2 for a 2-for-100 offer',
  },
  {
    id: 'multiBuyPrice',
    label: 'Multi-buy price',
    required: false,
    hint: 'Total deal price for those units, e.g. 100.00',
  },
  {
    id: 'multiBuyLabel',
    label: 'Deal headline',
    required: false,
    hint: 'Overrides the computed text, e.g. "Buy 1 Get 1 Free"',
  },
  {
    id: 'copies',
    label: 'Print copies',
    required: false,
    hint: 'Tags to print for this product, replacing the default, e.g. 3',
  },
];

export interface ParsedCsv {
  headers: string[];
  rows: string[][];
  /** The spreadsheet row (1-based, header and blank lines included) of each row. */
  rowNumbers: number[];
  /** Per row, the columns whose cell was a real number (a workbook or JSON number), not text. */
  numeric?: ReadonlyArray<ReadonlySet<number>> | undefined;
  delimiter: string;
  error: string | null;
}

export type CsvEncoding = 'utf-8' | 'utf-16le' | 'utf-16be' | 'windows-1256' | 'windows-1252';

const ARABIC_LETTER = /[\u0621-\u064A]/;
const LATIN_LETTER = /[A-Za-z]/;

/**
 * Excel's plain "CSV" export uses the Windows code page of the machine, so a
 * file that is not valid UTF-8 is read as Arabic (1256) when that yields
 * Arabic words, and as Western European (1252) otherwise.
 */
export function decodeCsvBytes(buffer: ArrayBuffer): {
  text: string;
  encoding: CsvEncoding;
} {
  const bytes = new Uint8Array(buffer);
  const decode = (encoding: CsvEncoding, fatal = false) =>
    new TextDecoder(encoding, { fatal }).decode(bytes);
  if (bytes[0] === 0xff && bytes[1] === 0xfe) {
    return { text: decode('utf-16le'), encoding: 'utf-16le' };
  }
  if (bytes[0] === 0xfe && bytes[1] === 0xff) {
    return { text: decode('utf-16be'), encoding: 'utf-16be' };
  }
  try {
    return { text: decode('utf-8', true), encoding: 'utf-8' };
  } catch {
    const utf8 = decode('utf-8');
    const invalid = utf8.split('\uFFFD').length - 1;
    // eslint-disable-next-line no-control-regex -- drops ASCII, NUL included, to count the multi-byte letters.
    const valid = utf8.replace(/[\x00-\x7F\uFFFD]/g, '').length;
    if (valid > invalid) return { text: utf8, encoding: 'utf-8' };
  }
  const arabic = decode('windows-1256');
  let arabicPairs = 0;
  let mixedPairs = 0;
  for (let i = 1; i < arabic.length; i += 1) {
    const pair = [arabic[i - 1], arabic[i]];
    const arabicCount = pair.filter((ch) => ARABIC_LETTER.test(ch!)).length;
    if (arabicCount === 2) arabicPairs += 1;
    else if (arabicCount === 1 && pair.some((ch) => LATIN_LETTER.test(ch!))) {
      mixedPairs += 1;
    }
  }
  return arabicPairs > mixedPairs
    ? { text: arabic, encoding: 'windows-1256' }
    : { text: decode('windows-1252'), encoding: 'windows-1252' };
}

const ESCAPED_FORMULA = /^'(?=[=+\-@\t\r])/;

export function parseCsvText(text: string): ParsedCsv {
  try {
    const stripped = text.replace(/^\uFEFF/, '');
    // Guess the delimiter as if blank lines were absent, then keep them in the
    // parse so every row knows its spreadsheet row number.
    const { delimiter } = Papa.parse<string[]>(stripped, {
      skipEmptyLines: 'greedy',
      preview: 1,
    }).meta;
    const result = Papa.parse<string[]>(stripped, { delimiter });
    const quoteError = result.errors.find((error) => error.type === 'Quotes');
    if (quoteError) throw new Error(quoteError.message);
    const records: Array<{ cells: string[]; rowNumber: number }> = [];
    result.data.forEach((row, index) => {
      if (!Array.isArray(row)) return;
      if (row.every((cell) => (cell ?? '').trim() === '')) return;
      records.push({
        cells: row.map((cell) => (cell ?? '').replace(ESCAPED_FORMULA, '')),
        rowNumber: index + 1,
      });
    });
    const headers = (records[0]?.cells ?? []).map((h) => h.trim());
    const data = records.slice(1);
    const error =
      headers.length === 0 ? (result.errors[0]?.message ?? 'The file appears to be empty.') : null;
    return {
      headers,
      rows: data.map((record) => record.cells),
      rowNumbers: data.map((record) => record.rowNumber),
      delimiter: delimiter || ',',
      error,
    };
  } catch (err) {
    return {
      headers: [],
      rows: [],
      rowNumbers: [],
      delimiter: ',',
      error: err instanceof Error ? err.message : 'Could not read the file.',
    };
  }
}

export type ColumnMapping = Partial<Record<ProductField, number>>;

const SYNONYMS: Record<ProductField, string[]> = {
  name: [
    'name',
    'productname',
    'itemname',
    'product',
    'item',
    'title',
    'description',
    'اسم',
    'الاسم',
    'المنتج',
    'منتج',
    'الصنف',
    'صنف',
  ],
  nameAr: [
    'namear',
    'arname',
    'arabicname',
    'namearabic',
    'arabic',
    'الاسمالعربي',
    'اسمعربي',
    'الاسمبالعربية',
  ],
  price: ['price', 'newprice', 'saleprice', 'sellprice', 'sell', 'سعر', 'السعر', 'سعرالبيع'],
  oldPrice: [
    'oldprice',
    'wasprice',
    'was',
    'before',
    'rrp',
    'listprice',
    'original',
    'originalprice',
    'قبل',
    'السعرالقديم',
    'سعرقديم',
  ],
  packQty: [
    'packqty',
    'qty',
    'quantity',
    'weight',
    'netweight',
    'net',
    'وزن',
    'الوزن',
    'الكمية',
    'كمية',
  ],
  unit: ['unit', 'uom', 'وحدة', 'الوحدة'],
  sku: ['sku', 'code', 'ref', 'itemcode', 'كود', 'الكود'],
  barcode: ['barcode', 'ean', 'upc', 'gtin', 'ean13', 'باركود', 'الباركود'],
  category: ['category', 'dept', 'department', 'group', 'فئة', 'الفئة', 'القسم', 'قسم'],
  sizes: ['sizes', 'sizerun', 'size', 'المقاسات', 'مقاسات', 'مقاس'],
  brand: ['brand', 'ماركة', 'الماركة'],
  origin: ['origin', 'country', 'بلد', 'البلد', 'المنشأ', 'بلدالمنشأ'],
  note: ['note', 'notes', 'ملاحظة', 'ملاحظات'],
  validFrom: [
    'validfrom',
    'startdate',
    'offerstart',
    'منتاريخ',
    'صالحمن',
    'تاريخالبدء',
    'بدايةالعرض',
    'يبدأ',
  ],
  validUntil: [
    'validuntil',
    'expiry',
    'enddate',
    'offerend',
    'until',
    'حتى',
    'صالححتى',
    'إلىتاريخ',
    'حتىتاريخ',
    'تاريخالانتهاء',
    'نهايةالعرض',
  ],
  multiBuyQty: [
    'multibuyqty',
    'multibuyquantity',
    'dealqty',
    'dealquantity',
    'offerqty',
    'الكميةالعرض',
    'كميةالعرض',
  ],
  multiBuyPrice: ['multibuyprice', 'dealprice', 'offerprice', 'سعرالعرض', 'سعرالعروض'],
  multiBuyLabel: ['multibuylabel', 'dealheadline', 'deallabel', 'offerlabel', 'عنوانالعرض'],
  copies: [
    'copies',
    'printcopies',
    'printqty',
    'printquantity',
    'qtytoprint',
    'quantitytoprint',
    'copiestoprint',
    'labelstoprint',
    'tagstoprint',
    'copiesperproduct',
    'facings',
    'عددالنسخ',
    'نسخ',
    'النسخ',
    'كميةالطباعة',
    'عددالملصقات',
    'labels',
  ],
};

function normalizeHeader(header: string): string {
  return header
    .trim()
    .toLowerCase()
    .replace(/[\s_]+/g, '');
}

interface HeaderMatch {
  field: ProductField;
  length: number;
}

const MONEY_FIELDS: ReadonlySet<ProductField> = new Set(['price', 'oldPrice', 'multiBuyPrice']);
const MEASURE_FIELDS: ReadonlySet<ProductField> = new Set(['unit', 'packQty']);

function longestMatch(matches: readonly HeaderMatch[]): HeaderMatch | null {
  let best: HeaderMatch | null = null;
  for (const match of matches) {
    if (best === null || match.length > best.length) {
      best = match;
    }
  }
  return best;
}

export function guessMapping(headers: string[]): ColumnMapping {
  const mapping: ColumnMapping = {};
  const usedColumns = new Set<number>();
  const normalized = headers.map(normalizeHeader);

  // Synonyms are listed strongest first, so "Name" beats an earlier
  // "Description" column.
  for (const field of PRODUCT_FIELDS) {
    const synonyms = SYNONYMS[field.id];
    let best: { column: number; rank: number } | null = null;
    for (let i = 0; i < normalized.length; i += 1) {
      if (usedColumns.has(i)) continue;
      const rank = synonyms.indexOf(normalized[i]!);
      if (rank >= 0 && (best === null || rank < best.rank)) {
        best = { column: i, rank };
      }
    }
    if (best !== null) {
      mapping[field.id] = best.column;
      usedColumns.add(best.column);
    }
  }

  // The longest synonym in a header names it. When that field is already
  // taken, another word in the header can still name the column — "RRP Price",
  // "EAN Code", "Name AR" — except a measure next to money: "Unit Price" is a
  // price, not a unit.
  for (let i = 0; i < normalized.length; i += 1) {
    const header = normalized[i];
    if (usedColumns.has(i) || header === '') continue;
    const matches: HeaderMatch[] = [];
    for (const field of PRODUCT_FIELDS) {
      for (const synonym of SYNONYMS[field.id]) {
        if (synonym.length >= 3 && header!.includes(synonym)) {
          matches.push({ field: field.id, length: synonym.length });
        }
      }
    }
    const strongest = longestMatch(matches);
    if (strongest === null) continue;
    const nextToMoney = MONEY_FIELDS.has(strongest.field);
    const chosen =
      mapping[strongest.field] === undefined
        ? strongest
        : longestMatch(
            matches.filter(
              (match) =>
                mapping[match.field] === undefined &&
                !(nextToMoney && MEASURE_FIELDS.has(match.field)),
            ),
          );
    if (chosen !== null) {
      mapping[chosen.field] = i;
      usedColumns.add(i);
    }
  }

  return mapping;
}

export interface RowIssue {
  row: number;
  field: ProductField;
  message: string;
}

export interface ImportResult {
  products: Product[];
  issues: RowIssue[];
  skipped: number;
  /** The file row each product was read from, numbered like RowIssue.row. */
  sourceRows: number[];
}

/**
 * Quantities are plain numbers, not money, so they carry no currency scale —
 * but they arrive with the same comma, dot and Arabic separators as prices.
 */
function parseQuantityInput(raw: string, locale: string): number | null {
  const parts = splitNumberInput(raw, locale);
  if (!parts) return null;
  const value = Number(`${parts.intPart || '0'}.${parts.fracPart || '0'}`);
  if (!Number.isFinite(value)) return null;
  return parts.negative ? -value : value;
}

/**
 * productsToCsv writes amounts as "1250.500": digits, a dot and exactly the
 * currency's decimals. That shape reads as the export wrote it in any locale,
 * so a dinar list round-trips through a German or Moroccan project.
 */
function parseCsvPrice(raw: string, currency: CurrencyCode, locale: string): Minor | null {
  const minorUnits = CURRENCIES[currency].minorUnits;
  const exported = /^(\d+)\.(\d+)$/.exec(raw);
  if (exported && exported[2]!.length === minorUnits) {
    return Number(exported[1]) * 10 ** minorUnits + Number(exported[2]);
  }
  return parsePriceInput(raw, currency, locale);
}

/** Rounded like the editor's field, which also takes 2 items or more. */
function parseDealQty(raw: string, locale: string): number | null {
  const value = parseQuantityInput(raw, locale);
  if (value === null) return null;
  const qty = Math.round(value);
  return qty < MIN_DEAL_QTY ? null : qty;
}

/** A real number cell is written with a dot, whatever the project's locale takes a dot for. */
const NUMBER_CELL_LOCALE = 'en-US';

/** "6.22103E+12": a spreadsheet's number format already rounded the code away. */
const EXPONENT_BARCODE = /^\d+(?:[.,]\d+)?e\+?\d+$/i;

/**
 * Why an imported barcode would print another product's code. A number cell
 * keeps no leading zeros, so a UPC-A or an EAN-8 written as one arrives a digit
 * short, as data digits that would gain a check digit of their own.
 */
function barcodeIssue(barcode: string, numberCell: boolean): string | null {
  if (EXPONENT_BARCODE.test(barcode)) {
    return `Barcode "${barcode}" was cut short by a number format — format the column as text and import again`;
  }
  if (numberCell && (barcode.length === 7 || barcode.length === 11)) {
    return `Barcode "${barcode}" was a number cell and may have lost a leading zero — format the column as text if it is a ${barcode.length === 11 ? 'UPC-A' : 'EAN-8'}`;
  }
  return null;
}

export function buildProducts(
  rows: string[][],
  mapping: ColumnMapping,
  currency: CurrencyCode,
  makeId: () => string,
  locale?: string,
  rowNumbers?: readonly number[],
  numeric?: ParsedCsv['numeric'],
): ImportResult {
  const resolvedLocale = locale ?? CURRENCIES[currency].defaultLocale;
  const products: Product[] = [];
  const issues: RowIssue[] = [];
  const sourceRows: number[] = [];
  let skipped = 0;

  if (mapping.price === undefined) {
    issues.push({
      row: 0,
      field: 'price',
      message: 'No price column is mapped — new products are imported at 0.00',
    });
  }

  rows.forEach((row, index) => {
    const rowNo = rowNumbers?.[index] ?? index + 1;
    const cell = (field: ProductField): string => {
      const column = mapping[field];
      if (column === undefined) return '';
      return (row[column] ?? '').trim();
    };

    const numberCell = (field: ProductField): boolean =>
      numeric?.[index]?.has(mapping[field] ?? -1) === true;
    const localeOf = (field: ProductField): string =>
      numberCell(field) ? NUMBER_CELL_LOCALE : resolvedLocale;

    const name = cell('name');
    if (name === '') {
      skipped += 1;
      return;
    }

    const product: Product = { id: makeId(), name, price: 0 };

    if (mapping.price !== undefined) {
      const raw = cell('price');
      const parsed = raw === '' ? null : parseCsvPrice(raw, currency, localeOf('price'));
      if (parsed === null) {
        issues.push({
          row: rowNo,
          field: 'price',
          message: raw === '' ? 'Missing price' : `Could not read price "${raw}"`,
        });
      } else {
        product.price = parsed;
      }
    }

    const oldRaw = cell('oldPrice');
    if (oldRaw !== '') {
      const parsed = parseCsvPrice(oldRaw, currency, localeOf('oldPrice'));
      if (parsed === null) {
        issues.push({
          row: rowNo,
          field: 'oldPrice',
          message: `Could not read was price "${oldRaw}"`,
        });
      } else {
        product.oldPrice = parsed;
      }
    }

    const qtyRaw = cell('packQty');
    if (qtyRaw !== '') {
      const qty = parseQuantityInput(qtyRaw, localeOf('packQty'));
      if (qty !== null && qty > 0) {
        product.packQty = qty;
      } else {
        issues.push({
          row: rowNo,
          field: 'packQty',
          message: `Could not read quantity "${qtyRaw}"`,
        });
      }
    }

    const unitRaw = cell('unit');
    if (unitRaw !== '') {
      const unit = normalizeUnit(unitRaw);
      if (unit === undefined) {
        issues.push({
          row: rowNo,
          field: 'unit',
          message: `Unknown unit "${unitRaw}"`,
        });
      } else {
        product.unit = unit;
      }
    }

    const nameAr = cell('nameAr');
    if (nameAr !== '') product.nameAr = nameAr;

    const sku = toWesternDigits(cell('sku'));
    if (sku !== '') product.sku = sku;

    const barcode = toWesternDigits(cell('barcode')).replace(/[\s-]/g, '');
    const issue = barcode === '' ? null : barcodeIssue(barcode, numberCell('barcode'));
    if (issue) issues.push({ row: rowNo, field: 'barcode', message: issue });
    if (barcode !== '' && !EXPONENT_BARCODE.test(barcode)) product.barcode = barcode;

    const category = cell('category');
    if (category !== '') product.category = category;

    const sizesRaw = cell('sizes');
    if (sizesRaw !== '') {
      const sizes = sizesRaw
        .split(/[/,;|]/)
        .map((s) => s.trim())
        .filter((s) => s !== '');
      if (sizes.length > 0) product.sizes = sizes;
    }

    const brand = cell('brand');
    if (brand !== '') product.brand = brand;

    const origin = cell('origin');
    if (origin !== '') product.origin = origin;

    const note = cell('note');
    if (note !== '') product.note = note;

    const validFrom = cell('validFrom');
    if (validFrom !== '') product.validFrom = parseDateText(validFrom, resolvedLocale) ?? validFrom;

    const validUntil = cell('validUntil');
    if (validUntil !== '')
      product.validUntil = parseDateText(validUntil, resolvedLocale) ?? validUntil;

    const dealQtyRaw = cell('multiBuyQty');
    const dealPriceRaw = cell('multiBuyPrice');
    if (dealQtyRaw !== '' || dealPriceRaw !== '') {
      const qty = dealQtyRaw === '' ? null : parseDealQty(dealQtyRaw, localeOf('multiBuyQty'));
      const dealPrice =
        dealPriceRaw === ''
          ? null
          : parseCsvPrice(dealPriceRaw, currency, localeOf('multiBuyPrice'));

      if (dealQtyRaw !== '' && qty === null) {
        issues.push({
          row: rowNo,
          field: 'multiBuyQty',
          message:
            parseQuantityInput(dealQtyRaw, localeOf('multiBuyQty')) === null
              ? `Could not read multi-buy quantity "${dealQtyRaw}"`
              : `Multi-buy quantity must be ${MIN_DEAL_QTY} or more, not "${dealQtyRaw}"`,
        });
      }
      if (dealPriceRaw !== '' && dealPrice === null) {
        issues.push({
          row: rowNo,
          field: 'multiBuyPrice',
          message: `Could not read multi-buy price "${dealPriceRaw}"`,
        });
      }

      if (qty !== null && dealPrice !== null) {
        const dealLabel = cell('multiBuyLabel');
        product.multiBuy = dealLabel
          ? { qty, price: dealPrice, label: dealLabel }
          : { qty, price: dealPrice };
      } else if (dealQtyRaw !== '' && dealPriceRaw === '') {
        issues.push({
          row: rowNo,
          field: 'multiBuyPrice',
          message: 'Multi-buy quantity without a deal price',
        });
      } else if (dealPriceRaw !== '' && dealQtyRaw === '') {
        issues.push({
          row: rowNo,
          field: 'multiBuyQty',
          message: 'Multi-buy price without a deal quantity',
        });
      }
    }

    const copiesRaw = cell('copies');
    if (copiesRaw !== '') {
      const copies = parseQuantityInput(copiesRaw, localeOf('copies'));
      if (isPrintCopies(copies)) {
        product.copies = copies;
      } else {
        issues.push({
          row: rowNo,
          field: 'copies',
          message: `Print copies must be a whole number from 1 to ${MAX_PRINT_COPIES}, not "${copiesRaw}"`,
        });
      }
    }

    products.push(product);
    sourceRows.push(rowNo);
  });

  return { products, issues, skipped, sourceRows };
}

function minorToDecimal(minor: number, minorUnits: number): string {
  const sign = minor < 0 ? '-' : '';
  const abs = Math.abs(Math.round(minor));
  const scale = 10 ** minorUnits;
  const whole = Math.floor(abs / scale);
  if (minorUnits === 0) return `${sign}${whole}`;
  const frac = String(abs % scale).padStart(minorUnits, '0');
  return `${sign}${whole}.${frac}`;
}

export function productsToCsv(products: Product[], currency: CurrencyCode): string {
  const minorUnits = CURRENCIES[currency].minorUnits;
  const fields = PRODUCT_FIELDS.map((f) => f.id);
  const data = products.map((product) =>
    fields.map((id) => {
      switch (id) {
        case 'price':
          return minorToDecimal(product.price, minorUnits);
        case 'oldPrice':
          return product.oldPrice === undefined ? '' : minorToDecimal(product.oldPrice, minorUnits);
        case 'packQty':
          return product.packQty === undefined ? '' : String(product.packQty);
        case 'multiBuyQty':
          return product.multiBuy === undefined ? '' : String(product.multiBuy.qty);
        case 'multiBuyPrice':
          return product.multiBuy === undefined
            ? ''
            : minorToDecimal(product.multiBuy.price, minorUnits);
        case 'multiBuyLabel':
          return product.multiBuy?.label ?? '';
        case 'sizes':
          return product.sizes === undefined ? '' : product.sizes.join('/');
        case 'copies':
          return product.copies === undefined ? '' : String(product.copies);
        default:
          return product[id] ?? '';
      }
    }),
  );
  return Papa.unparse(
    { fields, data },
    // PapaParse's own pattern is anchored at the end without the s flag, so it
    // misses formula cells that span several lines.
    { newline: '\n', escapeFormulae: /^[=+\-@\t\r]/ },
  );
}

export const SAMPLE_CSV = `Name,Arabic Name,Price,Was Price,Qty,Unit,Barcode,Category,Sizes,Brand,Origin
Basmati Rice 5kg,أرز بسمتي,289.95,325.00,5,kg,6221031234569,Grocery,,Golden Field,India
Sunflower Oil 1.5L,زيت عباد الشمس,164.99,180.00,1.5,l,6221032345677,Grocery,,Crystal,Egypt
White Cheese 500g,جبنة بيضاء,95.00,,500,g,6221033456785,Dairy,,Domty,Egypt
Whole Milk 1L,حليب كامل الدسم,38.50,42.00,1,l,6221034567893,Dairy,,Juhayna,Egypt
Eggs Tray of 30,طبق بيض ٣٠ بيضة,155.00,,30,pc,6221035678901,Grocery,,,Egypt
Instant Coffee 200g,قهوة سريعة التحضير,210.00,245.00,200,g,6221036789019,Beverages,,Nescafe,
Men Cotton T-Shirt,تيشيرت رجالي قطن,349.00,499.00,,,6291041500213,Clothing,S/M/L/XL,Town Team,Egypt
Women Denim Jeans,بنطلون جينز نسائي,799.00,999.00,,,6291042600318,Clothing,36/38/40/42,Ravin,Egypt
Kids Hoodie,هودي أطفال,459.00,,,,6291043700413,Clothing,4/6/8/10,Andora,Egypt
Sports Socks 3-Pack,شرابات رياضية,120.00,150.00,3,pack,6291044800518,Clothing,,,
Leather Belt,حزام جلد طبيعي,275.00,,,,6291045900613,Accessories,,,Egypt
Summer Dress,فستان صيفي,650.00,850.00,,,6291046000718,Clothing,S/M/L,Mobaco,Egypt
`;
