import { erpModulePath } from '@erp/erpPaths';
import { addDays, isoDayOf, localDayOf, localDayStart } from '@erp/kit/days';
import { humanize } from '@erp/kit/entity';
import { monthLabel } from '@erp/kit/format';
import type { PivotDimension, PivotEntity } from './pivotCatalog';

/**
 * The pivot report builder (linear-erp `/reports/pivot`): pick a record type
 * from the catalog (`pivotCatalog.ts`), a row field, an optional column field
 * and a measure; the records of the chosen period are grouped in the browser.
 */

/* ── Period ─────────────────────────────────────────────────────────────── */

export const PIVOT_PERIODS = [
  { value: '30d', label: '30 days', days: 30 },
  { value: '90d', label: '90 days', days: 90 },
  { value: '12m', label: '12 months', days: 365 },
  { value: 'all', label: 'All time', days: 0 },
] as const;

export type PivotPeriod = (typeof PIVOT_PERIODS)[number]['value'];

export const DEFAULT_PIVOT_PERIOD: PivotPeriod = '90d';

export function isPivotPeriod(value: unknown): value is PivotPeriod {
  return PIVOT_PERIODS.some((p) => p.value === value);
}

/** The first company day of a period ending `today`; null for all time. */
export function periodFirstDay(period: PivotPeriod, today: string): string | null {
  const days = PIVOT_PERIODS.find((p) => p.value === period)?.days ?? 0;
  return days > 0 ? addDays(today, -(days - 1)) : null;
}

/**
 * The list filter for a period on the entity's date field; empty for all
 * time. `today` is the company's day. A calendar-day field takes the first day
 * as written. A moment field holds either a moment (its day is the company's)
 * or a picked day kept as midnight UTC, so the bound is the earlier of the two
 * starts and `inPeriod` drops the records of the day before.
 */
export function periodFilter(
  entity: PivotEntity,
  period: PivotPeriod,
  today: string,
): Record<string, unknown> {
  const first = periodFirstDay(period, today);
  if (!first) return {};
  if (entity.dateIsDay) return { [entity.dateField]: { $gte: first } };
  const companyStart = localDayStart(first);
  const utcStart = `${first}T00:00:00.000Z`;
  return { [entity.dateField]: { $gte: companyStart < utcStart ? companyStart : utcStart } };
}

/** The records whose date falls on a company day of the period. */
export function inPeriod<R extends Row>(
  records: readonly R[],
  entity: PivotEntity,
  period: PivotPeriod,
  today: string,
): readonly R[] {
  const first = periodFirstDay(period, today);
  if (!first) return records;
  return records.filter((record) => {
    const day = recordDay(record[entity.dateField]);
    return day !== null && day >= first;
  });
}

const UTC_MIDNIGHT = /T00:00(:00(\.0+)?)?(Z|[+-]00:?00)$/;

/**
 * The company day a record's date falls on. A moment kept as midnight UTC is a
 * day picked in a date field and is that day wherever the company is, as the
 * server's reports read it; any other moment is its day in the company's zone.
 */
export function recordDay(value: unknown): string | null {
  if (typeof value === 'string' && UTC_MIDNIGHT.test(value)) return isoDayOf(value);
  return localDayOf(value);
}

/* ── Measure ───────────────────────────────────────────────────────────── */

type PivotAggregate = 'count' | 'sum' | 'avg';

export interface PivotMeasure {
  readonly aggregate: PivotAggregate;
  /** The numeric field; unused for a count. */
  readonly field: string | null;
}

/** `count`, `sum:total`, `avg:total` — the URL form of a measure. */
export function parseMeasure(raw: string | null, entity: PivotEntity): PivotMeasure {
  const [aggregate, field] = (raw ?? '').split(':');
  if (
    (aggregate === 'sum' || aggregate === 'avg') &&
    entity.measures.some((m) => m.field === field)
  ) {
    return { aggregate, field: field ?? null };
  }
  return { aggregate: 'count', field: null };
}

export function measureToken(measure: PivotMeasure): string {
  return measure.aggregate === 'count' || !measure.field
    ? 'count'
    : `${measure.aggregate}:${measure.field}`;
}

export function measureLabel(measure: PivotMeasure, entity: PivotEntity): string {
  if (measure.aggregate === 'count' || !measure.field)
    return `Number of ${entity.label.toLowerCase()}`;
  const label = entity.measures.find((m) => m.field === measure.field)?.label ?? measure.field;
  return measure.aggregate === 'avg'
    ? `Average ${label.toLowerCase()}`
    : `Total ${label.toLowerCase()}`;
}

export function measureIsMoney(measure: PivotMeasure, entity: PivotEntity): boolean {
  return (
    measure.aggregate !== 'count' &&
    entity.measures.some((m) => m.field === measure.field && m.money === true)
  );
}

/* ── What is counted ───────────────────────────────────────────────────── */

type Row = Readonly<Record<string, unknown>>;

const fieldText = (row: Row, field: string): string => {
  const value = row[field];
  return typeof value === 'string' ? value.trim() : '';
};

const grouped = (field: string, dims: readonly (PivotDimension | null | undefined)[]) =>
  dims.some((d) => d?.field === field);

/**
 * The records the pivot adds up: the entity's counted ones (no voided or
 * draft records) unless the pivot groups by their status, which then shows
 * them apart. `note` says what was left out, when anything was.
 */
export function countedRecords(
  records: readonly Row[],
  entity: PivotEntity,
  dims: readonly (PivotDimension | null | undefined)[],
): { readonly records: readonly Row[]; readonly note: string | null } {
  const counted = entity.counted;
  if (!counted || grouped(counted.field, dims)) return { records, note: null };
  const keep = new Set(counted.values);
  const kept = records.filter((row) => keep.has(fieldText(row, counted.field).toLowerCase()));
  const left = records.length - kept.length;
  return {
    records: kept,
    note: left > 0 ? `${counted.note} ${left} ${left === 1 ? 'is' : 'are'} not counted.` : null,
  };
}

/**
 * Why a money total adds up unlike things (invoices with credit notes and
 * bills, money in with money out), or null when the pivot keeps them apart
 * or the records are all of one kind.
 */
export function kindNote(
  records: readonly Row[],
  entity: PivotEntity,
  measure: PivotMeasure,
  dims: readonly (PivotDimension | null | undefined)[],
): string | null {
  const kind = entity.kind;
  if (!kind || !measureIsMoney(measure, entity) || grouped(kind.field, dims)) return null;
  const kinds = new Set(records.map((row) => fieldText(row, kind.field).toLowerCase()));
  if (kinds.size < 2) return null;
  const field = entity.dimensions.find((d) => d.field === kind.field)?.label ?? kind.field;
  return `This adds ${kind.label} together. Group by ${field.toLowerCase()} to tell them apart.`;
}

/** The currencies the records' amounts are in (`fallback` for a record that names none), sorted. */
export function recordCurrencies(
  records: readonly Row[],
  entity: PivotEntity,
  fallback: string | undefined,
): string[] {
  const field = entity.currencyField;
  const codes = new Set<string>();
  for (const row of records) {
    const code = (field ? fieldText(row, field).toUpperCase() : '') || fallback;
    if (code) codes.add(code);
  }
  return [...codes].sort();
}

/** The currency money figures are written in: the records' one currency, none when they mix. */
export function pivotCurrency(
  currencies: readonly string[],
  fallback: string | undefined,
): string | undefined {
  if (currencies.length === 0) return fallback;
  return currencies.length === 1 ? currencies[0] : undefined;
}

/** A warning when a money pivot adds amounts in different currencies, or null. */
export function currencyNote(
  currencies: readonly string[],
  entity: PivotEntity,
  measure: PivotMeasure,
  dims: readonly (PivotDimension | null | undefined)[],
): string | null {
  if (currencies.length < 2 || !measureIsMoney(measure, entity)) return null;
  const list = currencies.join(', ');
  const field = entity.currencyField;
  if (field && grouped(field, dims)) {
    return `Amounts are in ${list}. Each currency group keeps its own; totals across them add the amounts as they are, without conversion.`;
  }
  return `These amounts are in ${list} and are added as they are, without conversion.${field ? ' Group by currency to keep them apart.' : ''}`;
}

/* ── Engine ────────────────────────────────────────────────────────────── */

export const BLANK_KEY = '\u0000blank';
export const OTHER_KEY = '\u0000other';

/** A row's bucket for a dimension: a stable key and the label shown. */
export function bucketOf(row: Row, dimension: PivotDimension): { key: string; label: string } {
  const value = row[dimension.field];
  switch (dimension.kind) {
    case 'month':
    case 'year': {
      const day = recordDay(value);
      if (!day) return { key: BLANK_KEY, label: '(no date)' };
      if (dimension.kind === 'year') return { key: day.slice(0, 4), label: day.slice(0, 4) };
      const key = day.slice(0, 7);
      return { key, label: monthLabel(key) };
    }
    case 'boolean':
      if (value === true || value === 'true') return { key: 'true', label: 'Yes' };
      if (value === false || value === 'false') return { key: 'false', label: 'No' };
      return { key: BLANK_KEY, label: '(blank)' };
    default: {
      const text =
        typeof value === 'string'
          ? value.trim()
          : typeof value === 'number' || typeof value === 'boolean'
            ? String(value)
            : '';
      if (!text) return { key: BLANK_KEY, label: '(blank)' };
      return { key: text, label: dimension.kind === 'enum' ? humanize(text) : text };
    }
  }
}

const toNumber = (value: unknown): number => {
  const n = typeof value === 'number' ? value : typeof value === 'string' ? Number(value) : NaN;
  return Number.isFinite(n) ? n : 0;
};

interface Acc {
  count: number;
  sum: number;
}

const newAcc = (): Acc => ({ count: 0, sum: 0 });

function add(acc: Acc, row: Row, measure: PivotMeasure) {
  acc.count += 1;
  if (measure.field) acc.sum += toNumber(row[measure.field]);
}

function valueOf(acc: Acc | undefined, measure: PivotMeasure): number {
  if (!acc) return 0;
  if (measure.aggregate === 'count') return acc.count;
  if (measure.aggregate === 'avg') return acc.count > 0 ? acc.sum / acc.count : 0;
  return acc.sum;
}

export interface PivotHeader {
  readonly key: string;
  readonly label: string;
  /** The raw value a drill-down filters on; null for blanks and "Other". */
  readonly value: string | null;
}

export interface PivotTable {
  readonly rows: readonly PivotHeader[];
  readonly cols: readonly PivotHeader[];
  /** `cells[r][c]`: the measure for row r and column c (0 when empty). */
  readonly cells: readonly (readonly number[])[];
  readonly cellCounts: readonly (readonly number[])[];
  readonly rowTotals: readonly number[];
  readonly colTotals: readonly number[];
  readonly total: number;
  /** Records grouped. */
  readonly records: number;
  /** Columns past the limit, folded into "Other". */
  readonly foldedCols: number;
  /** The largest cell, for heat shading. */
  readonly maxCell: number;
}

const isDated = (d: PivotDimension | null) => d?.kind === 'month' || d?.kind === 'year';

/**
 * Groups `records` by the row dimension (and the column dimension, when set)
 * and measures each group. Dated dimensions read oldest first; others largest
 * first. Columns past `maxCols` fold into "Other" so the table stays legible.
 */
export function buildPivot(
  records: readonly Row[],
  rowDim: PivotDimension,
  colDim: PivotDimension | null,
  measure: PivotMeasure,
  maxCols = 12,
): PivotTable {
  const rowLabels = new Map<string, string>();
  const colLabels = new Map<string, string>();
  const rowAcc = new Map<string, Acc>();
  const colAcc = new Map<string, Acc>();
  const cellAcc = new Map<string, Map<string, Acc>>();
  const totalAcc = newAcc();
  const ALL = '';

  for (const record of records) {
    const r = bucketOf(record, rowDim);
    const c = colDim ? bucketOf(record, colDim) : { key: ALL, label: '' };
    rowLabels.set(r.key, r.label);
    colLabels.set(c.key, c.label);
    let rowAccOf = rowAcc.get(r.key);
    if (!rowAccOf) rowAcc.set(r.key, (rowAccOf = newAcc()));
    add(rowAccOf, record, measure);
    let colAccOf = colAcc.get(c.key);
    if (!colAccOf) colAcc.set(c.key, (colAccOf = newAcc()));
    add(colAccOf, record, measure);
    let rowCells = cellAcc.get(r.key);
    if (!rowCells) cellAcc.set(r.key, (rowCells = new Map()));
    let cell = rowCells.get(c.key);
    if (!cell) rowCells.set(c.key, (cell = newAcc()));
    add(cell, record, measure);
    add(totalAcc, record, measure);
  }

  const order = (keys: string[], dimension: PivotDimension | null, acc: Map<string, Acc>) =>
    keys.sort((a, b) => {
      if (a === BLANK_KEY || b === BLANK_KEY) return a === BLANK_KEY ? 1 : -1;
      if (isDated(dimension)) return a.localeCompare(b);
      return valueOf(acc.get(b), measure) - valueOf(acc.get(a), measure) || a.localeCompare(b);
    });

  const rowKeys = order([...rowLabels.keys()], rowDim, rowAcc);
  let colKeys = order([...colLabels.keys()], colDim, colAcc);
  let foldedCols = 0;
  const fold = new Set<string>();
  if (colDim && colKeys.length > maxCols) {
    const kept = isDated(colDim) ? colKeys.slice(-(maxCols - 1)) : colKeys.slice(0, maxCols - 1);
    for (const key of colKeys) if (!kept.includes(key)) fold.add(key);
    foldedCols = fold.size;
    colKeys = isDated(colDim) ? [OTHER_KEY, ...kept] : [...kept, OTHER_KEY];
    const other = newAcc();
    for (const key of fold) {
      const acc = colAcc.get(key);
      if (acc) {
        other.count += acc.count;
        other.sum += acc.sum;
      }
    }
    colAcc.set(OTHER_KEY, other);
    colLabels.set(OTHER_KEY, isDated(colDim) ? 'Earlier' : 'Other');
  }

  let maxCell = 0;
  const cellCounts: number[][] = [];
  const cells = rowKeys.map((rk) => {
    const rowCells = cellAcc.get(rk);
    const counts: number[] = [];
    cellCounts.push(counts);
    return colKeys.map((ck) => {
      let acc: Acc | undefined;
      if (ck === OTHER_KEY) {
        acc = newAcc();
        for (const key of fold) {
          const part = rowCells?.get(key);
          if (part) {
            acc.count += part.count;
            acc.sum += part.sum;
          }
        }
      } else {
        acc = rowCells?.get(ck);
      }
      counts.push(acc?.count ?? 0);
      const value = valueOf(acc, measure);
      if (Math.abs(value) > maxCell) maxCell = Math.abs(value);
      return value;
    });
  });

  const header = (key: string, labels: Map<string, string>): PivotHeader => ({
    key,
    label: labels.get(key) ?? key,
    value: key === BLANK_KEY || key === OTHER_KEY || key === ALL ? null : key,
  });

  return {
    rows: rowKeys.map((k) => header(k, rowLabels)),
    cols: colKeys.map((k) => header(k, colLabels)),
    cells,
    cellCounts,
    rowTotals: rowKeys.map((k) => valueOf(rowAcc.get(k), measure)),
    colTotals: colKeys.map((k) => valueOf(colAcc.get(k), measure)),
    total: valueOf(totalAcc, measure),
    records: records.length,
    foldedCols,
    maxCell,
  };
}

/** The pivot as CSV rows: a header, one row per group, and the totals. */
export function pivotCsvRows(
  table: PivotTable,
  rowDim: PivotDimension,
  colDim: PivotDimension | null,
  valueLabel: string,
): (string | number)[][] {
  const round = (n: number) => Math.round(n * 100) / 100;
  if (!colDim) {
    return [
      [rowDim.label, valueLabel],
      ...table.rows.map((r, i) => [r.label, round(table.rowTotals[i] ?? 0)]),
      ['Total', round(table.total)],
    ];
  }
  return [
    [`${rowDim.label} / ${colDim.label}`, ...table.cols.map((c) => c.label), 'Total'],
    ...table.rows.map((r, i) => [
      r.label,
      ...(table.cells[i] ?? []).map(round),
      round(table.rowTotals[i] ?? 0),
    ]),
    ['Total', ...table.colTotals.map(round), round(table.total)],
  ];
}

/** Where a row of the pivot opens: the record list filtered to it, when the list can be. */
export function drillLink(
  entity: PivotEntity,
  dimension: PivotDimension,
  header: PivotHeader,
): string | null {
  if (!entity.surface || !dimension.drill || header.value === null) return null;
  const base = erpModulePath(entity.surface.module, entity.surface.id);
  return `${base}?${new URLSearchParams({ [dimension.drill]: header.value }).toString()}`;
}

/** The row whose total is largest; -1 for a pivot without rows. */
export function largestRow(table: Pick<PivotTable, 'rowTotals'>): number {
  return table.rowTotals.reduce(
    (best, value, i) => (best < 0 || value > (table.rowTotals[best] ?? 0) ? i : best),
    -1,
  );
}

/**
 * Returns the exact subset of `records` contributing to a pivot cell `(rowKey, colKey)`.
 * Passing `colKey = null` returns every record in `rowKey`. Handles folded `OTHER_KEY`
 * columns by matching any bucket key absent from `visibleColKeys`.
 */
export function pivotCellRecords(
  records: readonly Row[],
  rowDim: PivotDimension,
  colDim: PivotDimension | null,
  rowKey: string,
  colKey: string | null,
  visibleColKeys: ReadonlySet<string>,
): Row[] {
  return records.filter((record) => {
    if (bucketOf(record, rowDim).key !== rowKey) return false;
    if (!colDim || colKey === null) return true;
    const ck = bucketOf(record, colDim).key;
    if (colKey === OTHER_KEY) return !visibleColKeys.has(ck);
    return ck === colKey;
  });
}
