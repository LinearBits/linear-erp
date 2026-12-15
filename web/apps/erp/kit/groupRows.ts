import type { ErpEntityField, ErpEntitySurface, ErpRecord } from '@erp/kit/entity';
import { columnTotals, type ColumnTotal } from './entityViews';
import { formatMoneyTotal } from './format';

const GROUPABLE_TYPES = new Set(['enum', 'boolean', 'ref']);

/** Fields suitable for client/page-level grouping in an entity list. */
export function groupableFields(surface: ErpEntitySurface): readonly ErpEntityField[] {
  return surface.fields.filter(
    (field) => field.column === true && GROUPABLE_TYPES.has(field.type),
  );
}

export interface EntityRowGroup {
  readonly key: string;
  readonly label: string;
  readonly rows: readonly ErpRecord[];
  readonly totals: readonly ColumnTotal[];
}

/**
 * Buckets `rows` by `field`, keeping stable first-seen order and computing
 * per-group currency/quantity subtotals across `shownFields`.
 */
export function groupRecordsByField(
  rows: readonly ErpRecord[],
  field: ErpEntityField,
  labelForValue: (record: ErpRecord) => string,
  shownFields: readonly ErpEntityField[],
  fallbackCurrency?: string | undefined,
): readonly EntityRowGroup[] {
  const buckets = new Map<string, { label: string; rows: ErpRecord[] }>();
  for (const row of rows) {
    const raw = row[field.key];
    const key =
      raw === null || raw === undefined || raw === ''
        ? '__empty__'
        : String(raw);
    const existing = buckets.get(key);
    if (existing) {
      existing.rows.push(row);
    } else {
      const label = key === '__empty__' ? `No ${field.label.toLowerCase()}` : labelForValue(row) || key;
      buckets.set(key, { label, rows: [row] });
    }
  }
  return [...buckets.entries()].map(([key, bucket]) => ({
    key,
    label: bucket.label,
    rows: bucket.rows,
    totals: columnTotals(shownFields, bucket.rows, fallbackCurrency),
  }));
}

export function formatGroupSubtotal(
  totals: readonly ColumnTotal[],
  field: ErpEntityField,
  fallbackCurrency?: string | undefined,
): string | null {
  const match = totals.find((t) => t.key === field.key);
  if (!match) return null;
  return match.sums
    .map((sum) =>
      field.type === 'money'
        ? formatMoneyTotal(sum.value, sum.currency || fallbackCurrency)
        : sum.value.toLocaleString(undefined, { maximumFractionDigits: 8 }),
    )
    .join(' · ');
}
