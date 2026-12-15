import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatPercent } from '@erp/kit/format';
import type { LayoutOccupancy } from '../lib/floor';
import { freeLabel, freeTone } from '../lib/labels';

const HEAD_CELL = 'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.5rem)]';

/** The floor as one row per layout: free tables, seats, guests now, and the day's bookings. */
export function FloorList({
  layouts,
  atLabel,
  isToday,
  canOpen,
}: {
  readonly layouts: readonly LayoutOccupancy[];
  /** The time the floor is shown at ("7:00 PM"). */
  readonly atLabel: string;
  /** The floor shows today, not another day. */
  readonly isToday: boolean;
  /** The viewer may open table layouts: each name links to its record. */
  readonly canOpen: boolean;
}) {
  const tablesPath = erpModulePath('reservations', 'tables');
  return (
    <div className="erp-table overflow-x-auto rounded-[var(--radius)] border border-edge bg-panel">
      <table className={cn(chromeText.sm, 'w-full border-collapse text-ink')}>
        <caption className="sr-only">{`Table layouts at ${atLabel}`}</caption>
        <thead>
          <tr className={cn(chromeText.xs, 'border-b border-edge text-ink3')}>
            <th scope="col" className={cn(HEAD_CELL, 'text-start font-medium')}>
              Layout
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'erp-num font-medium')}>
              Free
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'w-32 font-medium')}>
              <span className="sr-only">Busy share</span>
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'erp-num font-medium')}>
              Seats per table
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'erp-num font-medium')}>
              Guests now
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'erp-num font-medium')}>
              {isToday ? 'Booked today' : 'Booked this day'}
            </th>
          </tr>
        </thead>
        <tbody>
          {layouts.map((layout) => {
            const busy = layout.tables ? Math.min(1, layout.holding.length / layout.tables) : 0;
            return (
              <tr
                key={layout.id}
                className={cn(
                  'border-b border-edge last:border-b-0 hover:bg-panel2',
                  !layout.active && 'opacity-60',
                )}
              >
                <th scope="row" className="min-w-[10rem] text-start font-normal">
                  {canOpen ? (
                    <Link
                      to={`${tablesPath}?record=${encodeURIComponent(layout.id)}`}
                      className={cn(focusRing, 'rounded-sm font-medium hover:underline')}
                    >
                      {layout.name}
                    </Link>
                  ) : (
                    <span className="font-medium">{layout.name}</span>
                  )}
                  {(layout.area || !layout.active) && (
                    <span className={cn(chromeText.xs, 'block text-ink3')}>
                      {[layout.area, layout.active ? '' : 'Inactive'].filter(Boolean).join(' · ')}
                    </span>
                  )}
                </th>
                <td className={cn('erp-num font-medium', freeTone(layout))}>{freeLabel(layout)}</td>
                <td>
                  <Meter
                    value={busy}
                    max={1}
                    height={5}
                    tone={layout.overbooked ? 'bad' : 'accent'}
                    label={`${layout.name}: ${formatPercent(busy * 100, 0)} of tables taken`}
                  />
                </td>
                <td className="erp-num text-ink2">
                  {layout.seatsPerTable ? formatCount(layout.seatsPerTable) : '—'}
                </td>
                <td className="erp-num">{formatCount(layout.covers)}</td>
                <td className="erp-num">{formatCount(layout.dayBookings)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
