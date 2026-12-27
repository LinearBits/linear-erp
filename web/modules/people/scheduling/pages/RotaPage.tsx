import { useMemo, useState } from 'react';
import {
  AlertTriangleIcon,
  CalendarRangeIcon,
  ClockIcon,
  FileClockIcon,
  SendIcon,
  UsersIcon,
  type LucideIcon,
} from 'lucide-react';
import { announce, Btn, cn, EmptyState, INPUT_CLS, Notice, Skeleton } from '@linearbits/sdk/ui';
import { addDays, dayRangeLabel, localDayStart, localIsoDay } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import { formatFieldValue } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed as CompactLoadFailed, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow, LoadFailed, NoMatches } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { CoverageHeatmap } from '../components/CoverageHeatmap';
import { RotaTable } from '../components/RotaTable';
import { ScheduleSheet, ShiftSheet } from '../components/RotaSheets';
import { newShiftPath } from '../lib/paths';
import {
  buildRota,
  dayCoverage,
  hourlyCoverage,
  hoursLabel,
  overlappingShifts,
  peakHour,
  schedulesInWeek,
  shiftsStartingIn,
  weekDays,
} from '../lib/rota';
import {
  anchorFrom,
  EMPLOYEE_REF,
  SCHEDULE_FIELDS,
  scheduleName,
  scopeShifts,
  SHIFT_FIELDS,
  STATUS_FIELD,
  STATUS_VIEW_IDS,
  STATUS_VIEWS,
  statusOf,
  type StatusView,
} from '../lib/rotaView';

const SHOWN_STATUS = '[role="group"][aria-label="Shifts to show"] [aria-pressed="true"]';

interface Tile {
  readonly label: string;
  readonly value: string;
  readonly hint: string;
  readonly icon: LucideIcon;
  readonly tone?: 'warn' | 'bad' | undefined;
}

/**
 * `/erp/scheduling/rota`: the week rota (linear-erp Shifts and Schedules as a
 * grid) — who works which day, their hours, overlaps, and the schedule's
 * publish and cancel steps. The week (`?week=`) and schedule (`?schedule=`)
 * live in the URL; a week step is a history entry.
 */
export default function RotaPage() {
  const can = useErpCan();
  const [weekParam, setWeek] = useQueryParam('week', '');
  const start = useMemo(() => anchorFrom(weekParam || null), [weekParam]);
  const days = useMemo(() => weekDays(start), [start]);
  const today = localIsoDay();
  const [scheduleId, setScheduleId] = useQueryParam('schedule', '');
  const [view, setView] = useScreenPref<StatusView>('shifts', 'live', {
    allowed: STATUS_VIEW_IDS,
  });
  const [openShift, setOpenShift] = useState<string | null>(null);
  const [scheduleOpen, setScheduleOpen] = useState(false);

  const stepWeek = (step: number) => setWeek(addDays(days[0]!, step * 7), { push: true });

  const schedules = useErpResource('entity:Schedule:rota', (signal) =>
    listEntities('Schedule', { size: 200, sort: '-created_at', fields: SCHEDULE_FIELDS, signal }),
  );
  // The week's shifts by their start on the company's days, as the rota lays them out.
  const weekFrom = localDayStart(days[0]!);
  const weekTo = localDayStart(addDays(days[6]!, 1));
  const shifts = useErpResource(`entity:Shift:rota:${weekFrom}`, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('Shift', {
          page,
          size,
          sort: 'shift_start',
          filter: { shift_start: { $gte: weekFrom, $lt: weekTo } },
          fields: SHIFT_FIELDS,
          signal,
        }),
      { maxPages: 5 },
    ),
  );

  const weekSchedules = useMemo(
    () => schedulesInWeek(schedules.data?.items ?? [], days[0]!, days[6]!),
    [schedules.data, days],
  );
  const schedule = weekSchedules.find((s) => s.id === scheduleId);
  const chosen = schedule ?? schedules.data?.items.find((s) => s.id === scheduleId);
  const all = useMemo(() => shifts.data?.items ?? [], [shifts.data]);
  const scoped = useMemo(() => scopeShifts(all, scheduleId, view), [all, scheduleId, view]);
  const rows = useMemo(() => buildRota(scoped, days), [scoped, days]);
  const hiddenByStatus = useMemo(
    () =>
      view !== 'all' &&
      rows.length === 0 &&
      shiftsStartingIn(scopeShifts(all, scheduleId, 'all'), days) > 0,
    [view, rows.length, all, scheduleId, days],
  );
  const weekShifts = useMemo(() => rows.flatMap((r) => [...r.days.values()].flat()), [rows]);
  const overlaps = useMemo(() => overlappingShifts(weekShifts), [weekShifts]);
  const cover = useMemo(() => dayCoverage(rows, days), [rows, days]);
  const hourly = useMemo(() => hourlyCoverage(scoped, days), [scoped, days]);
  const refs = useRefLabels(EMPLOYEE_REF, weekShifts);
  const totalHours = rows.reduce((sum, r) => sum + r.hours, 0);
  const drafts = weekShifts.filter((s) => statusOf(s) === 'draft').length;
  const shiftRecord = openShift ? (all.find((s) => s.id === openShift) ?? null) : null;
  const loading = (shifts.loading && !shifts.data) || (schedules.loading && !schedules.data);
  const refreshing = shifts.loading || schedules.loading;
  const failed = Boolean(shifts.error && !shifts.data);
  const error = shifts.error ?? schedules.error;
  const refreshFailed =
    (!shifts.error || Boolean(shifts.data)) && (!schedules.error || Boolean(schedules.data));
  const canCreateShift = can('shifts:create');
  const reload = () => {
    shifts.reload();
    schedules.reload();
  };

  /** Speaks what a schedule or status choice leaves on the rota; "No matches" speaks for itself. */
  const announceShown = (nextSchedule: string, nextView: StatusView) => {
    if (!shifts.data) return;
    const shown = shiftsStartingIn(scopeShifts(all, nextSchedule, nextView), days);
    if (shown > 0) announce(`${countOf(shown, 'shift')} this week`);
    else if (shiftsStartingIn(scopeShifts(all, nextSchedule, 'all'), days) === 0) {
      announce('No shifts this week');
    }
  };
  const chooseView = (next: StatusView) => {
    setView(next);
    announceShown(scheduleId, next);
  };
  const chooseSchedule = (next: string) => {
    setScheduleId(next || null);
    announceShown(next, view);
  };

  const tiles: readonly Tile[] = [
    {
      label: 'Shifts',
      value: formatCount(weekShifts.filter((s) => statusOf(s) !== 'cancelled').length),
      hint: scheduleId ? scheduleName(chosen) : 'All schedules',
      icon: CalendarRangeIcon,
    },
    { label: 'Hours', value: hoursLabel(totalHours), hint: 'Scheduled this week', icon: ClockIcon },
    {
      label: 'People',
      value: formatCount(rows.filter((r) => r.shifts > 0).length),
      hint: 'With a shift this week',
      icon: UsersIcon,
    },
    {
      label: 'Unpublished',
      value: formatCount(drafts),
      hint: 'Draft shifts employees cannot see',
      icon: FileClockIcon,
      tone: drafts > 0 ? 'warn' : undefined,
    },
    {
      label: 'Overlaps',
      value: formatCount(overlaps.size),
      hint: 'Shifts that clash for one person',
      icon: AlertTriangleIcon,
      tone: overlaps.size > 0 ? 'bad' : undefined,
    },
  ];

  return (
    <ErpPage
      size="default"
      icon={CalendarRangeIcon}
      eyebrow="Staff scheduling"
      title="Week rota"
      description="Who works each day of the week, from the shifts on your schedules. Publish a schedule to send its shifts to the employees."
      actions={
        <>
          {schedule && can('schedules:edit') && (
            <Btn
              variant="ghost"
              icon={<SendIcon className="size-3.5" />}
              onClick={() => setScheduleOpen(true)}
            >
              Schedule steps
            </Btn>
          )}
          {canCreateShift && <NewButton noun="shift" to={newShiftPath} />}
          <RecordAutomationBar entity="Shift" />
          <RefreshButton
            loading={refreshing}
            onClick={reload}
            updatedAt={[shifts.updatedAt, schedules.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Scheduling quick actions"
          actions={
            [
              {
                id: 'check',
                label: 'Roster check',
                icon: AlertTriangleIcon,
                to: '/erp/scheduling/check',
                primary: overlaps.size > 0,
              },
              { id: 'shifts', label: 'Shifts', icon: ClockIcon, to: '/erp/scheduling/shifts' },
              {
                id: 'schedules',
                label: 'Schedules',
                icon: CalendarRangeIcon,
                to: '/erp/scheduling/schedules',
              },
              {
                id: 'leave',
                label: 'Leave calendar',
                icon: UsersIcon,
                to: '/erp/hr/leave-calendar',
              },
            ] satisfies StudioQuickAction[]
          }
        />
        <ErpToolbar
          label="Rota week and filters"
          sticky
          print="params"
          start={
            <>
              <PeriodStepper
                label={dayRangeLabel(days[0]!, days[6]!)}
                unit="week"
                onStep={stepWeek}
                onToday={() => {
                  if (weekParam) setWeek(null, { push: !days.includes(today) });
                }}
                todayLabel="This week"
                shortcuts
              />
              <select
                aria-label="Schedule"
                title="Schedule"
                className={cn(INPUT_CLS, 'erp-select w-56 max-w-full')}
                value={scheduleId}
                onChange={(e) => chooseSchedule(e.target.value)}
              >
                <option value="">All schedules this week</option>
                {weekSchedules.map((s) => (
                  <option key={String(s.id)} value={String(s.id)}>
                    {`${scheduleName(s)} · ${formatFieldValue(STATUS_FIELD, s)}`}
                  </option>
                ))}
                {scheduleId && !schedule && (
                  <option value={scheduleId}>
                    {chosen
                      ? `${scheduleName(chosen)} · ${formatFieldValue(STATUS_FIELD, chosen)}`
                      : scheduleName(undefined)}
                  </option>
                )}
              </select>
            </>
          }
          end={
            <Segments
              label="Shifts to show"
              options={STATUS_VIEWS}
              value={view}
              onChange={chooseView}
            />
          }
        />

        {failed ? (
          <LoadFailed title="Could not load the rota" error={shifts.error} onRetry={reload} />
        ) : (
          <>
            {error && (
              <CompactLoadFailed
                quiet={refreshFailed}
                what="the rota"
                error={error}
                onRetry={reload}
              />
            )}

            {loading ? (
              <KpiStripSkeleton count={tiles.length} />
            ) : (
              <KpiRow label="Week at a glance" busy={refreshing}>
                {tiles.map((t) => (
                  <StatTile
                    key={t.label}
                    label={t.label}
                    value={t.value}
                    hint={t.hint}
                    icon={t.icon}
                    tone={t.tone}
                  />
                ))}
              </KpiRow>
            )}

            {shifts.data?.truncated && (
              <Notice
                badge="Sample"
                badgeTone="warning"
                title={`Showing the first ${formatCount(all.length)} of ${formatCount(shifts.data.total)} shifts this week`}
                description="Later shifts this week are not on the rota. Use the shifts list, filtered by schedule, for the full week."
              />
            )}

            {loading ? (
              <Skeleton
                className="h-56 w-full rounded-[var(--radius)]"
                ariaLabel="Loading the rota"
              />
            ) : hiddenByStatus ? (
              <NoMatches
                hint="The week’s shifts are hidden by “Shifts to show”."
                clearLabel="Show every status"
                onClear={() => chooseView('all')}
                focusAfterClear={SHOWN_STATUS}
              />
            ) : rows.length === 0 ? (
              <EmptyState
                icon={<CalendarRangeIcon />}
                title="No shifts this week"
                hint={
                  scheduleId
                    ? 'This schedule has no shifts in the week.'
                    : 'Add shifts to a schedule, or step to another week.'
                }
                action={
                  canCreateShift ? (
                    <ButtonLink to={newShiftPath} variant="primary">
                      New shift
                    </ButtonLink>
                  ) : undefined
                }
              />
            ) : (
              <>
                <RotaTable
                  rows={rows}
                  days={days}
                  today={today}
                  cover={cover}
                  overlaps={overlaps}
                  names={refs}
                  onOpen={setOpenShift}
                />
                <CoverageHeatmap cover={hourly} peak={peakHour(hourly)} />
              </>
            )}
          </>
        )}
      </ErpStack>

      <ShiftSheet shift={shiftRecord} names={refs} onClose={() => setOpenShift(null)} />
      <ScheduleSheet
        schedule={schedule}
        open={scheduleOpen}
        names={refs}
        onClose={() => setScheduleOpen(false)}
      />
    </ErpPage>
  );
}
