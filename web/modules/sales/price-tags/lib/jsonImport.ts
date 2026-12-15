import { formatCount } from '@erp/kit/format';
import type { ParsedCsv } from './csvImport';
import { PRODUCT_FIELDS } from './csvImport';
import { numberCellText, tableToParsed, type ImportTable } from './importTable';
import { CURRENCIES } from './pricing';
import { moneyCellValue } from './xlsxExport';

const MAX_JSON_BYTES = 10 * 1024 * 1024;
const MAX_JSON_ROWS = 50_000;
const MAX_JSON_COLUMNS = 256;

export class JsonProblem extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'JsonProblem';
  }
}

const NOT_A_LIST =
  'That JSON file isn’t a list of products. It needs an array of products, or a “products” list inside an object.';

/** Keys that would reach an object's prototype; never used as a column. */
const UNSAFE_KEYS = new Set(['__proto__', 'constructor', 'prototype']);

const FIELD_IDS = new Set<string>(PRODUCT_FIELDS.map((field) => field.id));

const MONEY_KEYS = new Set(['price', 'oldPrice', 'multiBuyPrice']);

type Json = unknown;

function isPlainObject(value: Json): value is Record<string, Json> {
  return (
    typeof value === 'object' &&
    value !== null &&
    !Array.isArray(value) &&
    Object.prototype.toString.call(value) === '[object Object]'
  );
}

/** The list of rows inside whatever shape the file arrived in. */
function findRows(parsed: Json): Json[] | null {
  if (Array.isArray(parsed)) return parsed;
  if (!isPlainObject(parsed)) return null;
  // A whole PriceTag project file: its products are a list too.
  const project = parsed.project;
  if (isPlainObject(project)) {
    const inner = findRows(project);
    if (inner) return inner;
  }
  for (const key of ['products', 'items', 'rows', 'data']) {
    const value = parsed[key];
    if (Array.isArray(value)) return value;
    if (isPlainObject(value)) return Object.values(value);
  }
  return null;
}

/**
 * A project file keeps its amounts in minor units, where a price list writes
 * decimals. Null when the rows are not a project's products.
 */
function projectMinorUnits(parsed: Json): number | null {
  if (!isPlainObject(parsed) || !isPlainObject(parsed.project)) return null;
  if (findRows(parsed.project) === null) return null;
  const settings = parsed.project.settings;
  const currency = isPlainObject(settings) ? settings.currency : undefined;
  const known = typeof currency === 'string' && Object.hasOwn(CURRENCIES, currency);
  return known ? CURRENCIES[currency as keyof typeof CURRENCIES].minorUnits : 2;
}

/** `multiBuy.qty` is the field `multiBuyQty`, so our own files map themselves. */
function joinKey(parent: string, child: string): string {
  const camel = `${parent}${child.charAt(0).toUpperCase()}${child.slice(1)}`;
  return FIELD_IDS.has(camel) ? camel : `${parent}.${child}`;
}

function scalarText(value: Json): string | null {
  if (typeof value === 'string') return value;
  if (typeof value === 'number') return numberCellText(value);
  if (typeof value === 'boolean') return value ? 'TRUE' : 'FALSE';
  if (value === null || value === undefined) return '';
  return null;
}

/** Sizes and other string lists read the way the CSV import writes them. */
function listText(value: Json[]): string {
  const parts: string[] = [];
  for (const entry of value) {
    const text = scalarText(entry);
    if (text === null || text === '') continue;
    parts.push(text);
  }
  return parts.join('/');
}

/**
 * One product object as `column → text`, flattened one level deep. The
 * columns a JSON number filled are added to `numbers`.
 */
function flattenRow(
  row: Record<string, Json>,
  minorUnits: number | null,
  numbers: Set<string>,
): Map<string, string> {
  const cells = new Map<string, string>();
  const cellText = (key: string, value: Json): string | null => {
    if (typeof value === 'number' && Number.isFinite(value)) numbers.add(key);
    return minorUnits !== null && typeof value === 'number' && MONEY_KEYS.has(key)
      ? moneyCellValue(value, minorUnits)
      : scalarText(value);
  };
  for (const [key, value] of Object.entries(row)) {
    if (UNSAFE_KEYS.has(key) || key === '') continue;
    const scalar = cellText(key, value);
    if (scalar !== null) {
      cells.set(key, scalar);
      continue;
    }
    if (Array.isArray(value)) {
      cells.set(key, listText(value));
      continue;
    }
    if (!isPlainObject(value)) continue;
    for (const [innerKey, innerValue] of Object.entries(value)) {
      if (UNSAFE_KEYS.has(innerKey) || innerKey === '') continue;
      const joined = joinKey(key, innerKey);
      const inner = cellText(joined, innerValue);
      if (inner === null) continue;
      cells.set(joined, inner);
    }
  }
  return cells;
}

function columnsOf(headers: readonly string[], keys: ReadonlySet<string>): Set<number> {
  return new Set(headers.flatMap((key, column) => (keys.has(key) ? [column] : [])));
}

/**
 * Reads a JSON price list into the header/rows shape the mapping step already
 * works on. Columns are the union of the keys, in the order they first appear,
 * so a file whose later rows carry more fields still maps every one of them.
 */
export function parseProductsJson(text: string): ParsedCsv {
  if (text.length > MAX_JSON_BYTES) {
    throw new JsonProblem('That file is over 10 MB — split it into smaller price lists.');
  }
  let parsed: Json;
  try {
    // Notepad and Excel leave a byte order mark, which JSON.parse refuses.
    parsed = JSON.parse(text.replace(/^\uFEFF/, '')) as Json;
  } catch (cause) {
    // Very deep nesting throws a RangeError rather than a syntax error.
    throw new JsonProblem(
      cause instanceof RangeError
        ? 'That JSON file is nested too deeply to read.'
        : 'That file isn’t valid JSON. Check it opens in a text editor and try again.',
    );
  }
  const list = findRows(parsed);
  if (list === null) throw new JsonProblem(NOT_A_LIST);
  if (list.length > MAX_JSON_ROWS) {
    throw new JsonProblem(
      `That file holds ${formatCount(list.length)} products — split it into smaller price lists.`,
    );
  }

  const minorUnits = projectMinorUnits(parsed);
  const headers: string[] = [];
  const seen = new Set<string>();
  const rows: Array<Map<string, string>> = [];
  const numbers: Array<Set<string>> = [];
  for (const entry of list) {
    if (!isPlainObject(entry)) continue;
    numbers.push(new Set());
    const cells = flattenRow(entry, minorUnits, numbers.at(-1)!);
    for (const key of cells.keys()) {
      if (seen.has(key) || headers.length >= MAX_JSON_COLUMNS) continue;
      seen.add(key);
      headers.push(key);
    }
    rows.push(cells);
  }
  if (headers.length === 0) throw new JsonProblem(NOT_A_LIST);

  const table: ImportTable = {
    rows: [headers, ...rows.map((cells) => headers.map((key) => cells.get(key) ?? ''))],
    // Row 1 is the header, so the first product is row 2, as in a spreadsheet.
    rowNumbers: rows.map((_, index) => index + 2),
    numeric: [new Set<number>(), ...numbers.map((keys) => columnsOf(headers, keys))],
  };
  table.rowNumbers.unshift(1);
  return tableToParsed(table, 'That JSON file has no products to import.');
}
