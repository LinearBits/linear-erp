import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { CalendarDaysIcon } from 'lucide-react';
import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayLongLabel, dayOfMonthLabel, dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { formatCount, formatWeekday, monthLabel } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { DataTable } from '@erp/components/DataTable';
import { ErpColumns, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { SeeAll } from '@erp/components/CommerceBlocks';
import { loadHolidays } from '../../lib/data';
import { useWeekend } from '../../hooks/hooks';
import { recordLink } from '../../lib/links';
import {
  ATTENDANCE_STATUSES,
  attendanceGrid,
  countedHours,
  hoursText,
  type AttendanceCell,
} from '../../lib/attendance';
import { calendarWindow, holidaysInWindow, shiftAnchor } from '../../lib/leaveCalendar';
import { useProfileAttendance, useProfileLeave } from '../../lib/profileData';
import { ATTENDANCE_KINDS } from '../attendanceKinds';
import { TimeOfDay } from '../TimeOfDay';
import { SectionLoading } from './SectionLoading';

/** Monday to Sunday in the viewer's language (2024-01-01 was a Monday). */
const WEEKDAYS = Array.from({ length: 7 }, (_, i) =>
  formatWeekday(addDays('2024-01-01', i), 'short'),
);

function CalendarCell({ cell }: { readonly cell: AttendanceCell }) {
  const kind = ATTENDANCE_KINDS[cell.kind];
  return (
    <li
      title={`${dayLongLabel(cell.day)}: ${kind.label}`}
      className={cn(
        'flex min-h-12 flex-col gap-0.5 rounded-[calc(var(--radius)-2px)] border border-edge p-1',
        (cell.kind === 'weekend' || cell.kind === 'future') && 'bg-panel2',
        cell.kind === 'holiday' && 'bg-warnbg',
        cell.kind === 'none' && 'border-dashed',
      )}
    >
      <span className="flex items-center gap-1">
        <span className="text-[12px] text-ink3 tabular-nums">{dayOfMonthLabel(cell.day)}</span>
        {kind.tone && (
          <span
            aria-hidden="true"
            data-tone={kind.tone}
            className={cn(
              'erp-dot ms-auto size-2 rounded-full',
              cell.kind === 'leave' && 'opacity-60',
            )}
          />
        )}
      </span>
      <span className="sr-only">{kind.label}</span>
      {cell.hours > 0 && (
        <span className="text-[12px] font-medium text-ink2 tabular-nums">
          {hoursText(cell.hours)}
        </span>
      )}
    </li>
  );
}

/** The profile's Attendance tab: one month as a calendar beside its clock records. */
export function AttendanceSection({
  employeeId,
  month,
  onMonth,
}: {
  readonly employeeId: string;
  readonly month: string;
  readonly onMonth: (month: string | null) => void;
}) {
  const navigate = useNavigate();
  const [status, setStatus] = useState('');
  const today = localIsoDay();
  const span = useMemo(() => calendarWindow(`${month}-01`, 'month'), [month]);
  const attendance = useProfileAttendance(employeeId, month);
  const leave = useProfileLeave(employeeId, Number(month.slice(0, 4)));
  const holidays = useErpResource(`entity:CompanyHoliday:hr-month:${month}`, (signal) =>
    loadHolidays(span.from, span.to, signal),
  );
  const weekend = useWeekend();
  const grid = useMemo(
    () =>
      attendanceGrid({
        employeeIds: [employeeId],
        days: span.days,
        records: attendance.rows,
        leave: leave.rows.filter((r) => r.status === 'approved'),
        holidays: new Set(holidaysInWindow(holidays.data ?? [], span).keys()),
        today,
        weekend,
      }).rows[0],
    [employeeId, span, attendance.rows, leave.rows, holidays.data, today, weekend],
  );
  const lead = (new Date(`${span.from}T00:00:00Z`).getUTCDay() + 6) % 7;
  const records = useMemo(
    () =>
      attendance.rows
        .filter((row) => !status || row.status === status)
        .sort((a, b) => b.day.localeCompare(a.day)),
    [attendance.rows, status],
  );
  const clockedHours = useMemo(
    () => records.reduce((sum, r) => sum + countedHours(r), 0),
    [records],
  );

  return (
    <ErpStack>
      <ErpToolbar
        label="Attendance month"
        start={
          <PeriodStepper
            label={monthLabel(month, 'long')}
            unit="month"
            onStep={(step) => onMonth(shiftAnchor(`${month}-01`, 'month', step).slice(0, 7))}
            onToday={() => onMonth(null)}
            todayLabel="This month"
            shortcuts
          />
        }
        end={
          <SeeAll to={`${erpModulePath('hr', 'time-clock')}?month=${month}`}>
            Everyone this month
          </SeeAll>
        }
      />
      {attendance.error && !attendance.data ? (
        <LoadFailed
          title="Could not load attendance."
          error={attendance.error}
          onRetry={attendance.reload}
        />
      ) : !attendance.data || !grid ? (
        <SectionLoading />
      ) : (
        <>
          <KpiRow
            label="The month's attendance"
            busy={attendance.loading || leave.loading || holidays.loading}
          >
            <StatTile label="Days in" value={formatCount(grid.present)} tone="good" />
            <StatTile
              label="Late"
              value={formatCount(grid.late)}
              tone={grid.late ? 'warn' : 'neutral'}
            />
            <StatTile
              label="Absent"
              value={formatCount(grid.absent)}
              tone={grid.absent ? 'bad' : 'neutral'}
            />
            <StatTile label="On leave" value={formatCount(grid.leave)} />
            <StatTile
              label="Not recorded"
              value={formatCount(grid.unrecorded)}
              tone={grid.unrecorded ? 'warn' : 'neutral'}
              hint="Past working days"
            />
            <StatTile label="Hours" value={hoursText(grid.hours)} />
          </KpiRow>
          <ErpColumns template="minmax(0, 1fr) minmax(16rem, 22rem)">
            <ErpSection
              title="Month"
              description="Each day of the month as clocked, on leave, or a day off."
              padded
              resetKeys={[month]}
            >
              <ol aria-hidden="true" className="mb-1 grid grid-cols-7 gap-1">
                {WEEKDAYS.map((d) => (
                  <li key={d} className="text-center text-[12px] font-medium text-ink3">
                    {d}
                  </li>
                ))}
              </ol>
              <ol aria-label="Days of the month" className="grid grid-cols-7 gap-1">
                {Array.from({ length: lead }, (_, i) => (
                  <li key={`pad-${i}`} aria-hidden="true" />
                ))}
                {grid.cells.map((cell) => (
                  <CalendarCell key={cell.day} cell={cell} />
                ))}
              </ol>
            </ErpSection>
            <ErpSection
              title="Clock records"
              description="Newest first; open one for its record."
              count={records.length}
              resetKeys={[month]}
              actions={
                <select
                  className={cn(INPUT_CLS, 'w-auto max-w-full')}
                  aria-label="Clock record status"
                  value={status}
                  onChange={(event) => setStatus(event.target.value)}
                >
                  <option value="">All statuses</option>
                  {ATTENDANCE_STATUSES.map(({ id, label }) => (
                    <option key={id} value={id}>
                      {label}
                    </option>
                  ))}
                </select>
              }
            >
              <DataTable
                label="Clock records"
                rows={records}
                rowKey={(r) => r.id}
                onRowActivate={(r) => void navigate(recordLink('attendance', r.id))}
                empty={{
                  icon: <CalendarDaysIcon />,
                  title: status ? 'No matching clock records' : 'No clock records this month',
                }}
                footer={
                  records.length > 1 ? (
                    <tr>
                      <th scope="row" colSpan={3} className="text-start font-semibold">
                        Total
                      </th>
                      <td className="erp-num font-semibold">{hoursText(clockedHours)}</td>
                      <td />
                    </tr>
                  ) : undefined
                }
                columns={[
                  { key: 'day', header: 'Day', render: (r) => dayRangeLabel(r.day, r.day) },
                  { key: 'in', header: 'In', render: (r) => <TimeOfDay value={r.clockIn} /> },
                  { key: 'out', header: 'Out', render: (r) => <TimeOfDay value={r.clockOut} /> },
                  {
                    key: 'hours',
                    header: 'Hours',
                    align: 'right',
                    render: (r) => {
                      const hours = countedHours(r);
                      return hours ? hoursText(hours) : '—';
                    },
                  },
                  {
                    key: 'status',
                    header: 'Status',
                    render: (r) => (
                      <span className="inline-flex items-center gap-1.5">
                        <span
                          aria-hidden="true"
                          data-tone={ATTENDANCE_KINDS[r.status].tone}
                          className="erp-dot size-1.5 rounded-full"
                        />
                        {ATTENDANCE_KINDS[r.status].label}
                      </span>
                    ),
                  },
                ]}
              />
            </ErpSection>
          </ErpColumns>
          {attendance.truncated && (
            <p role="status" className={cn(chromeText.xs, 'text-warn')}>
              This month holds more attendance than one read covers; some days may be missing.
            </p>
          )}
        </>
      )}
    </ErpStack>
  );
}
