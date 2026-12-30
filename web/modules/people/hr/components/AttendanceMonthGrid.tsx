import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayLongLabel, dayOfMonthLabel } from '@erp/kit/days';
import { formatCount, formatWeekday } from '@erp/kit/format';
import { profileLink, recordLink } from '../lib/links';
import {
  attendanceByDay,
  hoursText,
  type AttendanceCell,
  type CellKind,
  type MonthGrid,
} from '../lib/attendance';
import { ATTENDANCE_KINDS } from './attendanceKinds';

const LEGEND: readonly CellKind[] = ['present', 'late', 'half_day', 'leave', 'absent', 'none'];

function Swatch({ kind, className }: { readonly kind: CellKind; readonly className: string }) {
  const tone = ATTENDANCE_KINDS[kind].tone;
  return (
    <span
      aria-hidden="true"
      data-tone={tone}
      className={cn(
        className,
        tone && 'erp-dot',
        kind === 'leave' && 'opacity-60',
        (kind === 'weekend' || kind === 'holiday') && 'bg-panel2',
        kind === 'holiday' && 'bg-warnbg',
        kind === 'none' && 'border border-dashed border-edge2',
      )}
    />
  );
}

/** What each swatch on the month grid means. */
export function AttendanceLegend() {
  return (
    <ul
      aria-label="Legend"
      className={cn(chromeText.xs, 'flex flex-wrap gap-x-2.5 gap-y-0.5 text-ink3')}
    >
      {LEGEND.map((kind) => (
        <li key={kind} className="inline-flex items-center gap-1">
          <Swatch kind={kind} className="size-2.5 rounded-[2px]" />
          {ATTENDANCE_KINDS[kind].label}
        </li>
      ))}
    </ul>
  );
}

function Cell({ cell }: { readonly cell: AttendanceCell }) {
  const kind = ATTENDANCE_KINDS[cell.kind];
  const label = `${dayLongLabel(cell.day)}: ${kind.label}${cell.hours ? `, ${hoursText(cell.hours)}` : ''}`;
  const swatch = <Swatch kind={cell.kind} className="block h-5 w-full rounded-[3px]" />;
  return (
    <td className="p-px" title={label}>
      {cell.records?.length ? (
        <div className="flex gap-px">
          {cell.records.map((record, index) => (
            <Link
              key={record.id}
              to={recordLink('attendance', record.id)}
              className={cn(focusRing, 'block min-w-0 flex-1 rounded-[3px]')}
            >
              <Swatch kind={record.status} className="block h-5 w-full rounded-[3px]" />
              <span className="sr-only">
                {label}
                {cell.records && cell.records.length > 1
                  ? `, shift ${index + 1} of ${cell.records.length}`
                  : ''}
              </span>
            </Link>
          ))}
        </div>
      ) : (
        <>
          {swatch}
          <span className="sr-only">{label}</span>
        </>
      )}
    </td>
  );
}

/**
 * The time clock's month: one row per person, one cell per day (only the
 * `days` given, so weekends can be left out), days and hours at the end, and
 * how many came in each day along the foot.
 */
export function AttendanceMonthGrid({
  caption,
  grid,
  rows,
  days,
  today,
  nameOf,
}: {
  readonly caption: string;
  readonly grid: MonthGrid;
  readonly rows: MonthGrid['rows'];
  readonly days: readonly string[];
  readonly today: string;
  readonly nameOf: (employeeId: string) => string;
}) {
  const shown = new Set(days);
  const inByDay = rows.length === grid.rows.length ? grid.inByDay : attendanceByDay(rows, days);
  return (
    <div className="overflow-x-auto p-2 print:overflow-visible">
      <table className="w-full min-w-[52rem] table-fixed border-separate border-spacing-0">
        <caption className="sr-only text-start print:not-sr-only print:pb-2">{caption}</caption>
        <thead>
          <tr>
            <th
              scope="col"
              className={cn(
                chromeText.xs,
                'sticky start-0 z-[1] w-44 bg-panel px-1 text-start font-medium text-ink3',
              )}
            >
              Employee
            </th>
            {days.map((day) => (
              <th
                key={day}
                scope="col"
                className={cn(
                  'px-px text-center text-[12px] leading-tight font-medium tabular-nums',
                  day === today ? 'text-[var(--eh-ink)]' : 'text-ink3',
                )}
              >
                <span className="block">{formatWeekday(day, 'narrow')}</span>
                {dayOfMonthLabel(day)}
              </th>
            ))}
            <th
              scope="col"
              className={cn(chromeText.xs, 'erp-num w-20 px-1 font-medium text-ink3')}
            >
              Days · hours
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.employeeId}>
              <th
                scope="row"
                className="sticky start-0 z-[1] bg-panel px-1 py-0.5 text-start font-normal"
              >
                <Link
                  to={profileLink(row.employeeId)}
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'block truncate rounded font-medium text-ink hover:underline',
                  )}
                >
                  {nameOf(row.employeeId)}
                </Link>
              </th>
              {row.cells
                .filter((cell) => shown.has(cell.day))
                .map((cell) => (
                  <Cell key={cell.day} cell={cell} />
                ))}
              <td className={cn(chromeText.xs, 'erp-num px-1 text-ink2')}>
                {`${formatCount(row.present)} · ${hoursText(row.hours)}`}
                {(row.late > 0 || row.absent > 0 || row.unrecorded > 0) && (
                  <span className="block text-[12px] text-ink3">
                    {[
                      row.late && `${formatCount(row.late)} late`,
                      row.absent && `${formatCount(row.absent)} absent`,
                      row.unrecorded && `${formatCount(row.unrecorded)} missing`,
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr>
            <th
              scope="row"
              className={cn(
                chromeText.xs,
                'sticky start-0 z-[1] bg-panel px-1 pt-1 text-start font-medium text-ink3',
              )}
            >
              In each day
            </th>
            {days.map((day) => (
              <td key={day} className="px-px pt-1 text-center text-[12px] text-ink3 tabular-nums">
                {inByDay.get(day) ? formatCount(inByDay.get(day) ?? 0) : ''}
              </td>
            ))}
            <td />
          </tr>
        </tfoot>
      </table>
    </div>
  );
}
