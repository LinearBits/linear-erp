import { csvCell } from '@linearbits/shared/csv';
import { localIsoDay } from './days';
import { formatFieldValue, type ErpEntityField, type ErpRecord } from './entity';

const PLAIN_NUMBER_RE = /^-?\d+(?:\.\d+)?(?:e[+-]?\d+)?$/i;
const FORMULA_LEAD_RE = /^\s*[=+\-@]/;

function tsvCell(value: string | number | null | undefined): string {
  if (value === null || value === undefined) return '';
  const collapsed = String(value).replace(/[\t\r\n]+/g, ' ');
  if (PLAIN_NUMBER_RE.test(collapsed)) return collapsed;
  return FORMULA_LEAD_RE.test(collapsed) ? `'${collapsed}` : collapsed;
}

/** RFC 4180 CSV: every cell quoted when it holds a comma, quote, or line break. */
export function toCsv(
  header: readonly string[],
  rows: readonly (readonly (string | number | null | undefined)[])[],
): string {
  return [header, ...rows].map((row) => row.map(csvCell).join(',')).join('\r\n');
}

/** Tab-separated export with spreadsheet formula-injection neutralization and tab/newline collapsing. */
export function toTsv(
  header: readonly string[],
  rows: readonly (readonly (string | number | null | undefined)[])[],
): string {
  return [header, ...rows].map((row) => row.map(tsvCell).join('\t')).join('\r\n');
}

const NUMERIC_TYPES = new Set(['number', 'integer', 'money', 'percent']);

/**
 * A record's cell for an export: amounts and counts as plain numbers a
 * spreadsheet can sum (a formatted "-1,234.50" would be read as a formula
 * lead and quoted as text), everything else as the list shows it.
 */
export function csvFieldValue(
  field: ErpEntityField,
  record: ErpRecord,
  context?: Parameters<typeof formatFieldValue>[2],
): string | number {
  const raw = record[field.key];
  if (NUMERIC_TYPES.has(field.type) && raw !== null && raw !== undefined && raw !== '') {
    const text = String(raw).trim();
    if (!/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(text)) return text;
    const n = Number(text);
    if (!Number.isFinite(n) || (Number.isInteger(n) && !Number.isSafeInteger(n))) return text;
    return n;
  }
  return formatFieldValue(field, record, context);
}

/** `Sales orders` + date → `sales-orders-2026-11-28.csv`. */
export function csvFileName(title: string, now: Date = new Date()): string {
  const slug =
    title
      .toLowerCase()
      .replace(/[^\p{L}\p{M}\p{N}]+/gu, '-')
      .replace(/^-+|-+$/g, '') || 'export';
  return `${slug}-${localIsoDay(now)}.csv`;
}
