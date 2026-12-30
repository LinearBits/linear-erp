import { toCsv, toTsv } from '@erp/kit/csv';
import { isoDayOf } from '@erp/kit/days';
import { humanize } from '@erp/kit/entity';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import type { TrendPoint } from '@erp/kit/trendChart';
import { callErpFunction, erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';

/** What a report shows, as the ERP's `runReport` function takes it. */
export interface ReportSpec {
  readonly dataset: string;
  readonly columns?: readonly { readonly field: string; readonly bucket?: string }[];
  readonly measures?: readonly { readonly agg: string; readonly field?: string }[];
  readonly filters?: readonly ReportFilter[];
  readonly date_from?: string;
  readonly date_to?: string;
  readonly date_field?: string;
  readonly sort?: readonly { readonly by: string; readonly desc?: boolean }[];
  readonly limit?: number;
}

interface ReportFilter {
  readonly field: string;
  readonly op: string;
  readonly value?: string;
  readonly values?: readonly string[];
}

type ReportKind = 'text' | 'number' | 'money' | 'date' | 'boolean';

export interface ReportColumn {
  readonly key: string;
  readonly title: string;
  readonly kind: ReportKind;
  readonly role: 'column' | 'measure';
  /** For a date column of a summary: day, week, month, quarter or year. */
  readonly bucket?: string;
}

export type ReportRow = Readonly<Record<string, unknown>>;

/** A report as the ERP ran it: every figure in it comes from the database. */
export interface ReportResult {
  readonly dataset: string;
  readonly title: string;
  readonly columns: readonly ReportColumn[];
  readonly rows: readonly ReportRow[];
  /** A summary's measures over every matching record, shown or not. */
  readonly totals?: ReportRow;
  readonly truncated: boolean;
  readonly notes?: readonly string[];
  readonly time_zone: string;
  /** The one currency every amount is in, where the records carry their own. */
  readonly currency?: string | undefined;
  /** The amounts are in more than one currency, each record in its own. */
  readonly mixed_currencies?: boolean | undefined;
  readonly spec: ReportSpec;
}

/** What came of a question: a report, or the reason none could be made. */
export interface ReportAnswer {
  readonly title?: string | undefined;
  readonly summary: string;
  readonly report: ReportResult | null;
  readonly model: string;
}

export interface ReportDataset {
  readonly key: string;
  readonly title: string;
  readonly fields: readonly { readonly name: string; readonly title: string }[];
}

/** The server's limit on a question, in bytes of UTF-8. */
export const MAX_REPORT_QUESTION_BYTES = 2000;

function fetchReportDatasets(signal?: AbortSignal): Promise<readonly ReportDataset[]> {
  return callErpFunction<{ readonly datasets: readonly ReportDataset[] }>(
    'listReportDatasets',
    {},
    signal,
  ).then((listed) => listed.datasets);
}

export interface ReportAccess {
  /** `not_configured`: the server has no Claude key. `no_access`: the role may report on nothing. */
  readonly reason?: 'not_configured' | 'no_access';
  readonly datasets: readonly ReportDataset[];
}

/** Whether a report can be made for the signed-in person, and from what. */
export async function fetchReportAccess(signal: AbortSignal): Promise<ReportAccess> {
  const assistant = unwrapData<{ readonly reason?: string }>(
    await erpRequest('/api/v1/ai/assistant', { signal }),
  );
  if (assistant.reason === 'not_configured') return { reason: 'not_configured', datasets: [] };
  // A role without report access is refused the list; that is an answer, not a failure.
  const datasets = await fetchReportDatasets(signal).catch((error: unknown) => {
    if (signal.aborted || !(error instanceof ErpApiError) || error.status !== 403) throw error;
    return [] as readonly ReportDataset[];
  });
  return datasets.length === 0 ? { reason: 'no_access', datasets } : { datasets };
}

/** A report made from a question; `current` is the report the question changes. */
export async function askForReport(
  question: string,
  current: ReportSpec | undefined,
  signal?: AbortSignal,
): Promise<ReportAnswer> {
  return unwrapData<ReportAnswer>(
    await erpRequest('/api/v1/ai/report', {
      method: 'POST',
      body: current ? { question, current } : { question },
      read: true,
      signal,
      // The server plans and runs a report for up to its AI timeout.
      timeoutMs: 130_000,
    }),
  );
}

/** The same report on today's data. No model is involved: the ERP runs the specification. */
export function rerunReport(spec: ReportSpec, signal?: AbortSignal): Promise<ReportResult> {
  return callErpFunction<ReportResult>('runReport', { ...spec }, signal);
}

/** A first report per dataset, the most useful first. */
const STARTERS: readonly (readonly [dataset: string, question: string])[] = [
  ['sales', 'Sales by month this year'],
  ['invoices', 'The 20 largest unpaid customer invoices'],
  ['sales', 'Sales by cashier last month'],
  ['payments', 'Money received by payment method this quarter'],
  ['purchase_orders', 'Purchase orders by supplier this year'],
  ['stock_levels', 'Stock on hand by warehouse'],
  ['expenses', 'Expenses by category this year'],
  ['customers', 'New customers by month this year'],
  ['products', 'Products by category with the average price'],
  ['stock_movements', 'Stock movements by type last month'],
];

export function starterReports(datasets: readonly ReportDataset[], limit = 4): readonly string[] {
  const offered = new Set(datasets.map((dataset) => dataset.key));
  return STARTERS.filter(([dataset]) => offered.has(dataset))
    .slice(0, limit)
    .map(([, question]) => question);
}

const monthFormat = new Intl.DateTimeFormat(undefined, {
  timeZone: 'UTC',
  month: 'short',
  year: 'numeric',
});
const dayFormat = new Intl.DateTimeFormat(undefined, {
  timeZone: 'UTC',
  day: 'numeric',
  month: 'short',
  year: 'numeric',
});

const asDate = (day: string) => new Date(`${day}T00:00:00Z`);

/** The period a bucketed day stands for: "Nov 2026", "Q4 2026", "Week of 2 Nov 2026". */
export function periodLabel(day: string, bucket: string | undefined): string {
  const date = asDate(day);
  switch (bucket) {
    case 'year':
      return String(date.getUTCFullYear());
    case 'quarter':
      return `Q${Math.floor(date.getUTCMonth() / 3) + 1} ${date.getUTCFullYear()}`;
    case 'month':
      return monthFormat.format(date);
    case 'week':
      return `Week of ${dayFormat.format(date)}`;
    default:
      return dayFormat.format(date);
  }
}

/**
 * The currency a row's amounts are in: the row's own when the report shows
 * it, the report's when all its records share one, none when they are mixed
 * (a symbol would be wrong for some), and otherwise the company's.
 */
export function rowCurrency(
  report: Pick<ReportResult, 'currency' | 'mixed_currencies'>,
  row: ReportRow | undefined,
  companyCurrency: string | undefined,
): string | undefined {
  const own = row?.['currency'];
  if (typeof own === 'string' && /^[A-Z]{3}$/.test(own)) return own;
  if (report.mixed_currencies) return undefined;
  return report.currency || companyCurrency;
}

const asNumber = (value: unknown): number | null =>
  typeof value === 'number' && Number.isFinite(value) ? value : null;

/** A cell as text. An empty value is a dash; an empty group is "None". */
const CODE_FIELD = /(^|_)(status|type|method)$/;
const CODE_VALUE = /^[a-z0-9]+(_[a-z0-9]+)*$/;

/** A status, type or method code in words ("partially_paid" → "Partially paid"); other text as it is. */
function codeText(field: string, value: string): string {
  return CODE_FIELD.test(field) && CODE_VALUE.test(value) ? humanize(value) : value;
}

export function cellText(
  column: ReportColumn,
  value: unknown,
  currency: string | undefined,
): string {
  if (value === null || value === undefined || value === '') {
    return column.role === 'column' && column.kind === 'text' ? 'None' : '—';
  }
  switch (column.kind) {
    case 'money': {
      const amount = asNumber(value);
      return amount === null ? String(value) : formatMoney(amount, currency);
    }
    case 'number': {
      const amount = asNumber(value);
      if (amount === null) return String(value);
      return column.key === 'count' ? formatCount(amount) : formatQuantity(amount);
    }
    case 'date': {
      const day = isoDayOf(value);
      return day ? periodLabel(day, column.bucket) : String(value);
    }
    case 'boolean':
      return value === true ? 'Yes' : 'No';
    default:
      return codeText(column.key, String(value));
  }
}

/** The report as CSV: raw numbers and ISO days, so a spreadsheet can use them. */
export function reportCsv(report: ReportResult, spreadsheet = false): string {
  const encode = spreadsheet ? toTsv : toCsv;
  return encode(
    report.columns.map((column) => column.title),
    report.rows.map((row) =>
      report.columns.map((column) => {
        const value = row[column.key];
        if (value === null || value === undefined) return '';
        if (column.kind === 'date') return isoDayOf(value) ?? String(value);
        if (typeof value === 'number' || typeof value === 'string') return value;
        return String(value);
      }),
    ),
  );
}

const firstMeasure = (report: ReportResult) =>
  report.columns.find((column) => column.role === 'measure');

/**
 * The report as a trend: a summary by one period column, in the order of
 * time, with at least two periods. Its first measure is the series.
 */
export function trendOf(report: ReportResult): readonly TrendPoint[] | null {
  const groups = report.columns.filter((column) => column.role === 'column');
  const period = groups[0];
  const measure = firstMeasure(report);
  if (groups.length !== 1 || !period?.bucket || !measure || report.rows.length < 2) return null;
  const points: TrendPoint[] = [];
  for (const row of report.rows) {
    const day = isoDayOf(row[period.key]);
    if (!day) return null;
    points.push({
      date: day,
      label: periodLabel(day, period.bucket),
      value: asNumber(row[measure.key]) ?? 0,
      count: asNumber(row['count']) ?? 0,
    });
  }
  const inOrder = points.every((point, i) => i === 0 || (points[i - 1]?.date ?? '') < point.date);
  return inOrder ? points : null;
}

export interface ReportBar {
  readonly label: string;
  readonly value: number;
  /** Percent of the longest bar. */
  readonly width: number;
}

/**
 * The report as bars: a summary by one column that is not a period, its
 * first measure the length. Negative figures have no bar length to compare,
 * so a report with any is left as a table.
 */
export function barsOf(report: ReportResult, limit = 12): readonly ReportBar[] | null {
  const groups = report.columns.filter((column) => column.role === 'column');
  const group = groups[0];
  const measure = firstMeasure(report);
  if (groups.length !== 1 || !group || group.bucket || !measure || report.rows.length < 2)
    return null;
  const rows = report.rows.slice(0, limit).map((row) => ({
    label: cellText(group, row[group.key], undefined),
    value: asNumber(row[measure.key]) ?? 0,
  }));
  if (rows.some((row) => row.value < 0)) return null;
  const longest = Math.max(...rows.map((row) => row.value));
  if (longest <= 0) return null;
  return rows.map((row) => ({ ...row, width: Math.round((row.value / longest) * 1000) / 10 }));
}

const OPS: Readonly<Record<string, string>> = {
  eq: 'is',
  ne: 'is not',
  gt: 'over',
  gte: 'at least',
  lt: 'under',
  lte: 'at most',
  in: 'is one of',
};

/**
 * What the report was told to show, in the reader's words: the period, each
 * filter, and the cut. `titles` names the dataset's fields.
 */
export function specFacts(
  report: ReportResult,
  titles: Readonly<Record<string, string>>,
): readonly string[] {
  const spec = report.spec;
  const name = (field: string) => titles[field] ?? field.replaceAll('_', ' ');
  const facts: string[] = [];
  const from = spec.date_from ? dayFormat.format(asDate(spec.date_from)) : '';
  const to = spec.date_to ? dayFormat.format(asDate(spec.date_to)) : '';
  const by = spec.date_field ? ` by ${name(spec.date_field).toLowerCase()}` : '';
  if (from && to) facts.push(`${from} – ${to}${by}`);
  else if (from) facts.push(`From ${from}${by}`);
  else if (to) facts.push(`Up to ${to}${by}`);
  for (const filter of spec.filters ?? []) {
    const value =
      filter.op === 'in'
        ? (filter.values ?? []).map((v) => (v ? codeText(filter.field, v) : 'empty')).join(', ')
        : codeText(filter.field, filter.value ?? '');
    facts.push(`${name(filter.field)} ${OPS[filter.op] ?? filter.op} ${value}`.trim());
  }
  return facts;
}

function reasonOf(error: unknown): string | undefined {
  if (!(error instanceof ErpApiError)) return undefined;
  const details = error.details;
  if (details && typeof details === 'object' && 'reason' in details) {
    const reason = (details as { readonly reason?: unknown }).reason;
    return typeof reason === 'string' ? reason : undefined;
  }
  return undefined;
}

/** What to tell the person when a question got no report. */
export function reportError(error: unknown): string {
  switch (reasonOf(error)) {
    case 'refused':
      return 'That request was declined. Try describing the report another way.';
    case 'not_configured':
      return 'Reports in words are not set up on this server.';
    case 'no_access':
      return 'Your role has no access to the records a report is made from.';
    default:
  }
  if (error instanceof ErpApiError && error.status === 429) {
    return 'The service is busy, or this workspace has used its AI budget for the month. Try again later.';
  }
  if (error instanceof Error && error.message.trim()) return error.message;
  return 'The report could not be made. Try again.';
}
