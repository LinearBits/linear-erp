import { UsersIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { countOf, formatCount, showingOf } from '@erp/kit/format';
import { ErpGrid } from '@erp/components/PageKit';
import type { LayoutOccupancy } from '../lib/floor';
import { arrivalBadge, freeLabel, freeTone, guestName, partySize, timeLabel } from '../lib/labels';

const MAX_TILES = 48;

/** One area of the floor: a tile per table, booked tables open their reservation. */
export function LayoutCard({
  layout,
  refs,
  onOpen,
  now,
  isToday,
}: {
  readonly layout: LayoutOccupancy;
  readonly refs: ReadonlyMap<string, string>;
  readonly onOpen: (id: string) => void;
  /** The live clock, when the floor follows it: late and due parties are marked. */
  readonly now: Date | null;
  /** The floor shows today, not another day. */
  readonly isToday: boolean;
}) {
  const shown = Math.min(Math.max(layout.tables, layout.holding.length), MAX_TILES);
  const busyShare = layout.tables ? Math.min(1, layout.holding.length / layout.tables) : 0;
  return (
    <article
      aria-label={`${layout.name}: ${formatCount(layout.free)} of ${countOf(layout.tables, 'table')} free`}
      className={cn(
        'flex min-w-0 flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-[var(--erp-panel-pad,0.75rem)]',
        !layout.active && 'opacity-60',
      )}
    >
      <header className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
        <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>{layout.name}</h3>
        {layout.area && <span className={cn(chromeText.xs, 'text-ink3')}>{layout.area}</span>}
        {!layout.active && <span className={cn(chromeText.xs, 'text-ink3')}>· Inactive</span>}
        <span className={cn(chromeText.xs, 'erp-num ms-auto font-medium', freeTone(layout))}>
          {freeLabel(layout)}
        </span>
      </header>
      <div aria-hidden="true" className="h-1 overflow-hidden rounded-full bg-edge">
        <div
          className="h-full rounded-full bg-[linear-gradient(90deg,var(--eh,var(--accent)),var(--eh-2,var(--accent)))]"
          style={{ width: `${Math.round(busyShare * 100)}%` }}
        />
      </div>
      <ErpGrid as="ul" min="4.25rem">
        {Array.from({ length: shown }, (_, i) => {
          const booking = layout.holding[i];
          if (!booking) {
            return (
              <li
                key={`table-${i}`}
                className={cn(
                  chromeText.xs,
                  'flex h-14 flex-col items-center justify-center rounded-[calc(var(--radius)-2px)] border border-dashed border-edge2 text-ink3',
                )}
              >
                <span className="font-medium">T{i + 1}</span>
                <span>{layout.seatsPerTable ? countOf(layout.seatsPerTable, 'seat') : 'Free'}</span>
              </li>
            );
          }
          const badge = arrivalBadge(booking, now);
          const guest = guestName(booking, refs);
          const time = timeLabel(booking);
          return (
            <li key={String(booking.id)}>
              <button
                tabIndex={0}
                type="button"
                onClick={() => typeof booking.id === 'string' && onOpen(booking.id)}
                aria-label={`Table ${i + 1}: ${guest}, party of ${partySize(booking)}, ${time}`}
                className={cn(
                  focusRing,
                  chromeText.xs,
                  'flex h-14 w-full flex-col items-center justify-center rounded-[calc(var(--radius)-2px)] border px-1 text-center',
                  i >= layout.tables
                    ? 'border-bad/50 bg-badbg text-bad'
                    : 'border-[var(--eh-line,var(--border-strong))] bg-[var(--eh-soft,var(--panel2))] text-[var(--eh-ink,var(--text))]',
                )}
              >
                <span className="flex items-center gap-0.5 font-semibold tabular-nums">
                  <UsersIcon aria-hidden="true" className="size-3" />
                  {formatCount(partySize(booking))}
                </span>
                <span className="w-full truncate">{guest}</span>
                <span className="tabular-nums opacity-80">
                  {badge ? `${badge.label} · ${time}` : time}
                </span>
              </button>
            </li>
          );
        })}
      </ErpGrid>
      {layout.tables > MAX_TILES && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {`${showingOf(MAX_TILES, layout.tables, 'table')}.`}
        </p>
      )}
      <p className={cn(chromeText.xs, 'mt-auto text-ink3')}>
        {`${countOf(layout.dayBookings, 'open booking')} on this layout ${isToday ? 'today' : 'this day'}`}
      </p>
    </article>
  );
}
