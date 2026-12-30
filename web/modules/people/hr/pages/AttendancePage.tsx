import { useMemo } from 'react';
import {
  AlarmClockIcon,
  CalendarClockIcon,
  CalendarX2Icon,
  CircleSlashIcon,
  ClockIcon,
  ListChecksIcon,
  PercentIcon,
  UserCheckIcon,
} from 'lucide-react';
import { Btn, cn, EmptyState, INPUT_CLS, Notice, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, localIsoDay } from '@erp/kit/days';
import { formatCount, formatPercent, monthLabel, showingOf } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { ErpColumns, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { loadAttendanceBetween, loadHolidays, loadLeaveOverlapping } from '../lib/data';
import { useDepartments, usePatchParams, useStaff, useWeekend } from '../hooks/hooks';
import { useEmployeeNames } from '../hooks/useEmployeeNames';
import { attendanceGrid, clockedInAt, hoursText, monthOf, visibleDays } from '../lib/attendance';
import { calendarWindow, holidaysInWindow, shiftAnchor } from '../lib/leaveCalendar';
import { AttendanceLegend, AttendanceMonthGrid } from '../components/AttendanceMonthGrid';
import { ClockCard } from '../components/ClockCard';
import { NotOnTimesheet } from '../components/NotOnTimesheet';

type Show = 'all' | 'issues' | 'late' | 'absent' | 'unrecorded';
const SHOWS: readonly { readonly value: Show; readonly label: string }[] = [
  { value: 'all', label: 'Everyone' },
  { value: 'issues', label: 'Late, absent or missing' },
  { value: 'late', label: 'Late' },
  { value: 'absent', label: 'Absent' },
  { value: 'unrecorded', label: 'Missing' },
];
const ORDERS = [
  { value: 'name', label: 'Name' },
  { value: 'hours', label: 'Most hours' },
  { value: 'late', label: 'Most late arrivals' },
  { value: 'absent', label: 'Most absences' },
  { value: 'unrecorded', label: 'Most missing days' },
] as const;
type Order = (typeof ORDERS)[number]['value'];

/**
 * `/erp/hr/time-clock`: the member's own clock (`clockAttendance`) over a
 * month of everyone's attendance, one cell per person and day, with approved
 * leave, holidays and weekends filled in and the gaps nobody recorded shown.
 */
export default function AttendancePage() {
  const today = localIsoDay();
  const [params, patch] = usePatchParams();
  const month = monthOf(params.get('month'), today);
  const departmentId = params.get('dept') ?? '';
  const [show, setShow] = useQueryParam<Show>('show', 'all', {
    allowed: SHOWS.map((item) => item.value),
  });
  const [order, setOrder] = useQueryParam<Order>('sort', 'name', {
    allowed: ORDERS.map((item) => item.value),
  });
  const [query, setQuery] = useQueryText('q');
  const span = useMemo(() => calendarWindow(`${month}-01`, 'month'), [month]);

  const setParam = (key: string, value: string | null) =>
    patch({ [key]: value || null }, { push: true });
  const clearFilters = () => {
    setQuery('');
    patch({ dept: null, show: null, q: null }, { push: true });
  };
  const [showWeekends, setShowWeekends] = useScreenPref<boolean>('weekends', true);

  const timesheetsOn = useBackendModuleOn();
  const staff = useStaff();
  const departments = useDepartments();
  const weekend = useWeekend();
  const records = useErpResource(`entity:Attendance:hr-month:${month}`, (signal) =>
    loadAttendanceBetween(span.from, span.to, signal),
  );
  const leave = useErpResource(`entity:LeaveRequest:hr-month:${month}`, (signal) =>
    loadLeaveOverlapping(span.from, span.to, ['approved'], signal),
  );
  const holidays = useErpResource(`entity:CompanyHoliday:hr-month:${month}`, (signal) =>
    loadHolidays(span.from, span.to, signal),
  );
  // Whatever month is shown: an overnight shift is stamped on the day it began,
  // and the company's day can be a day off the viewer's.
  const recent = useErpResource(`entity:Attendance:hr-now:${today}`, (signal) =>
    loadAttendanceBetween(addDays(today, -1), addDays(today, 1), signal),
  );

  const people = useMemo(() => staff.data?.rows ?? [], [staff.data]);
  // Someone who left mid-month still has their days on the grid.
  const recordedIds = useMemo(
    () => (records.data?.rows ?? []).map((r) => r.employeeId),
    [records.data],
  );
  const { missingIds: formerIds, nameOf } = useEmployeeNames(people, recordedIds);

  const employeeIds = useMemo(() => {
    const inDept = people.filter((p) => !departmentId || p.departmentId === departmentId);
    const ids = inDept.map((p) => p.id);
    return departmentId ? ids : [...ids, ...formerIds];
  }, [people, departmentId, formerIds]);

  const grid = useMemo(
    () =>
      attendanceGrid({
        employeeIds,
        days: span.days,
        records: records.data?.rows ?? [],
        leave: leave.data?.rows ?? [],
        holidays: new Set(holidaysInWindow(holidays.data ?? [], span).keys()),
        today,
        weekend,
        hired: new Map(people.flatMap((p) => (p.hireDate ? [[p.id, p.hireDate]] : []))),
      }),
    [employeeIds, span, records.data, leave.data, holidays.data, today, weekend, people],
  );
  const daysOffKnown = Boolean(leave.data && holidays.data);
  const missingKnown = daysOffKnown && !records.data?.truncated && !leave.data?.truncated;
  const search = query.trim().toLocaleLowerCase();
  const rows = useMemo(() => {
    const candidates = missingKnown
      ? grid.rows
      : grid.rows.map((row) => ({ ...row, unrecorded: 0 }));
    const matches = candidates.filter((row) => {
      if (search && !nameOf(row.employeeId).toLocaleLowerCase().includes(search)) return false;
      if (show === 'all') return true;
      if (show === 'issues') return row.late + row.absent + row.unrecorded > 0;
      return row[show] > 0;
    });
    return matches.sort((a, b) => {
      const difference = order === 'name' ? 0 : b[order] - a[order];
      return difference || nameOf(a.employeeId).localeCompare(nameOf(b.employeeId));
    });
  }, [grid, show, nameOf, order, search, missingKnown]);
  const days = useMemo(
    () => visibleDays(span.days, rows, showWeekends, weekend),
    [span, rows, showWeekends, weekend],
  );

  const clockedInNow = useMemo(() => {
    const inView = new Set(employeeIds);
    return clockedInAt(
      (recent.data?.rows ?? []).filter((r) => !departmentId || inView.has(r.employeeId)),
      Date.now(),
    );
  }, [recent.data, departmentId, employeeIds]);
  const { totals } = grid;
  const counted = totals.present + totals.absent + totals.unrecorded;
  const rate = counted > 0 ? Math.round((totals.present / counted) * 100) : null;
  const daysOffFailed = [leave, holidays].find((read) => read.error && !read.data);
  const ready = Boolean(records.data && staff.data && (daysOffKnown || daysOffFailed));
  const failed =
    records.error && !records.data ? records : staff.error && !staff.data ? staff : null;
  const loading =
    records.loading || staff.loading || leave.loading || holidays.loading || recent.loading;
  const reload = () => {
    records.reload();
    recent.reload();
    staff.reload();
    leave.reload();
    holidays.reload();
    departments.reload();
  };
  const departmentName = (departments.data ?? []).find((d) => d.id === departmentId)?.name;
  const caption = [
    `Attendance per person and day, ${monthLabel(month, 'long')}`,
    departmentName,
    show !== 'all' ? SHOWS.find((item) => item.value === show)?.label : '',
    query.trim(),
  ]
    .filter(Boolean)
    .join(', ');

  return (
    <ErpPage
      size="default"
      icon={CalendarClockIcon}
      eyebrow="HR"
      title="Time clock"
      description="Clock in and out, and see the month for everyone: who came in, who was late, who was away, and the days nobody recorded."
      actions={
        <>
          <ButtonLink to={erpModulePath('hr', 'attendance')} variant="quiet">
            Attendance records
          </ButtonLink>
          <RefreshButton
            loading={loading}
            onClick={reload}
            updatedAt={[records.updatedAt, staff.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        <ErpColumns template="minmax(18rem, 24rem) minmax(0, 1fr)">
          <ClockCard />
          {failed ? (
            <LoadFailed
              title={failed === staff ? 'Could not load staff.' : 'Could not load attendance.'}
              error={failed.error}
              onRetry={failed.reload}
            />
          ) : !ready ? (
            <KpiStripSkeleton count={6} />
          ) : (
            <KpiRow label="The month's attendance" busy={loading}>
              <StatTile
                label="Clocked in now"
                value={recent.data ? formatCount(clockedInNow) : recent.error ? '—' : '…'}
                icon={UserCheckIcon}
                hint={month === today.slice(0, 7) ? 'Open time-clock shifts' : 'Right now'}
              />
              <StatTile
                label="Attendance"
                value={rate === null || !missingKnown ? '—' : formatPercent(rate, 0)}
                icon={PercentIcon}
                hint="Of working days recorded or missed"
                tone={missingKnown && rate !== null && rate < 90 ? 'warn' : 'neutral'}
              />
              <StatTile
                label="Late arrivals"
                value={formatCount(totals.late)}
                icon={AlarmClockIcon}
                tone={totals.late > 0 ? 'warn' : 'neutral'}
              />
              <StatTile
                label="Absences"
                value={formatCount(totals.absent)}
                icon={CircleSlashIcon}
                tone={totals.absent > 0 ? 'bad' : 'neutral'}
                to={`${erpModulePath('hr', 'attendance')}?f.status=absent`}
              />
              <StatTile
                label="Not recorded"
                value={missingKnown ? formatCount(totals.unrecorded) : '—'}
                icon={CalendarX2Icon}
                hint="Past working days, no clock or leave"
                tone={missingKnown && totals.unrecorded > 0 ? 'warn' : 'neutral'}
              />
              <StatTile label="Hours logged" value={hoursText(totals.hours)} icon={ClockIcon} />
            </KpiRow>
          )}
        </ErpColumns>

        <ErpToolbar
          label="Month controls"
          sticky
          start={
            <>
              <PeriodStepper
                label={monthLabel(month, 'long')}
                unit="month"
                onStep={(step) =>
                  setParam('month', shiftAnchor(`${month}-01`, 'month', step).slice(0, 7))
                }
                onToday={() => setParam('month', null)}
                todayLabel="This month"
                shortcuts
              />
              <select
                aria-label="Department"
                className={cn(INPUT_CLS, 'erp-select w-52 max-w-full')}
                value={departmentId}
                onChange={(e) => setParam('dept', e.target.value || null)}
              >
                <option value="">All departments</option>
                {(departments.data ?? []).map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.name}
                  </option>
                ))}
              </select>
              <SearchField
                value={query}
                label="Search employees"
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-52 max-w-full"
                slashFocus
              />
              <select
                aria-label="Sort employees"
                className={cn(INPUT_CLS, 'erp-select w-48 max-w-full')}
                value={order}
                onChange={(event) => {
                  const next = ORDERS.find((item) => item.value === event.target.value);
                  if (next) setOrder(next.value, { push: true });
                }}
              >
                {ORDERS.map((item) => (
                  <option
                    key={item.value}
                    value={item.value}
                    disabled={item.value === 'unrecorded' && !missingKnown}
                  >
                    {item.label}
                  </option>
                ))}
              </select>
              <Segments
                label="People to show"
                options={SHOWS.map((item) => ({
                  ...item,
                  disabled: item.value === 'unrecorded' && !missingKnown,
                }))}
                value={show}
                onChange={(value) => setShow(value, { push: true })}
              />
            </>
          }
          end={<ErpSwitch label="Weekends" checked={showWeekends} onChange={setShowWeekends} />}
        />

        {records.data?.truncated && (
          <Notice
            badge="Sample"
            badgeTone="warning"
            title={`${showingOf(records.data.rows.length, records.data.total, 'record')} this month`}
            description="Narrow the view to one department, or open the attendance records for the rest."
          />
        )}

        {!failed && daysOffFailed && (
          <Notice
            badge="Error"
            badgeTone="warning"
            title="Could not load leave and holidays"
            description="Days off show as not recorded until they load."
            actions={
              <Btn
                variant="ghost"
                onClick={() => {
                  leave.reload();
                  holidays.reload();
                }}
              >
                Try again
              </Btn>
            }
          />
        )}

        {!failed && timesheetsOn('timesheets') && <NotOnTimesheet from={span.from} to={span.to} />}

        {!failed && (
          <ErpPanel
            title="Month at a glance"
            description="One row per person and one cell per day; open a cell for its clock record."
            count={ready ? rows.length : undefined}
            actions={<AttendanceLegend />}
            landmark
            resetKeys={[month, departmentId, show, search, order]}
          >
            {!ready ? (
              <div
                className="p-[var(--erp-panel-pad,0.75rem)]"
                role="status"
                aria-label="Loading the month"
              >
                <Skeleton className="h-48 w-full" />
              </div>
            ) : show === 'unrecorded' && !missingKnown ? (
              <EmptyState
                className="py-8"
                icon={<ListChecksIcon />}
                title="Missing days need a complete month"
                hint="Check the attendance, leave and holiday records before following up."
                action={
                  <Btn variant="ghost" onClick={() => setShow(null)}>
                    Show everyone
                  </Btn>
                }
              />
            ) : rows.length === 0 && search ? (
              <NoMatches bare title="No employees match" onClear={clearFilters} />
            ) : rows.length === 0 && show !== 'all' && grid.rows.length > 0 ? (
              <EmptyState
                className="py-8"
                icon={<ListChecksIcon />}
                title="Nothing to follow up"
                hint="No employees match this attendance filter."
                action={
                  <Btn variant="ghost" onClick={() => setShow(null, { push: true })}>
                    Show everyone
                  </Btn>
                }
              />
            ) : rows.length === 0 && departmentId ? (
              <NoMatches
                bare
                title={departmentName ? `No staff in ${departmentName}` : 'No staff to show'}
                hint="Pick another department, or add employees to this one."
                onClear={clearFilters}
              />
            ) : rows.length === 0 ? (
              <EmptyState
                className="py-8"
                icon={<ListChecksIcon />}
                title="No staff to show"
                hint="Add employees to see their month here."
                action={
                  <ButtonLink to={erpModulePath('hr', 'employees')}>Go to Employees</ButtonLink>
                }
              />
            ) : (
              <AttendanceMonthGrid
                caption={caption}
                grid={grid}
                rows={rows}
                days={days}
                today={today}
                nameOf={nameOf}
              />
            )}
          </ErpPanel>
        )}
      </ErpStack>
    </ErpPage>
  );
}
