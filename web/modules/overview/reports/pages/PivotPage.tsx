import { useMemo, useState, type ReactNode } from 'react';
import { BarChart3Icon, Grid3x3Icon, LockIcon, Table2Icon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import {
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { loadPivotRecords, PIVOT_MAX_PAGES, PIVOT_PAGE_SIZE } from '../lib/data';
import {
  buildPivot,
  countedRecords,
  currencyNote,
  DEFAULT_PIVOT_PERIOD,
  drillLink,
  isPivotPeriod,
  kindNote,
  largestRow,
  measureIsMoney,
  measureLabel,
  measureToken,
  OTHER_KEY,
  parseMeasure,
  pivotCellRecords,
  pivotCsvRows,
  pivotCurrency,
  PIVOT_PERIODS,
  recordCurrencies,
  type PivotMeasure,
  type PivotPeriod,
} from '../lib/pivot';
import { PIVOT_ENTITIES, recordNoun } from '../lib/pivotCatalog';
import { pivotChart } from '../lib/pivotChart';
import { isPivotView, suggestPivotName, type PivotSetup, type PivotView } from '../lib/savedPivots';
import { PivotBars } from '../components/PivotBars';
import {
  PivotDrilldownSheet,
  type PivotDrilldownSelection,
} from '../components/PivotDrilldownSheet';
import { PivotGrid } from '../components/PivotGrid';
import { PivotSettings } from '../components/PivotSettings';
import { EmptyPanel, Notice, ReportLoading } from '../components/ReportParts';
import { PivotLibrary } from '../components/PivotLibrary';
import { PivotRelationships } from '../components/PivotRelationships';
import { useModuleOn } from '../hooks/useModuleOn';
import { useQueryPatch } from '../hooks/useReportParams';
import { useSavedPivots } from '../hooks/useSavedPivots';

const VIEW_OPTIONS: readonly ViewToggleOption<PivotView>[] = [
  { value: 'table', label: 'Table', icon: Table2Icon },
  { value: 'chart', label: 'Chart', icon: BarChart3Icon },
];
const MAX_RECORDS = PIVOT_PAGE_SIZE * PIVOT_MAX_PAGES;

/** `/erp/reports/pivot`: group any record type by one or two fields and total a measure. */
export default function PivotPage() {
  const [params, update] = useQueryPatch();
  const can = useErpCan();
  const on = useModuleOn();
  const { data: bootstrap } = useErpBootstrap();
  const currency = useErpCurrency();
  const [heat, setHeat] = useScreenPref<boolean>('heatmap', true);
  const available = useMemo(
    () => PIVOT_ENTITIES.filter((e) => on(e.backendModules) && can(e.permission)),
    [on, can],
  );
  const entity = available.find((e) => e.id === params.get('entity')) ?? available[0];
  const rowDim =
    entity?.dimensions.find((d) => d.id === params.get('rows')) ?? entity?.dimensions[0];
  const colParam = params.get('cols');
  const colDim = entity?.dimensions.find((d) => d.id === colParam && d.id !== rowDim?.id) ?? null;
  const measure: PivotMeasure = entity
    ? parseMeasure(params.get('measure'), entity)
    : { aggregate: 'count', field: null };
  const rawPeriod = params.get('period');
  const period: PivotPeriod = isPivotPeriod(rawPeriod) ? rawPeriod : DEFAULT_PIVOT_PERIOD;
  const rawView = params.get('view');
  const view: PivotView = isPivotView(rawView) ? rawView : 'table';
  const today = localIsoDay();
  const [saved, updateSaved] = useSavedPivots();
  const [drilldown, setDrilldown] = useState<{
    table: ReturnType<typeof buildPivot>;
    selection: PivotDrilldownSelection;
  } | null>(null);

  const resource = useReviewResource(
    entity ? `reports:pivot:${entity.id}:${period}:${today}` : null,
    (signal) =>
      entity
        ? loadPivotRecords(entity, period, today, signal)
        : Promise.reject(new Error('No entity')),
  );
  const items = resource.data?.items;
  const counted = useMemo(
    () => (items && entity ? countedRecords(items, entity, [rowDim, colDim]) : null),
    [items, entity, rowDim, colDim],
  );
  const table = useMemo(
    () => (counted && rowDim ? buildPivot(counted.records, rowDim, colDim, measure) : null),
    // `measure` is rebuilt from the URL each render; its token is the dependency.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [counted, rowDim, colDim, measureToken(measure)],
  );
  const currencies = useMemo(
    () => (counted && entity ? recordCurrencies(counted.records, entity, currency) : []),
    [counted, entity, currency],
  );
  const notes =
    counted && entity
      ? {
          counted: counted.note,
          kind: kindNote(counted.records, entity, measure, [rowDim, colDim]),
          currency: currencyNote(currencies, entity, measure, [rowDim, colDim]),
        }
      : null;

  const money = entity ? measureIsMoney(measure, entity) : false;
  const moneyCurrency = pivotCurrency(currencies, currency);
  const format = (value: number) =>
    money
      ? formatMoney(value, moneyCurrency)
      : measure.aggregate === 'count'
        ? formatCount(value)
        : formatQuantity(value);
  const valueLabel = entity ? measureLabel(measure, entity) : '';
  const csv = useMemo(
    () => (table && rowDim ? pivotCsvRows(table, rowDim, colDim, valueLabel) : null),
    [table, rowDim, colDim, valueLabel],
  );
  const chart = useMemo(
    () => (table && view === 'chart' ? pivotChart(table, measure.aggregate === 'avg') : null),
    [table, view, measure.aggregate],
  );
  const setup: PivotSetup | null =
    entity && rowDim
      ? {
          entity: entity.id,
          rows: rowDim.id,
          cols: colDim?.id ?? '',
          measure: measure.aggregate === 'count' ? '' : measureToken(measure),
          period: period === DEFAULT_PIVOT_PERIOD ? '' : period,
          view,
        }
      : null;

  let body: ReactNode;
  if (!bootstrap) {
    body = (
      <ReportLoading label="Grouping the records" tiles={4}>
        <Skeleton className="h-72" />
      </ReportLoading>
    );
  } else if (!entity || !rowDim) {
    body = (
      <EmptyState
        className="py-12"
        icon={<LockIcon />}
        title="Nothing to pivot for your role"
        hint="The pivot builder groups sales, invoices, customers, stock and people records. Your role can read none of them in this workspace."
      />
    );
  } else if (table && resource.data) {
    const data = resource.data;
    const biggest = largestRow(table);
    const records = entity.label.toLowerCase();
    const rowName = rowDim.label.toLowerCase();
    const colName = colDim?.label.toLowerCase();
    const byline = chart
      ? `By ${rowName}${chart.stacked && colName ? `, stacked by ${colName}` : ''}`
      : `By ${rowName}${colName ? ` and ${colName}` : ''}`;
    const periodLabel = PIVOT_PERIODS.find((p) => p.value === period)?.label ?? '';
    const periodText = period === 'all' ? periodLabel : `Last ${periodLabel}`;
    const otherLabel = table.cols.find((c) => c.key === OTHER_KEY)?.label ?? 'Other';
    body = (
      <>
        <KpiRow label="Pivot totals">
          <StatTile
            label={valueLabel}
            value={format(table.total)}
            hint={`${formatCount(table.records)} ${recordNoun(entity, table.records)}`}
          />
          <StatTile
            label={`${rowDim.label} groups`}
            value={formatCount(table.rows.length)}
            hint={
              colDim
                ? `× ${countOf(table.cols.length, `${colDim.label.toLowerCase()} value`)}`
                : 'Rows in the table'
            }
          />
          <StatTile
            label="Largest group"
            value={biggest >= 0 ? (table.rows[biggest]?.label ?? '—') : '—'}
            hint={biggest >= 0 ? format(table.rowTotals[biggest] ?? 0) : 'No records'}
          />
          <StatTile
            label="Records read"
            value={formatCount(data.items.length)}
            hint={
              data.truncated
                ? `of ${formatCount(data.total)}: the newest only`
                : 'Every record in the period'
            }
            tone={data.truncated ? 'warn' : 'neutral'}
          />
        </KpiRow>
        {notes?.counted && <Notice>{notes.counted}</Notice>}
        {notes?.kind && <Notice tone="warn">{notes.kind}</Notice>}
        {notes?.currency && <Notice tone="warn">{notes.currency}</Notice>}
        {data.truncated && (
          <Notice tone="warn">
            This pivot groups the newest {formatCount(MAX_RECORDS)} of {formatCount(data.total)}{' '}
            {records}. Pick a shorter period to include them all.
          </Notice>
        )}
        {table.rows.length === 0 ? (
          <EmptyPanel
            icon={<Table2Icon />}
            title={`No ${records} in this period`}
            hint="Pick a longer period, or another record type."
          />
        ) : (
          <ErpSection
            title={valueLabel}
            description={`${byline} · ${periodText}`}
            count={table.rows.length}
            collapsible={false}
            landmark
            padded={chart !== null}
            resetKeys={[entity.id, rowDim.id, colDim?.id, measureToken(measure), period, view]}
          >
            {chart ? (
              <PivotBars
                chart={chart}
                title={valueLabel}
                rowLabel={rowDim.label}
                colLabel={colDim?.label ?? null}
                format={format}
                linkFor={(row) => {
                  const header = table.rows[row];
                  return header ? drillLink(entity, rowDim, header) : null;
                }}
              />
            ) : (
              <PivotGrid
                table={table}
                entity={entity}
                rowDim={rowDim}
                colDim={colDim}
                valueLabel={valueLabel}
                format={format}
                heat={heat}
                onDrillCell={(r, c) => {
                  if (!counted) return;
                  const rowHeader = table.rows[r];
                  if (!rowHeader) return;
                  const colHeader = c !== null ? (table.cols[c] ?? null) : null;
                  const visibleCols = new Set(
                    table.cols.map((col) => col.key).filter((k) => k !== OTHER_KEY),
                  );
                  const matching = pivotCellRecords(
                    counted.records,
                    rowDim,
                    colDim,
                    rowHeader.key,
                    colHeader ? colHeader.key : null,
                    visibleCols,
                  );
                  const val = c !== null ? (table.cells[r]?.[c] ?? 0) : (table.rowTotals[r] ?? 0);
                  setDrilldown({
                    table,
                    selection: {
                      rowKey: rowHeader.key,
                      rowLabel: rowHeader.label,
                      colKey: colHeader?.key ?? null,
                      colLabel: colHeader?.label ?? null,
                      valueText: format(val),
                      records: matching,
                    },
                  });
                }}
              />
            )}
            {table.foldedCols > 0 && colName && (
              <p
                className={cn(
                  chromeText.xs,
                  'text-ink3',
                  chart ? 'mt-2' : 'border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2',
                )}
              >
                {countOf(table.foldedCols, `more ${colName} value`)}{' '}
                {plural(table.foldedCols, 'is', 'are')} folded into &ldquo;{otherLabel}&rdquo;. The
                CSV lists the table as shown.
              </p>
            )}
          </ErpSection>
        )}
      </>
    );
  } else if (resource.error) {
    body = (
      <LoadFailed
        title="The records could not load"
        error={resource.error}
        onRetry={resource.reload}
      />
    );
  } else {
    body = (
      <ReportLoading label="Grouping the records" tiles={4}>
        <Skeleton className="h-72" />
      </ReportLoading>
    );
  }

  return (
    <ErpPage
      size="full"
      icon={Grid3x3Icon}
      eyebrow="Reports"
      title="Pivot builder"
      description="Group any record type by one or two fields and total a measure. Rows open the matching records; the table downloads as CSV."
      actions={
        entity &&
        rowDim && (
          <>
            <ReportCsvButton
              title={`Pivot ${entity.label} by ${rowDim.label}${colDim ? ` and ${colDim.label}` : ''}`}
              header={csv?.[0]?.map(String) ?? [rowDim.label, valueLabel]}
              rows={() => csv?.slice(1) ?? []}
              disabled={!table || table.rows.length === 0}
            />
            <RefreshButton
              loading={resource.loading}
              onClick={resource.reload}
              updatedAt={resource.updatedAt}
            />
          </>
        )
      }
    >
      <div
        className={cn(
          'min-w-0',
          setup && 'grid items-start gap-3 xl:grid-cols-[15rem_minmax(0,1fr)]',
        )}
      >
        {entity && rowDim && setup && (
          <PivotLibrary
            available={available}
            current={setup}
            saved={saved}
            onChange={updateSaved}
            suggestedName={suggestPivotName(entity.label, rowDim.label, colDim?.label ?? null)}
          />
        )}
        <div className="min-w-0">
          <ErpStack>
            {entity && rowDim && (
              <>
                <PivotSettings
                  available={available}
                  entity={entity}
                  rowDim={rowDim}
                  colDim={colDim}
                  measure={measure}
                  update={update}
                />
                <ErpToolbar
                  label="Pivot view"
                  print="params"
                  start={
                    <>
                      <Segments
                        label="Period"
                        options={PIVOT_PERIODS}
                        value={period}
                        onChange={(next) =>
                          update({ period: next === DEFAULT_PIVOT_PERIOD ? null : next })
                        }
                      />
                      <span className={cn(chromeText.xs, 'text-ink3')}>
                        {period === 'all'
                          ? `Every record, by ${entity.dateLabel.toLowerCase()}`
                          : `By ${entity.dateLabel.toLowerCase()}, up to today`}
                      </span>
                    </>
                  }
                  end={
                    <>
                      {view === 'table' && colDim && (
                        <ErpSwitch checked={heat} onChange={setHeat} label="Heat map" />
                      )}
                      <ViewToggle
                        label="Show as"
                        options={VIEW_OPTIONS}
                        value={view}
                        onChange={(next) =>
                          update({ view: next === 'table' ? null : next }, { push: true })
                        }
                      />
                    </>
                  }
                />
              </>
            )}
            {resource.data && resource.lastError && (
              <RefreshFailed
                quiet
                what="the records"
                error={resource.lastError}
                onRetry={resource.reload}
              />
            )}
            {entity && <PivotRelationships available={available} reportEntity={entity} />}
            {body}
          </ErpStack>
        </div>
      </div>
      {entity && (
        <PivotDrilldownSheet
          selection={drilldown && drilldown.table === table ? drilldown.selection : null}
          measure={measure}
          entity={entity}
          currency={moneyCurrency}
          onClose={() => setDrilldown(null)}
        />
      )}
    </ErpPage>
  );
}
