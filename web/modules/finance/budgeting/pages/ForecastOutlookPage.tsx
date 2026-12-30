import { useMemo, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  ActivityIcon,
  CrosshairIcon,
  LineChartIcon,
  ShapesIcon,
  TargetIcon,
  TrendingUpIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, useToast } from '@linearbits/sdk/ui';
import type { ErpEntityField } from '@erp/kit/entity';
import { formatDecimal, formatQuantity } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  chartPoints,
  driftHint,
  driftTone,
  fitSummaryOf,
  forecastError,
  landedInRange,
  methodLabel,
  periodLabel,
  periodState,
  profileCopy,
  trackingLabel,
  type CandidateSummary,
  type ForecastOutlook,
  type OutlookPeriod,
} from '../lib/forecastOutlook';
import { budgetingPath } from '../lib/presentation';
import { ForecastChart } from '../components/ForecastChart';

const REF_FIELDS: readonly ErpEntityField[] = [
  { key: 'product_id', label: 'Product', type: 'ref', refEntity: 'Product' },
  { key: 'warehouse_id', label: 'Warehouse', type: 'ref', refEntity: 'Warehouse' },
];

const dash = <span className="text-ink3">—</span>;
const displayQuantity = (value: number) =>
  Number(value.toFixed(2)) === value ? formatQuantity(value) : formatDecimal(value, 4);
const qty = (value: number | null) =>
  value === null ? dash : <span className="erp-num">{displayQuantity(value)}</span>;

const PERIOD_COLUMNS: readonly DataTableColumn<OutlookPeriod>[] = [
  { key: 'label', header: 'Period', render: (p) => <span className="text-ink">{p.label}</span> },
  { key: 'predicted', header: 'Forecast', align: 'right', render: (p) => qty(p.predicted) },
  {
    key: 'range',
    header: 'Range',
    align: 'right',
    render: (p) =>
      p.lower === null || p.upper === null ? (
        dash
      ) : (
        <span className="erp-num">
          {displayQuantity(p.lower)} – {displayQuantity(p.upper)}
        </span>
      ),
  },
  { key: 'actual', header: 'Sold', align: 'right', render: (p) => qty(p.actual) },
  {
    key: 'error',
    header: 'Forecast error',
    align: 'right',
    render: (p) => {
      const error = forecastError(p);
      if (error === null) return dash;
      if (error === 0) return <span className="text-good">Exact</span>;
      return (
        <span className="erp-num">
          {error > 0 ? 'Over' : 'Under'} by {displayQuantity(Math.abs(error))}
        </span>
      );
    },
  },
  {
    key: 'state',
    header: 'Status',
    render: (p) => {
      const state = periodState(p);
      if (state === 'ahead') return <span className="text-ink3">Ahead</span>;
      if (state === 'open')
        return (
          <Chip tone="accent" icon={null}>
            In progress
          </Chip>
        );
      const landed = landedInRange(p);
      if (landed === null) return <span className="text-ink3">Closed</span>;
      return (
        <Chip tone={landed ? 'good' : 'warn'} icon={null}>
          {periodLabel(p)}
        </Chip>
      );
    },
  },
];

const CANDIDATE_COLUMNS: readonly DataTableColumn<CandidateSummary>[] = [
  {
    key: 'method',
    header: 'Method',
    render: (c) => (
      <span className="inline-flex items-center gap-2 text-ink">
        {methodLabel(c.method)}
        {c.selected && (
          <Chip tone="good" icon={null}>
            Used
          </Chip>
        )}
      </span>
    ),
  },
  { key: 'rmse', header: 'Typical miss', align: 'right', render: (c) => qty(c.replay.rmse) },
  { key: 'mae', header: 'Mean absolute error', align: 'right', render: (c) => qty(c.replay.mae) },
  {
    key: 'wape',
    header: 'Error vs demand',
    align: 'right',
    render: (c) =>
      c.replay.wape === null ? (
        dash
      ) : (
        <span className="erp-num">{displayQuantity(c.replay.wape)}%</span>
      ),
  },
  { key: 'bias', header: 'Mean bias', align: 'right', render: (c) => qty(c.replay.bias) },
  {
    key: 'mase',
    header: 'Against last period',
    align: 'right',
    render: (c) =>
      c.replay.mase === null ? dash : <span className="erp-num">{c.replay.mase.toFixed(2)}×</span>,
  },
  {
    key: 'forecasts',
    header: 'Forecasts replayed',
    align: 'right',
    render: (c) => <span className="erp-num">{c.replay.forecasts}</span>,
  },
];

const candidateKey = (c: CandidateSummary) => c.method;
const periodKey = (p: OutlookPeriod) => p.period_start;
const FILTERS = [
  { value: 'all', label: 'All periods' },
  { value: 'closed', label: 'Closed' },
  { value: 'outside', label: 'Outside range' },
  { value: 'remaining', label: 'Open and upcoming' },
] as const;

/**
 * One demand forecast model (`getForecastOutlook`): the history it was fitted
 * on, what it predicts with the range each period should fall in, what has
 * sold since, and how the method was chosen. Training and publishing run the
 * model's own functions.
 */
export default function ForecastOutlookPage() {
  const [params] = useSearchParams();
  const id = params.get('id')?.trim() ?? '';
  return <ForecastOutlookView key={id} id={id} />;
}

function ForecastOutlookView({ id }: { readonly id: string }) {
  const can = useErpCan();
  const toast = useToast();
  const [busy, setBusy] = useState<'train' | 'publish' | null>(null);
  const inFlight = useRef(false);
  const [confirm, setConfirm] = useState(false);
  const [filter, setFilter] = useState<(typeof FILTERS)[number]['value']>('all');
  const [error, setError] = useState<string | null>(null);
  const resource = useReviewResource(id ? `entity:ForecastModel:outlook:${id}` : null, (signal) =>
    callErpFunction<ForecastOutlook>('getForecastOutlook', { id }, signal),
  );
  const outlook = resource.data;
  const model = outlook?.model;
  const summary = useMemo(() => fitSummaryOf(model), [model]);
  const periods = useMemo(() => outlook?.periods ?? [], [outlook]);
  const points = useMemo(() => chartPoints(summary, periods), [summary, periods]);
  const labels = useRefLabels(REF_FIELDS, model ? [model] : []);

  const status = String(model?.status ?? '');
  const mayEdit = can('forecastmodels:update');
  const refreshError = resource.lastError ?? resource.error;
  const canWrite = mayEdit && Boolean(model) && !resource.loading && !refreshError && busy === null;
  const visible = periods.filter((period) => {
    if (filter === 'outside') return landedInRange(period) === false;
    if (filter === 'closed') return period.closed;
    if (filter === 'remaining') return !period.closed;
    return true;
  });
  // The predictions are listed oldest first and may start with closed periods.
  const next = periods.find((period) => !period.closed);
  const tracking = outlook?.tracking ?? null;
  const profile = profileCopy(summary?.profile);
  const replay = summary?.replay ?? null;

  const run = async (step: 'train' | 'publish') => {
    if (
      !canWrite ||
      inFlight.current ||
      (step === 'publish' && (status !== 'trained' || !periods.length))
    )
      return;
    inFlight.current = true;
    setConfirm(false);
    setBusy(step);
    setError(null);
    try {
      await callErpFunction(step === 'train' ? 'trainForecastModel' : 'publishForecast', { id });
      invalidateErpResources('entity:ForecastModel');
      invalidateErpResources('entity:ForecastPrediction');
      toast.push(step === 'train' ? 'Model trained' : 'Forecast published', 'success');
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'The request failed.');
    } finally {
      inFlight.current = false;
      setBusy(null);
    }
  };

  const product = typeof model?.product_id === 'string' ? model.product_id : '';
  const warehouse = typeof model?.warehouse_id === 'string' ? model.warehouse_id : '';
  const scope = [
    labels.get(product) ?? '',
    warehouse ? (labels.get(warehouse) ?? '') : 'All warehouses',
    model?.period === 'week' ? 'Weekly' : 'Monthly',
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <ErpPage
      icon={LineChartIcon}
      eyebrow="Demand forecast"
      title={typeof model?.name === 'string' && model.name ? model.name : 'Demand forecast'}
      description={scope || undefined}
      actions={
        <>
          <ButtonLink
            size="sm"
            variant="quiet"
            to={budgetingPath('forecast-models', id ? `record=${encodeURIComponent(id)}` : '')}
          >
            {mayEdit ? 'Settings' : 'Details'}
          </ButtonLink>
          {mayEdit && model && status === 'trained' && periods.length > 0 && (
            <Btn variant="ghost" disabled={!canWrite} onClick={() => void run('publish')}>
              {busy === 'publish' ? 'Publishing…' : 'Publish'}
            </Btn>
          )}
          {mayEdit && model && (
            <Btn
              variant="primary"
              disabled={!canWrite}
              onClick={() => {
                if (status === 'draft') void run('train');
                else setConfirm(true);
              }}
            >
              {busy === 'train' ? 'Training…' : status === 'draft' ? 'Train' : 'Retrain'}
            </Btn>
          )}
          <RefreshButton
            loading={resource.loading}
            onClick={resource.reload}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {error && <ErpFormError>{error}</ErpFormError>}
        {model && (
          <RecordAutomationBar
            entity="ForecastModel"
            recordId={id}
            recordLabel={typeof model.name === 'string' ? model.name : undefined}
            record={model}
          />
        )}
        {!id && (
          <EmptyState
            icon={<LineChartIcon />}
            title="No forecast model chosen"
            hint="Open a model from the forecast models list."
          />
        )}
        {resource.data && refreshError && (
          <RefreshFailed quiet what="the forecast" error={refreshError} onRetry={resource.reload} />
        )}
        {id && resource.error !== null && !outlook && (
          <LoadFailed
            title="Could not load the forecast"
            error={resource.error}
            onRetry={resource.reload}
          />
        )}
        {id && resource.loading && !outlook && (
          <KpiRow label="Forecast summary">
            <StatTileSkeleton />
            <StatTileSkeleton />
            <StatTileSkeleton />
            <StatTileSkeleton />
          </KpiRow>
        )}
        {outlook && periods.length === 0 && (
          <EmptyState
            icon={<TrendingUpIcon />}
            title={status === 'draft' ? 'Not trained yet' : 'Not trained for this product'}
            hint={
              status === 'draft'
                ? "Training reads this product's sales and returns, picks up their pattern, and predicts the periods ahead."
                : 'The product or warehouse changed after the last training. Retrain to forecast them.'
            }
          />
        )}
        {outlook && periods.length > 0 && (
          <>
            <KpiRow label="Forecast summary">
              <StatTile
                label={next ? `Forecast for ${next.label}` : 'Forecast horizon ended'}
                value={next ? displayQuantity(next.predicted) : 'All periods closed'}
                hint={
                  next && next.lower !== null && next.upper !== null
                    ? `Likely between ${displayQuantity(next.lower)} and ${displayQuantity(next.upper)}`
                    : undefined
                }
                icon={TargetIcon}
              />
              <StatTile
                label="Method"
                value={methodLabel(model?.selected_model_type ?? model?.model_type)}
                hint={
                  model?.model_type === 'auto'
                    ? 'Chosen by replaying the history'
                    : 'Set on the model'
                }
                icon={ActivityIcon}
              />
              <StatTile
                label="Typical miss"
                value={replay ? formatQuantity(replay.rmse) : '—'}
                hint={
                  replay
                    ? replay.wape !== null
                      ? `${replay.wape.toFixed(0)}% of demand, on periods held back`
                      : 'On periods held back'
                    : 'The history is too short to hold periods back'
                }
                icon={CrosshairIcon}
              />
              <StatTile
                label="Demand pattern"
                value={profile.label}
                hint={profile.hint || undefined}
                icon={ShapesIcon}
              />
              <StatTile
                label="Since training"
                value={trackingLabel(tracking)}
                tone={tracking ? driftTone(tracking) : 'neutral'}
                hint={driftHint(tracking, periods)}
                icon={TrendingUpIcon}
              />
            </KpiRow>
            <ErpPanel title="Demand and forecast" collapsible={false}>
              <ForecastChart
                points={points}
                coverage={summary?.coverage_percent ?? 80}
                formatValue={displayQuantity}
              />
            </ErpPanel>
            <ErpPanel title="Predicted periods">
              <ErpToolbar
                label="Forecast periods"
                start={
                  <Segments
                    label="Show periods"
                    options={FILTERS}
                    value={filter}
                    onChange={setFilter}
                  />
                }
                end={
                  <ReportCsvButton
                    title={`Demand forecast ${String(model?.name ?? '')}`}
                    accessibleLabel="Download visible forecast periods as CSV"
                    disabled={!visible.length || Boolean(refreshError)}
                    header={[
                      'Period start',
                      'Period end',
                      'Forecast',
                      'Lower',
                      'Upper',
                      'Sold',
                      'Forecast minus actual',
                      'Status',
                    ]}
                    rows={() =>
                      visible.map((period) => [
                        period.period_start,
                        period.period_end,
                        period.predicted,
                        period.lower,
                        period.upper,
                        period.actual,
                        forecastError(period),
                        periodLabel(period),
                      ])
                    }
                  />
                }
              />
              <DataTable
                label="Predicted periods"
                columns={PERIOD_COLUMNS}
                rows={visible}
                rowKey={periodKey}
                empty={noMatchesEmpty({
                  title: 'No periods match',
                  hint: 'Choose a different period filter.',
                  onClear: () => setFilter('all'),
                })}
              />
            </ErpPanel>
            {summary && summary.candidates.length > 0 && (
              <ErpPanel padded title="How the method was chosen">
                <p className={cn(chromeText.sm, 'mb-2 text-ink3')}>
                  Each method forecast the same held-back periods. A more complex method must
                  improve root mean squared error by at least 5%. Positive bias means the forecast
                  was too high.
                </p>
                <DataTable
                  label="Methods compared"
                  columns={CANDIDATE_COLUMNS}
                  rows={summary.candidates}
                  rowKey={candidateKey}
                  empty={{ icon: <ActivityIcon />, title: 'No methods compared' }}
                />
              </ErpPanel>
            )}
          </>
        )}
      </ErpStack>
      <ConfirmDialog
        open={confirm && canWrite}
        title="Retrain this forecast?"
        body={
          status === 'published'
            ? 'Retraining replaces all predictions and removes this model from replenishment plans until you publish it again.'
            : 'Retraining replaces all predictions and recalculates accuracy from stock movements.'
        }
        confirmLabel="Retrain model"
        cancelLabel="Keep forecast"
        onClose={() => setConfirm(false)}
        onConfirm={() => void run('train')}
      />
    </ErpPage>
  );
}
