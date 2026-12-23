import type { ImportField } from './importCatalog';

/**
 * From a parsed CSV to the records the import sends: which column feeds each
 * field (matched by name, label or a common alias), each cell typed, and the
 * rows that cannot go in, by their line in the file.
 */

/** Field key → column index; a field without a column is left out. */
export type ColumnMapping = Readonly<Record<string, number>>;

/** A header as the matcher compares it: lowercase words, brackets dropped. */
export function normalizeHeader(header: string): string {
  return header
    .toLowerCase()
    .replace(/\(.*?\)/g, ' ')
    .replace(/[^\p{L}\p{M}\p{N}%]+/gu, ' ')
    .trim();
}

/** Each field mapped to the first unclaimed column whose header names it. */
export function autoMap(headers: readonly string[], fields: readonly ImportField[]): ColumnMapping {
  const normalized = headers.map(normalizeHeader);
  const taken = new Set<number>();
  const out: Record<string, number> = {};
  for (const field of fields) {
    const names = [field.key, field.label, ...(field.aliases ?? [])].map(normalizeHeader);
    const index = normalized.findIndex((h, i) => !taken.has(i) && h !== '' && names.includes(h));
    if (index !== -1) {
      out[field.key] = index;
      taken.add(index);
    }
  }
  return out;
}

export interface RowIssue {
  /** Line in the file (the header is line 1). */
  readonly line: number;
  readonly message: string;
}

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const DAY = /^(\d{4})-(\d{2})-(\d{2})$/;

/**
 * "1,234.50", "1.234,50", "2,5", "1 234" and "EGP 12" → numbers; null when it
 * is not one. With both marks, the last is the decimal; a lone comma is a
 * thousands mark only before exactly three digits.
 */
export function parseNumber(raw: string): number | null {
  const source = raw
    .trim()
    .replace(/[٠-٩۰-۹]/g, (digit) => String(digit.charCodeAt(0) & 15))
    .replace(/٫/g, '.')
    .replace(/٬/g, ',')
    .replace(/−/g, '-');
  const accounting = source.startsWith('(') && source.endsWith(')');
  const amount = accounting ? source.slice(1, -1).trim() : source;
  let text = amount;
  const leading = /^[+-]/.exec(text)?.[0];
  if (leading) text = text.slice(1).trimStart();
  const currency = /^(?:\p{Sc}|EGP|USD|EUR|GBP|SAR|AED)/iu.exec(text)?.[0];
  if (currency) text = text.slice(currency.length).trimStart();
  else text = text.replace(/(?:\p{Sc}|EGP|USD|EUR|GBP|SAR|AED)$/iu, '').trimEnd();
  const trailing = /^[+-]/.exec(text)?.[0];
  if (trailing) text = text.slice(1).trimStart();
  if ((leading && trailing) || (accounting && (leading || trailing))) return null;
  if (/[ \u00a0\u202f]/.test(text)) {
    if (!/^\d{1,3}(?:[ \u00a0\u202f]\d{3})+(?:[.,]\d+)?$/.test(text)) return null;
    text = text.replace(/[ \u00a0\u202f]/g, '').replace(',', '.');
  } else if (/^\d{1,3}(?:,\d{3})+(?:\.\d+)?$/.test(text)) {
    text = text.replace(/,/g, '');
  } else if (
    /^\d{1,3}(?:\.\d{3})+(?:,\d+)?$/.test(text) &&
    (text.includes(',') || text.split('.').length > 2)
  ) {
    text = text.replace(/\./g, '').replace(',', '.');
  } else if (/^(?:\d+|\d*[.,]\d+)$/.test(text)) {
    text = text.replace(',', '.');
  } else return null;
  const n = Number(text);
  if (!Number.isFinite(n)) return null;
  if (Number.isInteger(n) && (!Number.isSafeInteger(n) || /\.\d*[1-9]/.test(text))) return null;
  return accounting || (leading || trailing) === '-' ? -n : n;
}

/** A cell typed for its field; `undefined` when empty. Throws the sentence to show. */
export function coerceCell(field: ImportField, raw: string): unknown {
  const text = raw.trim();
  if (!text) return undefined;
  switch (field.type) {
    case 'number': {
      const n = parseNumber(text);
      if (n === null) throw new Error(`${field.label} "${text}" is not a number.`);
      return n;
    }
    case 'integer': {
      const n = parseNumber(text);
      if (n === null || !Number.isSafeInteger(n))
        throw new Error(`${field.label} "${text}" is not a whole number.`);
      return n;
    }
    case 'email':
      if (!EMAIL.test(text)) throw new Error(`${field.label} "${text}" is not an email address.`);
      return text;
    case 'date': {
      const m = DAY.exec(text);
      const valid =
        m &&
        !Number.isNaN(Date.parse(`${text}T00:00:00Z`)) &&
        new Date(`${text}T00:00:00Z`).getUTCDate() === Number(m[3]);
      if (!valid) throw new Error(`${field.label} "${text}" is not a date like 2026-01-31.`);
      return text;
    }
    case 'choice': {
      const value = field.choiceOf?.(text);
      if (value === undefined)
        throw new Error(
          `${field.label} "${text}" is not one of: ${(field.choices ?? []).join(', ')}.`,
        );
      return value;
    }
    default:
      return text;
  }
}

export interface ImportPlan {
  readonly records: readonly Record<string, unknown>[];
  /** File line of each record, for naming a row the server refuses. */
  readonly lines: readonly number[];
  readonly issues: readonly RowIssue[];
}

/** The file column a field takes its value from, or null when it is left empty. */
export function mappedColumn(mapping: ColumnMapping, key: string): number | null {
  const column = mapping[key];
  return column === undefined || !Number.isSafeInteger(column) || column < 0 ? null : column;
}

/** `fileLines` is each row's line in the file; without it rows are numbered from line 2. */
export function buildImport(
  rows: readonly (readonly string[])[],
  fields: readonly ImportField[],
  mapping: ColumnMapping,
  fileLines?: readonly number[],
): ImportPlan {
  const records: Record<string, unknown>[] = [];
  const lines: number[] = [];
  const issues: RowIssue[] = [];
  rows.forEach((row, index) => {
    const line = fileLines?.[index] ?? index + 2;
    const record: Record<string, unknown> = {};
    const problems: string[] = [];
    for (const field of fields) {
      const column = mappedColumn(mapping, field.key);
      const raw = column === null ? '' : (row[column] ?? '');
      try {
        const value = coerceCell(field, raw);
        if (value !== undefined) record[field.key] = value;
        else if (field.required) problems.push(`${field.label} is empty.`);
      } catch (err) {
        problems.push(err instanceof Error ? err.message : String(err));
      }
    }
    if (problems.length) issues.push({ line, message: problems.join(' ') });
    else {
      records.push(record);
      lines.push(line);
    }
  });
  return { records, lines, issues };
}

/** Required fields without a column: the import cannot start until they have one. */
export function unmappedRequired(
  fields: readonly ImportField[],
  mapping: ColumnMapping,
): ImportField[] {
  return fields.filter((f) => f.required && mappedColumn(mapping, f.key) === null);
}

export function chunk<T>(items: readonly T[], size: number): T[][] {
  if (!Number.isSafeInteger(size) || size < 1) throw new RangeError('Invalid batch size.');
  const out: T[][] = [];
  for (let i = 0; i < items.length; i += size) out.push(items.slice(i, i + size));
  return out;
}

/** A template file: the headers and one example row. */
export function templateRows(fields: readonly ImportField[]): string[][] {
  return [fields.map((f) => f.label), fields.map((f) => f.example ?? '')];
}
