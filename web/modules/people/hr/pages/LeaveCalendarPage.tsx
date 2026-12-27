import { useCallback, useMemo } from 'react';
import { CalendarDaysIcon, PalmtreeIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { dayLongLabel, dayRangeLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, monthLabel, showingOf } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { loadEmployeeNames, loadHolidays, loadLeaveOverlapping } from '../lib/data';
import { useLeaveTypeNames, usePatchParams, useWeekend } from '../hooks/hooks';
import { isWeekend } from '../lib/attendance';
import {
  CALENDAR_SPANS,
  calendarRows,
  calendarWindow,
  holidaysInWindow,
  offPerDay,
  shiftAnchor,
  type CalendarSpan,
} from '../lib/leaveCalendar';
import type { LeaveRow } from '../lib/people';
import { LeaveCalendarGrid } from '../components/LeaveCalendarGrid';

type Scope = 'approved' | 'all';
const SCOPES: readonly { readonly value: Scope; readonly label: string }[] = [
  { value: 'approved', label: 'Approved' },
  { value: 'all', label: 'With pending' },
];

async function loadWindow(from: string, to: string, scope: Scope, signal: AbortSignal) {
  const statuses = scope === 'all' ? ['approved', 'pending'] : ['approved'];
  const leave = await loadLeaveOverlapping(from, to, statuses, signal);
  const names = await loadEmployeeNames(
    leave.rows.map((l) => l.employeeId),
    signal,
  );
  return { leave, names };
}

/** `/erp/hr/leave-calendar`: who is off, day by day, for a week or a month. */
export default function LeaveCalendarPage() {
  const today = localIsoDay();
  const [params, update] = usePatchParams();
  const span: CalendarSpan = params.get('span') === 'month' ? 'month' : 'week';
  const scope: Scope = params.get('show') === 'all' ? 'all' : 'approved';
  const rawAnchor = params.get('date');
  const anchor = rawAnchor && isIsoDay(rawAnchor) ? rawAnchor : today;
  const range = useMemo(() => calendarWindow(anchor, span), [anchor, span]);

  const data = useErpResource(
    `entity:LeaveRequest:calendar:${range.from}:${range.to}:${scope}`,
    (signal) => loadWindow(range.from, range.to, scope, signal),
  );
  const holidays = useErpResource(
    `entity:CompanyHoliday:calendar:${range.from}:${range.to}`,
    (signal) => loadHolidays(range.from, range.to, signal),
  );
  const leaveTypes = useLeaveTypeNames();
  const weekend = useWeekend();

  const holidayDays = useMemo(
    () => holidaysInWindow(holidays.data ?? [], range),
    [holidays.data, range],
  );
  const dayOff = useCallback(
    (day: string) => isWeekend(day, weekend) || holidayDays.has(day),
    [weekend, holidayDays],
  );
  const rows = useMemo(
    () =>
      data.data
        ? calendarRows(
            data.data.leave.rows,
            range,
            (id) => data.data?.names.get(id) ?? 'Former employee',
            dayOff,
          )
        : [],
    [data.data, range, dayOff],
  );
  const perDay = useMemo(() => offPerDay(rows, range, dayOff), [rows, range, dayOff]);
  const busiest = perDay.reduce((best, n, i) => (n > (perDay[best] ?? 0) ? i : best), 0);
  const daysOff = rows.reduce((sum, row) => sum + row.daysOff, 0);
  const pendingCount = useMemo(
    () => (data.data?.leave.rows ?? []).filter((l) => l.status === 'pending').length,
    [data.data],
  );
  const move = (delta: number) =>
    update({ date: shiftAnchor(anchor, span, delta) }, { push: true });
  const typeOf = (leave: LeaveRow) => leaveTypes.data?.get(leave.typeId) ?? 'Leave';
  const title =
    span === 'month'
      ? monthLabel(range.from.slice(0, 7), 'long')
      : dayRangeLabel(range.from, range.to);
  const period = span === 'month' ? 'this month' : 'this week';

  return (
    <ErpPage
      size="full"
      icon={CalendarDaysIcon}
      eyebrow="HR"
      title="Leave calendar"
      description="Who is off each day. Public holidays are shaded; pending requests show striped when included."
      actions={
        <RefreshButton
          loading={data.loading || holidays.loading}
          onClick={() => {
            data.reload();
            holidays.reload();
          }}
          updatedAt={[data.updatedAt, holidays.updatedAt]}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Calendar controls"
          sticky
          print="params"
          start={
            <>
              <Segments
                label="Calendar span"
                options={CALENDAR_SPANS}
                value={span}
                onChange={(value) =>
                  update({ span: value === 'week' ? null : value }, { push: true })
                }
              />
              <PeriodStepper
                label={title}
                unit={span}
                onStep={move}
                onToday={() => {
                  if (anchor !== today) update({ date: null }, { push: true });
                }}
                shortcuts
              />
            </>
          }
          end={
            <Segments
              label="Requests shown"
              options={SCOPES}
              value={scope}
              onChange={(value) =>
                update({ show: value === 'approved' ? null : value }, { push: true })
              }
            />
          }
        />

        {data.data && data.lastError && (
          <RefreshFailed quiet what="leave" error={data.lastError} onRetry={data.reload} />
        )}
        {data.error && !data.data ? (
          <LoadFailed title="Could not load leave." error={data.error} onRetry={data.reload} />
        ) : (
          <>
            {!data.data ? (
              <KpiStripSkeleton count={scope === 'all' ? 5 : 4} />
            ) : (
              <KpiRow label="This period at a glance" busy={data.loading || holidays.loading}>
                <StatTile
                  label="People off"
                  value={formatCount(rows.length)}
                  hint={span === 'month' ? 'This month' : 'This week'}
                />
                <StatTile
                  label="Days off"
                  value={formatCount(daysOff)}
                  hint="Working days of leave in view"
                />
                <StatTile
                  label="Busiest day"
                  value={perDay[busiest] ? formatCount(perDay[busiest] ?? 0) : '—'}
                  hint={
                    perDay[busiest] ? dayLongLabel(range.days[busiest] ?? range.from) : 'Nobody off'
                  }
                  tone={(perDay[busiest] ?? 0) > 0 ? 'warn' : 'neutral'}
                />
                <StatTile
                  label="Holidays"
                  value={formatCount(holidayDays.size)}
                  hint={holidays.error ? 'Could not load' : 'Public holidays in view'}
                />
                {scope === 'all' && (
                  <StatTile
                    label="Pending"
                    value={formatCount(pendingCount)}
                    hint="Requests not yet decided"
                    tone={pendingCount > 0 ? 'warn' : 'neutral'}
                  />
                )}
              </KpiRow>
            )}

            <ErpPanel
              title="Who is off"
              description={
                scope === 'all'
                  ? 'Approved leave as solid bars, pending requests striped.'
                  : 'Approved leave, one row per person.'
              }
              count={data.data ? rows.length : undefined}
              landmark
              resetKeys={[range.from, range.to, scope]}
            >
              {!data.data ? (
                <ErpStack
                  tight
                  className="p-[var(--erp-panel-pad,0.75rem)]"
                  role="status"
                  aria-label="Loading leave"
                >
                  {[0, 1, 2, 3].map((n) => (
                    <Skeleton key={n} className="h-8 w-full" />
                  ))}
                </ErpStack>
              ) : rows.length === 0 ? (
                <EmptyState
                  className="py-12"
                  icon={<PalmtreeIcon />}
                  title={`Nobody is off ${period}`}
                  hint={
                    holidayDays.size > 0
                      ? `${countOf(holidayDays.size, 'public holiday')} ${plural(holidayDays.size, 'falls', 'fall')} in this period.`
                      : 'Approved leave shows up here day by day.'
                  }
                  {...(scope === 'approved'
                    ? {
                        action: (
                          <Btn
                            variant="ghost"
                            onClick={() => update({ show: 'all' }, { push: true })}
                          >
                            Include pending requests
                          </Btn>
                        ),
                      }
                    : {})}
                />
              ) : (
                <LeaveCalendarGrid
                  title={title}
                  rows={rows}
                  range={range}
                  perDay={perDay}
                  holidays={holidayDays}
                  today={today}
                  daysOff={daysOff}
                  compact={span === 'month'}
                  typeOf={typeOf}
                />
              )}
            </ErpPanel>
            {data.data?.leave.truncated && (
              <p role="status" className={cn(chromeText.xs, 'text-warn')}>
                {`${showingOf(data.data.leave.rows.length, data.data.leave.total, 'request')} in this period.`}
              </p>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
