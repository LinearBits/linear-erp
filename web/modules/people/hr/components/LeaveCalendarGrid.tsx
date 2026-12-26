import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayLongLabel, dayOfMonthLabel, dayRangeLabel } from '@erp/kit/days';
import { formatCount, formatWeekday } from '@erp/kit/format';
import { recordLink } from '../lib/links';
import type { CalendarRow, CalendarWindow } from '../lib/leaveCalendar';
import type { LeaveRow } from '../lib/people';

/**
 * The leave calendar's table: one row per person off in the window, one
 * column per day, leave drawn as bars (pending striped), holidays shaded,
 * and how many are off each day along the foot.
 */
export function LeaveCalendarGrid({
  title,
  rows,
  range,
  perDay,
  holidays,
  today,
  daysOff,
  compact,
  typeOf,
}: {
  readonly title: string;
  readonly rows: readonly CalendarRow[];
  readonly range: CalendarWindow;
  readonly perDay: readonly number[];
  /** Holiday names by day. */
  readonly holidays: ReadonlyMap<string, string>;
  readonly today: string;
  readonly daysOff: number;
  /** Month view: narrow day columns, no labels on the bars. */
  readonly compact: boolean;
  readonly typeOf: (leave: LeaveRow) => string;
}) {
  return (
    <div className="overflow-x-auto print:overflow-visible">
      <table className="w-full border-separate border-spacing-0" aria-label={`Leave, ${title}`}>
        <thead>
          <tr>
            <th
              scope="col"
              className={cn(
                chromeText.xs,
                'sticky start-0 z-[1] min-w-[9rem] border-b border-edge bg-panel px-[var(--erp-cell-x,0.625rem)] py-1.5 text-start font-semibold text-ink3',
              )}
            >
              Person
            </th>
            {range.days.map((day) => {
              const holiday = holidays.get(day);
              const isToday = day === today;
              return (
                <th
                  key={day}
                  scope="col"
                  title={holiday ? `${dayLongLabel(day)}: ${holiday}` : dayLongLabel(day)}
                  className={cn(
                    chromeText.xs,
                    'border-b border-edge px-0.5 py-1 text-center font-medium',
                    compact ? 'min-w-[1.75rem]' : 'min-w-[4.5rem]',
                    holiday ? 'bg-warnbg text-warn' : 'text-ink3',
                    isToday && 'text-[var(--eh-ink)]',
                  )}
                >
                  <span className="block leading-tight">
                    {formatWeekday(day, compact ? 'narrow' : 'short')}
                  </span>
                  <span
                    className={cn(
                      'mx-auto mt-0.5 grid size-5 place-items-center rounded-full leading-none tabular-nums',
                      isToday && 'bg-[var(--eh)] font-semibold text-[var(--eh-contrast)]',
                    )}
                  >
                    {dayOfMonthLabel(day)}
                  </span>
                  {holiday && <span className="sr-only">{`Holiday: ${holiday}`}</span>}
                </th>
              );
            })}
            <th
              scope="col"
              className={cn(
                chromeText.xs,
                'erp-num border-b border-edge px-[var(--erp-cell-x,0.5rem)] py-1.5 font-semibold text-ink3',
              )}
            >
              Days
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.employeeId}>
              <th
                scope="row"
                className={cn(
                  chromeText.sm,
                  'sticky start-0 z-[1] max-w-[12rem] truncate border-b border-edge bg-panel px-[var(--erp-cell-x,0.625rem)] py-1 text-start font-medium',
                )}
              >
                <Link
                  to={recordLink('employees', row.employeeId)}
                  className={cn(focusRing, 'text-ink hover:text-[var(--eh-ink)] hover:underline')}
                >
                  {row.name}
                </Link>
              </th>
              {row.cells.map((cell) => {
                const leave = cell.leave;
                const holiday = holidays.has(cell.day);
                const pending = leave?.status === 'pending';
                const first = leave && (leave.start === cell.day || cell.day === range.from);
                const last = leave && (leave.end === cell.day || cell.day === range.to);
                return (
                  <td
                    key={cell.day}
                    className={cn('border-b border-edge px-0 py-1', holiday && 'bg-warnbg/60')}
                    title={
                      leave
                        ? `${typeOf(leave)} · ${dayRangeLabel(leave.start, leave.end)}${pending ? ' (pending)' : ''}`
                        : undefined
                    }
                  >
                    {leave ? (
                      <span
                        className={cn(
                          'block h-6 border-y',
                          first ? 'ms-0.5 rounded-s-full border-s' : '',
                          last ? 'me-0.5 rounded-e-full border-e' : '',
                          pending
                            ? 'border-dashed border-[var(--eh-line)] bg-[repeating-linear-gradient(135deg,var(--eh-soft)_0_4px,var(--eh-soft-2)_4px_8px)]'
                            : 'border-transparent bg-[linear-gradient(135deg,var(--eh),var(--eh-2))]',
                        )}
                      >
                        {!compact && first && (
                          <span
                            className={cn(
                              chromeText.xs,
                              'block truncate px-2 leading-6 font-medium',
                              pending ? 'text-[var(--eh-ink)]' : 'text-[var(--eh-contrast)]',
                            )}
                          >
                            {typeOf(leave)}
                          </span>
                        )}
                        <span className="sr-only">
                          {`${dayLongLabel(cell.day)}: ${typeOf(leave)}${pending ? ', pending' : ''}`}
                        </span>
                      </span>
                    ) : null}
                  </td>
                );
              })}
              <td
                className={cn(
                  chromeText.sm,
                  'erp-num border-b border-edge px-[var(--erp-cell-x,0.5rem)] py-1 font-medium text-ink',
                )}
              >
                {formatCount(row.daysOff)}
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
                'sticky start-0 z-[1] bg-panel px-[var(--erp-cell-x,0.625rem)] py-1.5 text-start font-semibold text-ink3',
              )}
            >
              Off
            </th>
            {perDay.map((count, i) => (
              <td
                key={range.days[i]}
                className={cn(
                  chromeText.xs,
                  'px-0.5 py-1.5 text-center tabular-nums',
                  count > 0 ? 'font-semibold text-[var(--eh-ink)]' : 'text-ink3',
                )}
              >
                {formatCount(count)}
              </td>
            ))}
            <td
              className={cn(
                chromeText.xs,
                'erp-num px-[var(--erp-cell-x,0.5rem)] py-1.5 font-semibold text-ink',
              )}
            >
              {formatCount(daysOff)}
            </td>
          </tr>
        </tfoot>
      </table>
    </div>
  );
}
