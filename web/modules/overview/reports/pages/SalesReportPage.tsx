import { useMemo, type ReactNode } from 'react';
import { BarChart3Icon } from 'lucide-react';
import { chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ScheduleReportLink } from '@erp/components/ScheduleReportLink';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  DEFAULT_REPORT_GRANULARITY,
  DEFAULT_REPORT_RANGE,
  fallbackRangeForGranularity,
  granularityForRange,
  rangeFitsGranularity,
  REPORT_GRANULARITIES,
  shapeSalesReport,
  type RawSalesAnalytics,
  type ReportGranularity,
  type ReportRange,
} from '../lib/salesReport';
import { EmptyPanel, ReportLoading } from '../components/ReportParts';
import { ReportRangeBar } from '../components/ReportRangeBar';
import { SALES_REPORT_PRODUCT_LIMIT, SalesReportBody } from '../components/SalesReportBody';
import { useReportRange } from '../hooks/useReportParams';

const GRANULARITY_VALUES: readonly ReportGranularity[] = REPORT_GRANULARITIES.map((g) => g.value);

/** `/erp/reports/sales`: sales, returns and takings by hour, day, or week across locations and registers. */
export default function SalesReportPage() {
  const [rawGranularity, setGranularity] = useQueryParam<ReportGranularity>(
    'granularity',
    DEFAULT_REPORT_GRANULARITY,
    { allowed: GRANULARITY_VALUES },
  );
  const [warehouseId] = useQueryParam('location', '');
  const [registerId, setRegisterId] = useQueryParam('register', '');
  const [compareParam, setCompare] = useQueryParam('compare', '');
  const compare = compareParam === '1';

  const today = localIsoDay();
  const baseRangeState = useReportRange({ granularity: rawGranularity });
  const granularity: ReportGranularity =
    baseRangeState.range === 'custom'
      ? rawGranularity
      : granularityForRange(baseRangeState.range, rawGranularity, today);
  const rangeState = useMemo(() => {
    const pickRange = (next: ReportRange) => {
      if (next === 'custom') {
        baseRangeState.pickRange(next);
        return;
      }
      const nextGranularity = granularityForRange(next, granularity, today);
      if (nextGranularity !== rawGranularity) {
        baseRangeState.update({
          range: next === DEFAULT_REPORT_RANGE ? null : next,
          from: null,
          to: null,
          granularity: nextGranularity === DEFAULT_REPORT_GRANULARITY ? null : nextGranularity,
        });
        return;
      }
      baseRangeState.pickRange(next);
    };
    return { ...baseRangeState, pickRange };
  }, [baseRangeState, granularity, rawGranularity, today]);
  const { reportWindow } = rangeState;
  const currency = useErpCurrency();

  const onGranularityChange = (next: ReportGranularity) => {
    if (rangeState.range !== 'custom' && !rangeFitsGranularity(rangeState.range, next, today)) {
      const nextRange = fallbackRangeForGranularity(next);
      rangeState.update(
        {
          granularity: next === DEFAULT_REPORT_GRANULARITY ? null : next,
          range: nextRange === DEFAULT_REPORT_RANGE ? null : nextRange,
          from: null,
          to: null,
        },
        { push: true },
      );
      return;
    }
    setGranularity(next, { push: true });
  };

  const locations = useErpResource('entity:Warehouse:sales-report-filter', (signal) =>
    listEntities('Warehouse', { size: 100, sort: 'name', fields: ['id', 'name', 'code'], signal }),
  );
  const registers = useErpResource('entity:Register:sales-report-filter', (signal) =>
    listEntities('Register', {
      size: 200,
      sort: 'name',
      fields: ['id', 'name', 'warehouse_id'],
      signal,
    }),
  );
  const locationRows = locations.data?.items ?? [];
  const registerRows = useMemo(() => {
    const all = registers.data?.items ?? [];
    return warehouseId ? all.filter((r) => String(r['warehouse_id'] ?? '') === warehouseId) : all;
  }, [registers.data, warehouseId]);

  const resource = useReviewResource(
    reportWindow
      ? `reports:sales:${reportWindow.from}:${reportWindow.to}:${granularity}:${warehouseId}:${registerId}:${compare ? 'cmp' : 'plain'}`
      : null,
    (signal) =>
      callErpFunction<RawSalesAnalytics>(
        'getSalesAnalytics',
        {
          date_from: reportWindow?.from,
          date_to: reportWindow?.to,
          granularity,
          ...(warehouseId ? { warehouse_id: warehouseId } : {}),
          ...(registerId ? { register_id: registerId } : {}),
          ...(compare ? { compare_previous: true } : {}),
          product_limit: SALES_REPORT_PRODUCT_LIMIT,
        },
        signal,
      ),
  );
  const view = useMemo(
    () =>
      resource.data && reportWindow
        ? shapeSalesReport(resource.data, reportWindow, granularity)
        : null,
    [resource.data, reportWindow, granularity],
  );

  const csvRows = useMemo(
    () => (view?.trend ?? []).map((pt) => [pt.date, pt.label, pt.value, pt.count ?? 0] as const),
    [view],
  );

  let body: ReactNode;
  if (!reportWindow) {
    body = (
      <EmptyPanel
        icon={<BarChart3Icon />}
        title="Pick a range to run the report"
        hint="Choose a preset above, or enter both days of a custom range and run it."
      />
    );
  } else if (view) {
    body = (
      <SalesReportBody
        view={view}
        currency={currency}
        compare={compare}
        onPrevious={() => {
          if (!view.previous) return;
          rangeState.update(
            {
              range: 'custom',
              from: view.previous.from,
              to: view.previous.to,
              granularity,
            },
            { push: true },
          );
        }}
      />
    );
  } else if (resource.error) {
    body = (
      <LoadFailed
        title="The report could not run"
        error={resource.error}
        onRetry={resource.reload}
      />
    );
  } else {
    body = <ReportLoading label="Loading the report" tiles={5} />;
  }

  return (
    <ErpPage
      size="large"
      icon={BarChart3Icon}
      eyebrow="Reports"
      title="Sales report"
      description="Sales, returns and takings by hour, day or week across locations, registers, categories, tenders, products and cashiers."
      actions={
        <>
          {view && view.trend.length > 0 && (
            <ReportCsvButton
              title={`Sales report (${view.granularity})`}
              fileName={`sales-${view.granularity}-${view.from}-to-${view.to}.csv`}
              header={['Period', 'Label', 'Net revenue', 'Transactions']}
              rows={() => csvRows}
            />
          )}
          <ScheduleReportLink report="sales" />
          <RefreshButton
            loading={resource.loading}
            onClick={resource.reload}
            disabled={!reportWindow}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <ReportRangeBar
          state={rangeState}
          end={
            view && (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {dayRangeLabel(view.from, view.to)}
                {view.timezone && ` · company days in ${view.timezone}`}
              </p>
            )
          }
        />
        <ErpToolbar label="Report options">
          <Segments
            label="Report granularity"
            options={REPORT_GRANULARITIES}
            value={granularity}
            onChange={onGranularityChange}
          />
          {locationRows.length > 0 && (
            <Field label="Location" dense>
              <select
                className={INPUT_CLS}
                aria-label="Filter by location"
                value={warehouseId}
                onChange={(e) => {
                  rangeState.update({ location: e.target.value || null, register: null });
                }}
              >
                <option value="">All locations</option>
                {locationRows.map((w) => (
                  <option key={String(w.id)} value={String(w.id)}>
                    {String(w['name'] ?? w['code'] ?? w.id)}
                  </option>
                ))}
              </select>
            </Field>
          )}
          {registerRows.length > 0 && (
            <Field label="Register" dense>
              <select
                className={INPUT_CLS}
                aria-label="Filter by register"
                value={registerId}
                onChange={(e) => setRegisterId(e.target.value || null)}
              >
                <option value="">All registers</option>
                {registerRows.map((r) => (
                  <option key={String(r.id)} value={String(r.id)}>
                    {String(r['name'] ?? r.id)}
                  </option>
                ))}
              </select>
            </Field>
          )}
          <ErpSwitch
            checked={compare}
            onChange={(enabled) => setCompare(enabled ? '1' : null)}
            label="Compare previous period"
          />
        </ErpToolbar>
        {view && resource.lastError && (
          <RefreshFailed
            quiet
            what="the report"
            error={resource.lastError}
            onRetry={resource.reload}
          />
        )}
        {body}
      </ErpStack>
    </ErpPage>
  );
}
