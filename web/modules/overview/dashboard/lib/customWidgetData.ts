import { erpModulePath } from '@erp/erpPaths';
import { dayAxisLabel, isoDayOf } from '@erp/kit/days';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { num } from '@erp/kit/salesAnalytics';
import type { TrendPoint } from '@erp/kit/trendChart';
import { WIDGET_PAGE_OPTIONS } from './dashboardDesigner';
import type { WidgetSpan } from './dashboardLayout';

type Row = Readonly<Record<string, unknown>>;

const MONEY_FIELD_RE =
  /(total|amount|revenue|subtotal|tax|balance|price|cost|salary|paid|spend|discount|profit|income|expense)/i;

/** Maps a saved custom widget `default_size` + `widget_type_key` to a 3-column dashboard span. */
export function mapCustomWidgetSpan(defaultSize: string, widgetTypeKey: string): WidgetSpan {
  switch (defaultSize.trim().toLowerCase()) {
    case 'full':
      return 'full';
    case 'lg':
      return 'wide';
    case 'md':
      return widgetTypeKey === 'kpi-metric' ? 'narrow' : 'wide';
    default:
      return 'narrow';
  }
}

/** Resolves a `WIDGET_PAGE_OPTIONS` key or module name to an `/erp/...` route. */
export function resolveCustomPageRoute(pageKey: string | undefined): string {
  const clean = (pageKey ?? '').trim();
  if (!clean) return erpModulePath('dashboard');
  const match = WIDGET_PAGE_OPTIONS.find(
    (option) =>
      option.key.toLowerCase() === clean.toLowerCase() ||
      option.module.toLowerCase() === clean.toLowerCase(),
  );
  if (match) {
    return erpModulePath(match.module, match.page || undefined);
  }
  return erpModulePath(clean.toLowerCase());
}

/**
 * The one query-backed widget that raises a failed batch read as an alert:
 * the first still without a result. The rest show the failure politely, and
 * a widget that kept its earlier result shows that instead.
 */
export function batchErrorOwner(
  widgets: readonly { readonly id: string }[],
  results: Readonly<Record<string, unknown>> | undefined,
  error: string | null,
): string | undefined {
  if (!error) return undefined;
  return widgets.find((widget) => results?.[widget.id] === undefined)?.id;
}

/** Formats a custom KPI scalar using field semantics and currency. */
export function formatWidgetMetricValue(
  value: number,
  options: {
    readonly agg?: string | undefined;
    readonly field?: string | undefined;
    readonly format?: string | undefined;
    readonly currency?: string | undefined;
  },
): string {
  const { agg, field, format, currency } = options;
  if (format === 'currency') return formatMoney(value, currency);
  if (format === 'number') return formatCount(value);
  if (agg === 'count' || field === '__count__') return formatCount(value);
  if (field && MONEY_FIELD_RE.test(field)) return formatMoney(value, currency);
  return formatQuantity(value);
}

/** Reads either camelCase (`dateField`) or snake_case (`date_field`) keys from widget config. */
export function readConfigString(config: Row, ...keys: readonly string[]): string {
  for (const key of keys) {
    const val = config[key];
    if (typeof val === 'string' && val.trim()) return val.trim();
  }
  return '';
}

/**
 * Totals the server worked out over every matching row. A KPI grid gets
 * `{ count, sums }` and a pivot `{ groups }`; an older server answers the
 * first page of rows instead, and those are added up here.
 */
function serverTotals(data: unknown): Row | null {
  return typeof data === 'object' && data !== null && !Array.isArray(data) ? (data as Row) : null;
}

/** Shapes backend timeseries points or entity rows into `TrendPoint[]` sorted chronologically. */
export function buildCustomTrendPoints(
  data: unknown,
  config: Row,
  windowDays: number,
): readonly TrendPoint[] {
  if (!Array.isArray(data) || data.length === 0) return [];
  const rows = data.filter((item): item is Row => typeof item === 'object' && item !== null);
  if (rows.length === 0) return [];

  const first = rows[0];
  if (first && typeof first['date'] === 'string' && 'value' in first && !('id' in first)) {
    return rows
      .map((row): TrendPoint | null => {
        const day = isoDayOf(row['date']);
        if (!day) return null;
        return {
          date: day,
          label: dayAxisLabel(day, windowDays),
          value: num(row['value']),
          count: Math.max(0, Math.round(num(row['count']))),
        };
      })
      .filter((point): point is TrendPoint => point !== null);
  }

  const dateField = readConfigString(config, 'dateField', 'date_field') || 'created_at';
  const valueField = readConfigString(config, 'valueField', 'value_field', 'field') || 'total';
  const agg = readConfigString(config, 'agg') || 'sum';

  const byDay = new Map<string, { sum: number; count: number }>();
  for (const row of rows) {
    const day = isoDayOf(row[dateField] ?? row['created_at']);
    if (!day) continue;
    const prev = byDay.get(day) ?? { sum: 0, count: 0 };
    byDay.set(day, {
      sum: prev.sum + num(row[valueField]),
      count: prev.count + 1,
    });
  }

  return [...byDay.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([day, bucket]) => ({
      date: day,
      label: dayAxisLabel(day, windowDays),
      value:
        agg === 'count'
          ? bucket.count
          : agg === 'avg' && bucket.count > 0
            ? bucket.sum / bucket.count
            : bucket.sum,
      count: bucket.count,
    }));
}

/** Aggregates entity rows into top categories for `pivot-chart` widgets. */
export function buildPivotRows(
  data: unknown,
  config: Row,
  limit = 6,
): readonly {
  readonly key: string;
  readonly label: string;
  readonly value: number;
  readonly count: number;
}[] {
  const agg = readConfigString(config, 'agg') || 'count';
  const groups = serverTotals(data)?.['groups'];
  if (Array.isArray(groups)) {
    return groups
      .filter((item): item is Row => typeof item === 'object' && item !== null)
      .map((group) => {
        const label = String(group['key'] || 'Other');
        const count = num(group['count']);
        const sum = num(group['sum']);
        const value = agg === 'count' ? count : agg === 'avg' && count > 0 ? sum / count : sum;
        return { key: label, label, value, count };
      })
      .sort((a, b) => b.value - a.value)
      .slice(0, limit);
  }
  if (!Array.isArray(data)) return [];
  const rows = data.filter((item): item is Row => typeof item === 'object' && item !== null);
  const groupList = Array.isArray(config['rows']) ? config['rows'] : [];
  const groupField =
    (typeof groupList[0] === 'string' && groupList[0].trim()) ||
    readConfigString(config, 'group_by', 'statusField', 'status_field') ||
    'status';
  const valueField = readConfigString(config, 'valueField', 'value_field', 'field') || 'total';

  const buckets = new Map<string, { value: number; count: number }>();
  for (const row of rows) {
    const rawGroup =
      row[groupField] ?? row['status'] ?? row['category'] ?? row['type'] ?? row['name'] ?? 'Other';
    const label = String(rawGroup || 'Other');
    const prev = buckets.get(label) ?? { value: 0, count: 0 };
    buckets.set(label, {
      value: prev.value + (agg === 'count' ? 1 : num(row[valueField])),
      count: prev.count + 1,
    });
  }

  return [...buckets.entries()]
    .map(([label, bucket]) => ({
      key: label,
      label,
      value: agg === 'avg' && bucket.count > 0 ? bucket.value / bucket.count : bucket.value,
      count: bucket.count,
    }))
    .sort((a, b) => b.value - a.value)
    .slice(0, limit);
}

/** Evaluates `kpi-grid` metric definitions against the returned entity rows. */
export function summarizeKpiGridRows(
  data: unknown,
  config: Row,
  currency: string | undefined,
): readonly {
  readonly label: string;
  readonly formatted: string;
  readonly count: number;
}[] {
  const rows = Array.isArray(data)
    ? data.filter((item): item is Row => typeof item === 'object' && item !== null)
    : [];
  const totals = serverTotals(data);
  const sums = totals?.['sums'];
  const serverSums = typeof sums === 'object' && sums !== null ? (sums as Row) : null;
  const count = totals && serverSums ? num(totals['count']) : rows.length;
  const sumOf = (field: string) =>
    serverSums ? num(serverSums[field]) : rows.reduce((sum, r) => sum + num(r[field]), 0);
  const rawMetrics = Array.isArray(config['metrics']) ? config['metrics'] : [];
  const defs = rawMetrics.filter((m): m is Row => typeof m === 'object' && m !== null);
  if (defs.length === 0) {
    return [{ label: 'Records', formatted: formatCount(count), count }];
  }

  return defs.slice(0, 6).map((metric, idx) => {
    const label =
      typeof metric['label'] === 'string' && metric['label'].trim()
        ? metric['label']
        : `Metric ${idx + 1}`;
    const field = typeof metric['field'] === 'string' ? metric['field'] : '__count__';
    const agg = typeof metric['agg'] === 'string' ? metric['agg'] : 'count';
    const format = typeof metric['format'] === 'string' ? metric['format'] : undefined;

    let value = count;
    if (agg !== 'count' && field !== '__count__') {
      const total = sumOf(field);
      value = agg === 'avg' ? (count > 0 ? total / count : 0) : total;
    }

    return {
      label,
      formatted: formatWidgetMetricValue(value, {
        agg,
        field,
        format,
        currency,
      }),
      count,
    };
  });
}

const DEFAULT_COLUMNS = [
  'number',
  'invoice_number',
  'order_number',
  'name',
  'title',
  'status',
  'total',
  'amount',
  'created_at',
];

/** Chooses display columns for `entity-list` or `alert-list` rows. */
export function pickEntityColumns(rows: readonly Row[], config: Row): readonly string[] {
  const configured = Array.isArray(config['columns'])
    ? config['columns'].filter((c): c is string => typeof c === 'string' && c.trim().length > 0)
    : [];
  if (configured.length > 0) return configured.slice(0, 5);

  const sample = rows[0];
  if (!sample) return ['name', 'status', 'total'];
  const preferred = DEFAULT_COLUMNS.filter((key) => key in sample);
  if (preferred.length > 0) return preferred.slice(0, 4);

  return Object.keys(sample)
    .filter((key) => !key.endsWith('_id') && key !== 'tenant_id' && key !== 'company_id')
    .slice(0, 4);
}

/** An alert list's columns: its title field first, and the status it matched on among them. */
export function pickAlertColumns(rows: readonly Row[], config: Row): readonly string[] {
  const picked = pickEntityColumns(rows, config);
  const sample = rows[0];
  if (!sample || (Array.isArray(config['columns']) && config['columns'].length > 0)) return picked;
  const named = [
    readConfigString(config, 'titleField', 'title_field'),
    ...picked,
    readConfigString(config, 'statusField', 'status_field') || 'status',
  ].filter((key) => key in sample);
  return [...new Set(named)].slice(0, 5);
}

/** One headline figure of a financial statement. */
export interface StatementFigure {
  readonly key: string;
  readonly label: string;
  readonly value: number;
  readonly percent: boolean;
}

type FigureSpec = readonly [path: string, label: string, percent?: true];

/**
 * The headline figures each statement report type answers with, in reading
 * order. The statement arrives with its keys sorted alphabetically, so taking
 * its first few numbers dropped the revenue line and showed margins as money.
 */
const STATEMENT_FIGURES: Readonly<Record<string, readonly FigureSpec[]>> = {
  profit_loss: [
    ['total_revenue', 'Revenue'],
    ['total_cogs', 'Cost of goods sold'],
    ['gross_profit', 'Gross profit'],
    ['total_expenses', 'Expenses'],
    ['net_profit', 'Net profit'],
    ['gross_margin', 'Gross margin', true],
    ['net_margin', 'Net margin', true],
  ],
  balance_sheet: [
    ['total_assets', 'Total assets'],
    ['total_current_assets', 'Current assets'],
    ['total_fixed_assets', 'Fixed assets'],
    ['total_liabilities', 'Total liabilities'],
    ['total_equity', 'Equity'],
    ['total_liabilities_and_equity', 'Liabilities and equity'],
  ],
  trial_balance: [
    ['total_debit', 'Total debits'],
    ['total_credit', 'Total credits'],
    ['difference', 'Difference'],
  ],
  cash_flow: [
    ['opening_cash', 'Opening cash'],
    ['operating.total', 'Operating activities'],
    ['investing.total', 'Investing activities'],
    ['financing.total', 'Financing activities'],
    ['net_cash_change', 'Net cash change'],
    ['closing_cash', 'Closing cash'],
  ],
};

/** A `financial-summary` answer as its statement's headline figures; the backend defaults to profit and loss. */
export function statementFigures(data: unknown, reportType: string): readonly StatementFigure[] {
  if (typeof data !== 'object' || data === null || Array.isArray(data)) return [];
  const specs = STATEMENT_FIGURES[reportType || 'profit_loss'] ?? [];
  return specs.flatMap(([path, label, percent]) => {
    let value: unknown = data;
    for (const part of path.split('.')) {
      value = typeof value === 'object' && value !== null ? (value as Row)[part] : undefined;
    }
    return typeof value === 'number' && Number.isFinite(value)
      ? [{ key: path, label, value, percent: percent === true }]
      : [];
  });
}
