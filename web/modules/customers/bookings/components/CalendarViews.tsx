import { CalendarSearchIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { dayAxisLabel, dayLongLabel, dayOfMonthLabel, localHourOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, hourLabel } from '@erp/kit/format';
import { ErpStack } from '@erp/components/PageKit';
import { bucketByHour, dayHours } from '../lib/calendar';
import { AppointmentChip } from './AppointmentChip';

/** How the week lays out its days: seven columns, or one day under another. */
export type WeekLayout = 'columns' | 'agenda';

const START = 'appointment_start';

function NothingShown({ onShowAll }: { readonly onShowAll: (() => void) | undefined }) {
  return (
    <EmptyState
      icon={<CalendarSearchIcon />}
      title="No appointments to show"
      hint="Turn on free slots, or show all appointments."
      {...(onShowAll
        ? {
            action: (
              <Btn size="sm" variant="ghost" onClick={onShowAll}>
                Show everything
              </Btn>
            ),
          }
        : {})}
    />
  );
}

/** One day by the hour: the working day, widened to fit every booking. */
export function DayColumn({
  records,
  refs,
  isToday,
  showFree,
  onOpen,
  onShowAll,
}: {
  readonly records: readonly ErpRecord[];
  readonly refs: ReadonlyMap<string, string>;
  readonly isToday: boolean;
  /** Lists the hours with nothing booked too. */
  readonly showFree: boolean;
  readonly onOpen: (record: ErpRecord) => void;
  /** Turns free slots and every status back on, when nothing is left to show. */
  readonly onShowAll?: (() => void) | undefined;
}) {
  const byHour = bucketByHour(records, START);
  const hours = dayHours(records, START).filter((hour) => showFree || byHour.has(hour));
  const nowHour = localHourOf(new Date()).hour;
  if (hours.length === 0) return <NothingShown onShowAll={onShowAll} />;
  return (
    <ol
      aria-label="Day by hour"
      className="erp-cal erp-cal--day overflow-hidden rounded-b-[calc(var(--radius)-1px)]"
    >
      {hours.map((hour) => {
        const slot = byHour.get(hour) ?? [];
        const current = isToday && hour === nowHour;
        return (
          <li
            key={hour}
            className={cn(
              'grid grid-cols-[3.5rem_1fr] items-start gap-2 border-b border-edge px-[var(--erp-cell-x,0.5rem)] py-[var(--erp-cell-y,0.375rem)] last:border-b-0',
              current && 'bg-[var(--eh-soft,var(--panel2))]',
            )}
          >
            <span
              className={cn(
                chromeText.xs,
                'erp-num pt-1',
                current ? 'font-semibold text-[var(--eh-ink,var(--accent))]' : 'text-ink3',
              )}
            >
              {hourLabel(hour)}
            </span>
            {slot.length === 0 ? (
              <span aria-hidden="true" className="mt-3 h-px bg-edge" />
            ) : (
              <ul
                className="flex min-w-0 flex-wrap gap-1.5"
                aria-label={`${countOf(slot.length, 'appointment')} at this hour`}
              >
                {slot.map((record) => (
                  <li key={String(record.id)} className="w-full min-w-0 sm:w-auto">
                    <AppointmentChip record={record} refs={refs} onOpen={onOpen} />
                  </li>
                ))}
              </ul>
            )}
          </li>
        );
      })}
    </ol>
  );
}

/** A week of appointments: seven day columns, or an agenda of the days. */
export function WeekView({
  days,
  byDay,
  refs,
  today,
  layout,
  showFree,
  onOpen,
  onOpenDay,
  onShowAll,
  filtered = false,
}: {
  readonly days: readonly string[];
  readonly byDay: ReadonlyMap<string, readonly ErpRecord[]>;
  readonly refs: ReadonlyMap<string, string>;
  readonly today: string;
  readonly layout: WeekLayout;
  readonly filtered?: boolean;
  /** In the agenda, lists the days with nothing booked too. */
  readonly showFree: boolean;
  readonly onOpen: (record: ErpRecord) => void;
  readonly onOpenDay: (day: string) => void;
  /** Turns free slots and every status back on, when nothing is left to show. */
  readonly onShowAll?: (() => void) | undefined;
}) {
  const agenda = layout === 'agenda';
  const shown = agenda && !showFree ? days.filter((day) => byDay.has(day)) : days;
  if (shown.length === 0) return <NothingShown onShowAll={onShowAll} />;
  const items = shown.map((day) => {
    const records = byDay.get(day) ?? [];
    const isToday = day === today;
    return (
      <li
        key={day}
        aria-label={`${dayLongLabel(day)}: ${countOf(records.length, 'appointment')}`}
        className={cn(
          'flex min-w-0 flex-col rounded-[var(--radius)] border bg-panel2',
          isToday ? 'border-[var(--eh-line,var(--border-strong))]' : 'border-edge',
        )}
      >
        <button
          tabIndex={0}
          type="button"
          onClick={() => onOpenDay(day)}
          className={cn(
            focusRing,
            'flex min-h-8 items-baseline gap-1.5 rounded-t-[var(--radius)] px-2 py-1.5 text-start hover:bg-[var(--eh-soft,var(--panel))]',
            isToday && 'bg-[var(--eh-soft,var(--panel))]',
          )}
          aria-label={`Open ${dayLongLabel(day)}`}
        >
          <span className={cn(chromeText.xs, 'font-medium text-ink3 uppercase')}>
            {dayAxisLabel(day, 7)}
          </span>
          <span
            className={cn(
              chromeText.sm,
              'font-semibold tabular-nums',
              isToday ? 'text-[var(--eh-ink,var(--accent))]' : 'text-ink',
            )}
          >
            {dayOfMonthLabel(day)}
          </span>
          {records.length > 0 && (
            <span className={cn(chromeText.xs, 'erp-num ms-auto text-ink3')}>
              {formatCount(records.length)}
            </span>
          )}
        </button>
        <ul
          className={cn(
            'flex min-h-12 gap-1 p-1.5',
            agenda ? 'flex-row flex-wrap gap-1.5' : 'flex-col',
          )}
        >
          {records.length === 0 ? (
            <li className={cn(chromeText.xs, 'px-1 py-2 text-ink3', !agenda && 'sm:text-center')}>
              {filtered ? 'No matches' : 'Free'}
            </li>
          ) : (
            records.map((record) => (
              <li key={String(record.id)} className={cn(agenda && 'w-full min-w-0 sm:w-auto')}>
                <AppointmentChip record={record} refs={refs} onOpen={onOpen} compact={!agenda} />
              </li>
            ))
          )}
        </ul>
      </li>
    );
  });
  return agenda ? (
    <ErpStack as="ol" tight aria-label="Week" className="erp-cal">
      {items}
    </ErpStack>
  ) : (
    <ol
      aria-label="Week"
      className="erp-cal grid grid-cols-1 gap-[var(--erp-gap,0.5rem)] sm:grid-cols-2 lg:grid-cols-7"
    >
      {items}
    </ol>
  );
}
