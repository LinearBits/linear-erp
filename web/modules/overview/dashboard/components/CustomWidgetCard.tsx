import {
  AlertTriangleIcon,
  BarChart3Icon,
  CompassIcon,
  FileSpreadsheetIcon,
  GaugeIcon,
  LayoutGridIcon,
  ListIcon,
  PieChartIcon,
  type LucideIcon,
} from 'lucide-react';
import { EmptyState, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpGrid } from '@erp/components/PageKit';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { TrendChart } from '@erp/components/charts/TrendChart';
import { countOf, formatCount, formatMoney, formatPercent } from '@erp/kit/format';
import { humanize } from '@erp/kit/entity';
import { num, shareOfMax } from '@erp/kit/salesAnalytics';
import { dashboardPeriod, type DashboardPeriod } from '../lib/dashboardData';
import {
  isNavigationWidgetType,
  WIDGET_ENTITY_OPTIONS,
  WIDGET_PAGE_OPTIONS,
  WIDGET_PERIOD_OPTIONS,
  type RemoteWidgetBatchResult,
  type WidgetInstanceRecord,
} from '../lib/dashboardDesigner';
import {
  buildCustomTrendPoints,
  buildPivotRows,
  formatWidgetMetricValue,
  mapCustomWidgetSpan,
  readConfigString,
  resolveCustomPageRoute,
  statementFigures,
  summarizeKpiGridRows,
} from '../lib/customWidgetData';
import { NavigationWidgetBody, RecordListBody } from './CustomWidgetLists';
import { WidgetFrame } from './WidgetFrame';
import { WidgetError, WidgetSkeleton } from './WidgetStates';

type Row = Readonly<Record<string, unknown>>;

const TYPE_ICONS: Readonly<Record<string, LucideIcon>> = {
  'kpi-metric': GaugeIcon,
  'kpi-grid': LayoutGridIcon,
  'chart-timeseries': BarChart3Icon,
  'pivot-chart': PieChartIcon,
  'entity-list': ListIcon,
  'alert-list': AlertTriangleIcon,
  'report-snapshot': PieChartIcon,
  'financial-summary': FileSpreadsheetIcon,
  'quick-links': CompassIcon,
  'nav-cards': CompassIcon,
};

const HEADLINE = 'text-[length:var(--fs-2xl)] leading-tight font-semibold text-ink tabular-nums';

function asObject(data: unknown): Row | null {
  return typeof data === 'object' && data !== null && !Array.isArray(data) ? (data as Row) : null;
}

/** The body of a query-backed widget, drawn for its type from the batch result. */
function QueryWidgetBody({
  widget,
  data,
  entity,
  configuredPeriod,
  period,
  currency,
}: {
  readonly widget: WidgetInstanceRecord;
  readonly data: unknown;
  readonly entity: string;
  readonly configuredPeriod: string;
  readonly period: DashboardPeriod;
  readonly currency: string | undefined;
}) {
  const { config } = widget;
  switch (widget.widget_type_key) {
    case 'kpi-metric': {
      const obj = asObject(data);
      const val = obj && 'value' in obj ? num(obj['value']) : num(data);
      const field = readConfigString(config, 'field') || 'total';
      const agg = readConfigString(config, 'agg') || 'sum';
      return (
        <div className="flex flex-col gap-1 py-1">
          <span className={HEADLINE}>{formatWidgetMetricValue(val, { agg, field, currency })}</span>
          <span className={cn(chromeText.xs, 'text-ink3')}>
            {humanize(agg)} of {humanize(field === '__count__' ? entity || 'records' : field)}
          </span>
        </div>
      );
    }
    case 'report-snapshot': {
      const obj = asObject(data);
      if (obj && 'revenue' in obj) {
        return (
          <ErpGrid as="dl" min="8.5rem">
            <StatTile label="Revenue" value={formatMoney(num(obj['revenue']), currency)} />
            <StatTile label="Sales" value={formatCount(num(obj['sales_count']))} />
            <StatTile label="Avg sale" value={formatMoney(num(obj['average_order']), currency)} />
            <StatTile label="Customers" value={formatCount(num(obj['customers']))} />
            <StatTile label="Open orders" value={formatCount(num(obj['pending_orders']))} />
            <StatTile
              label="Low stock"
              value={formatCount(num(obj['low_stock']))}
              hint="Products at or below reorder level"
              tone={num(obj['low_stock']) > 0 ? 'warn' : 'neutral'}
            />
          </ErpGrid>
        );
      }
      const val = obj && 'value' in obj ? num(obj['value']) : num(data);
      return (
        <span className={HEADLINE}>
          {formatWidgetMetricValue(val, {
            agg: readConfigString(config, 'agg') || 'count',
            field: readConfigString(config, 'field') || '__count__',
            currency,
          })}
        </span>
      );
    }
    case 'financial-summary': {
      const figures = statementFigures(data, readConfigString(config, 'report_type'));
      if (figures.length === 0) {
        return (
          <EmptyState
            icon={<FileSpreadsheetIcon />}
            title="No statement figures"
            hint="Post journal entries to populate financial summary metrics."
          />
        );
      }
      return (
        <ErpGrid as="dl" min="9rem">
          {figures.map((figure) => (
            <div
              key={figure.key}
              className="rounded-[var(--radius)] border border-edge bg-panel2/40 px-2.5 py-2"
            >
              <dt className={cn(chromeText.xs, 'truncate text-ink3')}>{figure.label}</dt>
              <dd className={cn(chromeText.sm, 'mt-0.5 font-semibold text-ink tabular-nums')}>
                {figure.percent ? formatPercent(figure.value) : formatMoney(figure.value, currency)}
              </dd>
            </div>
          ))}
        </ErpGrid>
      );
    }
    case 'chart-timeseries': {
      const points = buildCustomTrendPoints(data, config, dashboardPeriod(period).days);
      const valueField = readConfigString(config, 'valueField', 'value_field', 'field');
      const agg = readConfigString(config, 'agg') || 'sum';
      const fmt = (v: number) => formatWidgetMetricValue(v, { agg, field: valueField, currency });
      if (points.length === 0) {
        return (
          <EmptyState
            icon={<BarChart3Icon />}
            title="No points in range"
            hint={`No ${entity || 'record'} activity matched this window.`}
          />
        );
      }
      return (
        <TrendChart
          points={points}
          title={widget.title}
          description={`${widget.title} over ${configuredPeriod}.`}
          valueLabel={humanize(valueField || 'value')}
          formatValue={fmt}
          formatAxis={fmt}
        />
      );
    }
    case 'pivot-chart': {
      const rows = buildPivotRows(data, config);
      const valueField = readConfigString(config, 'valueField', 'value_field', 'field');
      const agg = readConfigString(config, 'agg') || 'count';
      const values = rows.map((r) => r.value);
      if (rows.length === 0) {
        return (
          <EmptyState
            icon={<PieChartIcon />}
            title="No breakdown data"
            hint={`No ${entity || 'records'} available to group yet.`}
          />
        );
      }
      return (
        <BreakdownList
          label={widget.title}
          rows={rows.map((r) => ({
            key: r.key,
            name: humanize(r.label),
            detail: countOf(r.count, 'record'),
            value: formatWidgetMetricValue(r.value, { agg, field: valueField, currency }),
            share: shareOfMax(r.value, values),
          }))}
        />
      );
    }
    case 'kpi-grid': {
      const metrics = summarizeKpiGridRows(data, config, currency);
      return (
        <ErpGrid as="dl" min="8.5rem">
          {metrics.map((m) => (
            <StatTile key={m.label} label={m.label} value={m.formatted} />
          ))}
        </ErpGrid>
      );
    }
    default:
      return <RecordListBody widget={widget} data={data} entity={entity} currency={currency} />;
  }
}

/** One workspace-configured widget: its frame, then its links, its loading state, or its data. */
export function CustomWidgetCard({
  widget,
  result,
  loading,
  error,
  quietError = false,
  onRetry,
  period,
  currency,
}: {
  readonly widget: WidgetInstanceRecord;
  readonly result: RemoteWidgetBatchResult | undefined;
  readonly loading: boolean;
  /** Why the whole batch of widget reads failed. */
  readonly error: string | null;
  /** Another card already raised the batch failure: show it as a polite status. */
  readonly quietError?: boolean | undefined;
  /** Reads the custom widgets' data again. */
  readonly onRetry: () => void;
  readonly period: DashboardPeriod;
  readonly currency: string | undefined;
}) {
  const navigation = isNavigationWidgetType(widget.widget_type_key);
  const entity = readConfigString(widget.config, 'entity');
  const configuredPeriod = readConfigString(widget.config, 'period') || period;
  const rawDrill = widget.drill_down?.['page'];
  const drillPage =
    typeof rawDrill === 'string' && rawDrill.trim()
      ? rawDrill.trim()
      : readConfigString(widget.config, 'drill_down_page');
  const metaParts = [
    entity && (WIDGET_ENTITY_OPTIONS.find((o) => o.value === entity)?.label ?? humanize(entity)),
    WIDGET_PERIOD_OPTIONS.find((o) => o.value === configuredPeriod)?.label ?? configuredPeriod,
  ].filter(Boolean);
  const drillLabel = WIDGET_PAGE_OPTIONS.find((p) => p.key === drillPage)?.label ?? drillPage;

  return (
    <WidgetFrame
      icon={TYPE_ICONS[widget.widget_type_key] ?? LayoutGridIcon}
      title={widget.title}
      span={mapCustomWidgetSpan(widget.default_size ?? 'md', widget.widget_type_key)}
      meta={navigation ? 'Navigation' : metaParts.length > 0 ? metaParts.join(' · ') : undefined}
      more={
        drillPage
          ? { label: `Open ${drillLabel}`, to: resolveCustomPageRoute(drillPage) }
          : undefined
      }
      level={3}
    >
      {navigation ? (
        <NavigationWidgetBody widget={widget} />
      ) : result?.error ? (
        <WidgetError title="Widget unavailable" message={result.error} onRetry={onRetry} />
      ) : result === undefined && loading ? (
        <WidgetSkeleton rows={3} />
      ) : result === undefined && error ? (
        <WidgetError
          title="Widget unavailable"
          message={error}
          onRetry={onRetry}
          quiet={quietError}
        />
      ) : (
        <QueryWidgetBody
          widget={widget}
          data={result?.data}
          entity={entity}
          configuredPeriod={configuredPeriod}
          period={period}
          currency={currency}
        />
      )}
    </WidgetFrame>
  );
}
