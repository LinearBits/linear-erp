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
import { PRODUCT_FIELDS, SAMPLE_CSV, SYNONYMS, type ProductField } from './csvSchema';

export { PRODUCT_FIELDS, SAMPLE_CSV };
export type { ProductField };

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
