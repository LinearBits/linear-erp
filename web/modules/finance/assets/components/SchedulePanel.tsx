import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { CalendarClockIcon, LineChartIcon, Table2Icon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney, monthLabel } from '@erp/kit/format';
import type { EntityPage } from '@erp-platform/api/client';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { TrendChart } from '@erp/components/charts/TrendChart';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { num, type ScheduleMonth, type ScheduleProjection } from '../lib/depreciation';
import { fieldText } from '../lib/format';
import { DEPRECIATION_METHODS } from '../lib/options';
import { CELL, HEAD_ROW, RowsSkeleton } from './ListParts';

type ProjectionView = 'chart' | 'table';
const PROJECTION_MODES: readonly ProjectionView[] = ['chart', 'table'];
const PROJECTION_VIEWS: readonly ViewToggleOption<ProjectionView>[] = [
  { value: 'chart', label: 'Book value chart', icon: LineChartIcon },
  { value: 'table', label: 'Month by month', icon: Table2Icon },
];
const METHOD_LABELS = new Map(DEPRECIATION_METHODS.map((o) => [o.value, o.label]));
const INLINE_LINK = cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline');

/**
 * One depreciation schedule projected month by month to salvage: the months
 * posted at their amounts, then the charges still to come, as a book-value
 * chart or a month table (remembered for the screen, as is whether the table
 * lists the months already posted).
 */
export function SchedulePanel({
  schedules,
  schedule,
  asset,
  projection,
  assetsLoading,
  postedMonths,
  postedHidden = false,
  createTo,
  onPick,
  money,
  currency,
}: {
  readonly schedules: ErpResource<EntityPage>;
  readonly schedule: ErpRecord | undefined;
  readonly asset: ErpRecord | undefined;
  readonly projection: ScheduleProjection | null;
  readonly assetsLoading: boolean;
  /** The schedule's posted months, read for the projection, when the viewer may see them. */
  readonly postedMonths?: ErpResource<EntityPage> | undefined;
  /** The viewer may not read the posted months, so the projection is the plan from the start. */
  readonly postedHidden?: boolean | undefined;
  /** Where a new schedule is added, when the viewer may add one. */
  readonly createTo?: string | undefined;
  readonly onPick: (id: string) => void;
  readonly money: (value: number) => string;
  readonly currency: string | undefined;
}) {
  const [view, setView] = useViewMode(PROJECTION_MODES, 'chart', 'schedule-view');
  const [showPosted, setShowPosted] = useScreenPref<boolean>('schedule:posted-months', true);
  const list = schedules.data?.items ?? [];
  const scheduleId = typeof schedule?.id === 'string' ? schedule.id : '';
  const months = projection?.months ?? [];
  const postedCount = months.filter((m) => m.posted).length;
  const trendPoints = useMemo(
    () =>
      (projection?.months ?? []).map((m) => ({
        date: `${m.month}-01`,
        label: monthLabel(m.month, 'axisYear'),
        value: m.bookValue,
        count: 0,
      })),
    [projection],
  );
  const canChart = trendPoints.length >= 2;
  const tableView = canChart && view === 'table';
  const canHidePosted = tableView && postedCount > 0 && postedCount < months.length;
  const tableMonths = canHidePosted && !showPosted ? months.filter((m) => !m.posted) : months;
  const next = months.find((m) => !m.posted);
  const figures: readonly (readonly [string, string])[] =
    schedule && asset && projection
      ? [
          ['Asset', `${fieldText(asset, 'asset_code')} ${fieldText(asset, 'name')}`.trim()],
          [
            'Method',
            `${METHOD_LABELS.get(fieldText(schedule, 'method')) ?? 'Straight line'}, ${countOf(num(schedule['useful_life_months']), 'month')}`,
          ],
          ...(postedHidden
            ? [['Depreciable', money(projection.depreciable)] as const]
            : [
                [
                  'Posted',
                  `${money(projection.posted)} of ${money(projection.depreciable)}`,
                ] as const,
                [
                  'Next month',
                  next ? `${money(next.charge)} in ${monthLabel(next.month)}` : 'Fully depreciated',
                ] as const,
              ]),
        ]
      : [];

  return (
    <ErpSection
      id="depreciation-schedule"
      title="Depreciation schedule"
      icon={CalendarClockIcon}
      description="One schedule month by month: the months posted, then the charges still to come until salvage."
      landmark
      padded
      resetKeys={[scheduleId]}
    >
      <ErpStack tight>
        {schedules.error && !schedules.data ? (
          <LoadFailed
            title="Could not load the schedules"
            error={schedules.error}
            onRetry={schedules.reload}
            bare
          />
        ) : schedules.loading && !schedules.data ? (
          <RowsSkeleton count={4} label="Loading the schedules" />
        ) : !schedule ? (
          <EmptyState
            className="py-8"
            icon={<CalendarClockIcon />}
            title="No depreciation schedules"
            hint="Add a schedule for a capitalized asset and activate it; the period-end run posts it each month."
            action={
              createTo ? <NewButton noun="schedule" to={createTo} shortcut={false} /> : undefined
            }
          />
        ) : (
          <>
            <ErpToolbar
              label="Projection"
              print="params"
              start={
                <select
                  aria-label="Schedule to project"
                  className={cn(INPUT_CLS, 'erp-select w-56 max-w-full')}
                  value={scheduleId}
                  onChange={(e) => onPick(e.target.value)}
                >
                  {list.map((s) => (
                    <option key={String(s.id)} value={String(s.id)}>
                      {fieldText(s, 'name')}
                    </option>
                  ))}
                </select>
              }
              end={
                asset && projection && canChart ? (
                  <>
                    {canHidePosted && (
                      <ErpSwitch
                        label="Posted months"
                        checked={showPosted}
                        onChange={setShowPosted}
                      />
                    )}
                    <ViewToggle
                      label="Projection layout"
                      options={PROJECTION_VIEWS}
                      value={view}
                      onChange={setView}
                    />
                  </>
                ) : undefined
              }
            />
            {!asset ? (
              assetsLoading ? (
                <RowsSkeleton count={3} label="Loading the schedule’s asset" />
              ) : (
                <p className={cn(chromeText.sm, 'text-ink3')}>
                  The schedule’s asset is not in the register read here.
                </p>
              )
            ) : !projection ? (
              postedMonths?.error ? (
                <LoadFailed
                  title="Could not load the posted months"
                  error={postedMonths.error}
                  onRetry={postedMonths.reload}
                  bare
                />
              ) : postedMonths && !postedMonths.data ? (
                <RowsSkeleton count={3} label="Loading the posted months" />
              ) : (
                <p className={cn(chromeText.sm, 'text-ink3')}>
                  Nothing to project: check the cost, salvage, and useful life.
                </p>
              )
            ) : (
              <>
                <ErpGrid as="dl" min="10rem" label="Schedule figures" className={chromeText.xs}>
                  {figures.map(([label, value]) => (
                    <div
                      key={label}
                      className="min-w-0 rounded-[var(--radius)] bg-[var(--eh-soft,var(--panel2))] px-2.5 py-1.5"
                    >
                      <dt className="text-ink3">{label}</dt>
                      <dd
                        className={cn(chromeText.sm, 'm-0 truncate font-semibold text-ink')}
                        title={value}
                      >
                        {value}
                      </dd>
                    </div>
                  ))}
                </ErpGrid>
                {!canChart ? (
                  <p className={cn(chromeText.sm, 'text-ink3')}>
                    Nothing to project: check the cost, salvage, and useful life.
                  </p>
                ) : (
                  <PanelBoundary what="the projection" resetKeys={[scheduleId, view]} bare>
                    {tableView ? (
                      <ProjectionTable
                        months={tableMonths}
                        endsIn={projection.endsIn}
                        planned={postedHidden}
                        money={money}
                      />
                    ) : (
                      <TrendChart
                        points={trendPoints}
                        title="Book value"
                        description={projectionNote(projection.endsIn, postedHidden)}
                        valueLabel="Book value"
                        formatValue={money}
                        formatAxis={(v) => formatMoney(v, currency, true)}
                      />
                    )}
                  </PanelBoundary>
                )}
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  {postedHidden
                    ? `Reaches salvage in ${monthLabel(projection.endsIn)} as planned; the months posted need access to depreciation entries.`
                    : `${countOf(postedCount, 'month')} posted; reaches salvage in ${monthLabel(projection.endsIn)}.`}{' '}
                  <Link
                    to={`${erpModulePath('assets', 'schedules')}?record=${encodeURIComponent(scheduleId)}`}
                    className={INLINE_LINK}
                  >
                    Open the schedule
                  </Link>
                  {!postedHidden && (
                    <>
                      {' · '}
                      <Link
                        to={`${erpModulePath('assets', 'depreciation')}?f.schedule_id=${encodeURIComponent(scheduleId)}&status=all`}
                        className={INLINE_LINK}
                      >
                        Its posted months
                      </Link>
                    </>
                  )}
                </p>
              </>
            )}
          </>
        )}
      </ErpStack>
    </ErpSection>
  );
}

/** What the chart and table show, as read out to assistive technology. */
function projectionNote(endsIn: string, planned: boolean): string {
  return planned
    ? `Book value month by month as planned until ${monthLabel(endsIn)}.`
    : `Book value month by month until ${monthLabel(endsIn)}; months not yet posted are projected.`;
}

/** The projection as a scrollable month table: charge, book value after, posted or projected. */
function ProjectionTable({
  months,
  endsIn,
  planned,
  money,
}: {
  readonly months: readonly ScheduleMonth[];
  readonly endsIn: string;
  /** The posted months are not known, so every month is the plan. */
  readonly planned: boolean;
  readonly money: (value: number) => string;
}) {
  return (
    <div
      role="region"
      aria-label="Schedule month by month"
      tabIndex={0}
      className={cn(
        focusRing,
        'max-h-[22rem] overflow-auto rounded-[var(--radius)] border border-edge print:max-h-none print:overflow-visible',
      )}
    >
      <table className="w-full min-w-[26rem]">
        <caption className="sr-only">{projectionNote(endsIn, planned)}</caption>
        <thead className="sticky top-0 bg-panel print:static">
          <tr className={HEAD_ROW}>
            <th scope="col" className={cn(CELL, 'text-start font-medium')}>
              Month
            </th>
            <th scope="col" className={cn(CELL, 'text-end font-medium')}>
              Charge
            </th>
            <th scope="col" className={cn(CELL, 'text-end font-medium')}>
              Book value
            </th>
            <th scope="col" className={cn(CELL, 'text-start font-medium')}>
              <span className="sr-only">State</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {months.map((m) => (
            <tr
              key={m.month}
              className={cn(
                chromeText.sm,
                'border-b border-edge last:border-0',
                !m.posted && 'text-ink3',
              )}
            >
              <th
                scope="row"
                className={cn(CELL, 'text-start font-medium', m.posted ? 'text-ink' : 'text-ink2')}
              >
                {monthLabel(m.month)}
              </th>
              <td className={cn(CELL, 'erp-num')}>{money(m.charge)}</td>
              <td className={cn(CELL, 'erp-num', m.posted && 'font-medium text-ink')}>
                {money(m.bookValue)}
              </td>
              <td className={cn(CELL, chromeText.xs)}>
                {m.posted ? 'Posted' : planned ? 'Planned' : 'Projected'}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
