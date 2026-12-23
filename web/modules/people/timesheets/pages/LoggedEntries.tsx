import { useMemo } from 'react';
import { CalendarClockIcon, ListChecksIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import { hoursLabel } from '../lib/format';
import { loggedEntries, totalHours } from '../lib/weekly';

const ROW = 'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.5rem)]';

/** The entries already logged on the chosen timesheet, latest day first, with their total. */
export function LoggedEntries({
  sheetChosen,
  locked,
  loading,
  error,
  onRetry,
  records,
}: {
  readonly sheetChosen: boolean;
  /** The timesheet takes no new hours (under review or approved). */
  readonly locked: boolean;
  readonly loading: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly records: readonly ErpRecord[] | undefined;
}) {
  const rows = useMemo(() => loggedEntries(records ?? []), [records]);

  if (!sheetChosen) {
    return (
      <EmptyState
        icon={<ListChecksIcon />}
        title="No timesheet chosen"
        hint="Select a timesheet to see the hours already logged on it."
      />
    );
  }
  if (error) {
    return <LoadFailed title="Entries could not load" error={error} onRetry={onRetry} bare />;
  }
  if (loading) {
    return (
      <ErpStack
        tight
        role="status"
        aria-label="Loading entries"
        className="p-[var(--erp-panel-pad,0.75rem)]"
      >
        <Skeleton className="h-6 w-full" />
        <Skeleton className="h-6 w-full" />
        <Skeleton className="h-6 w-full" />
      </ErpStack>
    );
  }
  if (rows.length === 0) {
    return (
      <EmptyState
        icon={<CalendarClockIcon />}
        title="Nothing logged yet"
        hint={
          locked
            ? 'This timesheet is locked, so no hours can be logged on it.'
            : 'Type the hours for each day, then choose Log entered hours.'
        }
      />
    );
  }
  return (
    <>
      <ul aria-label="Logged entries" className="m-0 list-none divide-y divide-edge p-0">
        {rows.map((entry) => (
          <li
            key={entry.id}
            className={cn(chromeText.sm, 'flex items-center justify-between gap-2', ROW)}
          >
            <span className="min-w-0 truncate text-ink">
              {entry.day ? <Timestamp value={entry.day} show="short" /> : '—'}
              {entry.voided && (
                <span className={cn(chromeText.xs, 'ms-1.5 text-ink3')}>voided</span>
              )}
              {entry.superseded && (
                <span className={cn(chromeText.xs, 'ms-1.5 text-ink3')}>
                  clocked, replaced by the manual entry
                </span>
              )}
            </span>
            <span
              className={cn(
                'erp-num shrink-0 text-ink2',
                (entry.voided || entry.superseded) && 'text-ink3 line-through',
              )}
            >
              {hoursLabel(entry.hours)}
            </span>
          </li>
        ))}
      </ul>
      <p
        className={cn(
          chromeText.sm,
          'm-0 flex items-center justify-between gap-2 border-t border-edge bg-panel2 font-semibold text-ink',
          ROW,
        )}
      >
        <span>{`Total · ${formatCount(rows.filter((r) => !r.voided && !r.superseded).length)} counted`}</span>
        <span className="erp-num">{hoursLabel(totalHours(rows))}</span>
      </p>
    </>
  );
}
