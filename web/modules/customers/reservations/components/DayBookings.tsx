import { useMemo } from 'react';
import { CalendarClockIcon, UsersIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { fieldTone, formatFieldValue, type ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { TONE_RULE, ToneDot } from '@erp/components/ToneDot';
import { RESERVATION_STATUS_FIELD } from '../lib/statuses';
import {
  arrivalBadge,
  guestName,
  isClosed,
  matchesBooking,
  partySize,
  timeLabel,
} from '../lib/labels';
import { InspectorBlock } from './InspectorBlock';

function BookingRow({
  record,
  refs,
  now,
  onOpen,
}: {
  readonly record: ErpRecord;
  readonly refs: ReadonlyMap<string, string>;
  readonly now: Date | null;
  readonly onOpen: (id: string) => void;
}) {
  const tone = fieldTone(RESERVATION_STATUS_FIELD, record) ?? 'neutral';
  const status = formatFieldValue(RESERVATION_STATUS_FIELD, record);
  const table =
    typeof record['table_layout_id'] === 'string'
      ? (refs.get(record['table_layout_id']) ?? 'Table')
      : 'No table';
  const badge = arrivalBadge(record, now);
  const party = partySize(record);
  return (
    <li>
      <button
        tabIndex={0}
        type="button"
        onClick={() => typeof record.id === 'string' && onOpen(record.id)}
        className={cn(
          focusRing,
          TONE_RULE[tone],
          'grid min-h-10 w-full grid-cols-[3.75rem_1fr_auto] items-center gap-2 rounded-[calc(var(--radius)-2px)] border border-s-[3px] border-edge bg-panel px-2 py-1.5 text-start transition-colors hover:bg-[var(--eh-soft,var(--panel2))] motion-reduce:transition-none',
        )}
      >
        <span className={cn(chromeText.xs, 'font-medium text-ink2 tabular-nums')}>
          {timeLabel(record)}
        </span>
        <span className="min-w-0">
          <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
            {guestName(record, refs)}
          </span>
          <span className={cn(chromeText.xs, 'flex items-center gap-1 truncate text-ink3')}>
            <ToneDot tone={tone} />
            {status} · {table}
            {badge && (
              <span className={cn('rounded px-1 font-medium', badge.className)}>{badge.label}</span>
            )}
          </span>
        </span>
        <span
          className={cn(chromeText.xs, 'erp-num flex items-center gap-0.5 text-ink2')}
          aria-label={`Party of ${party}`}
        >
          <UsersIcon aria-hidden="true" className="size-3" />
          {formatCount(party)}
        </span>
      </button>
    </li>
  );
}

/**
 * The day's bookings in time order; each opens its quick actions. A search
 * (kept in the address as `?q=`) finds a guest, and cancelled and missed
 * bookings can be left out (remembered for the screen).
 */
export function DayBookings({
  bookings,
  refs,
  now,
  loading,
  error,
  onRetry,
  newHref,
  onOpen,
}: {
  readonly bookings: readonly ErpRecord[];
  readonly refs: ReadonlyMap<string, string>;
  /** The live clock, when the floor follows it: late and due parties are marked. */
  readonly now: Date | null;
  readonly loading: boolean;
  /** Why the bookings could not be read at all; the page raises the alert, so this stays quiet. */
  readonly error: string | null;
  readonly onRetry: () => void;
  /** Where to book a table, when the viewer may. */
  readonly newHref: string | undefined;
  readonly onOpen: (id: string) => void;
}) {
  const [showClosed, setShowClosed] = useScreenPref<boolean>('closedBookings', true);
  const [query, setQuery] = useQueryText('q');
  const searched = query.trim();
  const open = useMemo(
    () => (showClosed ? bookings : bookings.filter((record) => !isClosed(record))),
    [bookings, showClosed],
  );
  const shown = useMemo(
    () => (searched ? open.filter((record) => matchesBooking(record, refs, searched)) : open),
    [open, refs, searched],
  );
  const ready = !loading && !error;

  return (
    <InspectorBlock
      id="day-bookings"
      title="Booked this day"
      count={ready ? shown.length : undefined}
      actions={
        <ErpSwitch label="Cancelled & no-shows" checked={showClosed} onChange={setShowClosed} />
      }
    >
      {loading ? (
        <div className="p-1.5">
          <Skeleton className="h-40 w-full" ariaLabel="Loading bookings" />
        </div>
      ) : error ? (
        <LoadFailed
          title="Could not load the bookings."
          error={error}
          onRetry={onRetry}
          bare
          quiet
        />
      ) : bookings.length === 0 ? (
        <EmptyState
          icon={<CalendarClockIcon />}
          title="No bookings this day."
          {...(newHref
            ? {
                action: (
                  <ButtonLink to={newHref} variant="ghost">
                    New reservation
                  </ButtonLink>
                ),
              }
            : {})}
        />
      ) : (
        <>
          <ErpToolbar
            label="Booking search"
            print={searched ? 'params' : 'hide'}
            className="border-b border-edge p-1.5"
          >
            <SearchField
              value={query}
              onChange={setQuery}
              label="Find a booking"
              printLabel="Bookings matching"
              placeholder="Guest, phone or table"
              slashFocus
              className="flex-1"
            />
          </ErpToolbar>
          {shown.length === 0 ? (
            searched && open.length > 0 ? (
              <NoMatches
                bare
                title={`No booking matches “${searched}”.`}
                hint="Try a guest name, a phone number or a table."
                onClear={() => setQuery('')}
                clearLabel="Clear search"
              />
            ) : (
              <EmptyState
                title="No open bookings this day."
                hint="Cancelled and missed bookings are hidden."
                action={
                  <Btn variant="ghost" onClick={() => setShowClosed(true)}>
                    Show cancelled & no-shows
                  </Btn>
                }
              />
            )
          ) : (
            <ol
              aria-label="Bookings this day"
              className="flex max-h-[60dvh] flex-col gap-1 overflow-y-auto p-1.5 lg:max-h-none lg:overflow-visible"
            >
              {shown.map((record) => (
                <BookingRow
                  key={String(record.id)}
                  record={record}
                  refs={refs}
                  now={now}
                  onOpen={onOpen}
                />
              ))}
            </ol>
          )}
        </>
      )}
    </InspectorBlock>
  );
}
