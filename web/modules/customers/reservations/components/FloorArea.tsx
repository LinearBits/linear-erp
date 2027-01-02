import { LayoutGridIcon } from 'lucide-react';
import { Btn, EmptyState, EmptyStatePresentational, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatTime } from '@erp/kit/format';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpGrid, ErpSection } from '@erp/components/PageKit';
import type { LayoutOccupancy } from '../lib/floor';
import { FloorList } from './FloorList';
import { LayoutCard } from './LayoutCard';

/** The floor as a card of tables per layout, or as one table row per layout. */
export type FloorView = 'tables' | 'list';

/**
 * The floor at the chosen time: loading, a failed read with a retry, the first
 * layout to add, or every layout shown — as table tiles or as a list.
 */
export function FloorArea({
  view,
  loading,
  error,
  onRetry,
  layouts,
  shown,
  party,
  onClearParty,
  at,
  isToday,
  refs,
  now,
  onOpen,
  onShowInactive,
  newLayoutHref,
  canReadLayouts = true,
  canOpenLayouts,
  resetKeys,
}: {
  readonly view: FloorView;
  /** The first read is on its way. */
  readonly loading: boolean;
  /** Why the floor could not be read at all. */
  readonly error: string | null;
  readonly onRetry: () => void;
  /** Every layout. */
  readonly layouts: readonly LayoutOccupancy[];
  /** The layouts shown (inactive ones may be hidden). */
  readonly shown: readonly LayoutOccupancy[];
  readonly party: number;
  readonly onClearParty: () => void;
  readonly at: Date;
  /** The floor shows today, not another day. */
  readonly isToday: boolean;
  readonly refs: ReadonlyMap<string, string>;
  /** The live clock, when the floor follows it. */
  readonly now: Date | null;
  readonly onOpen: (id: string) => void;
  readonly onShowInactive: () => void;
  /** Where to add a table layout, when the viewer may. */
  readonly newLayoutHref: string | undefined;
  readonly canReadLayouts?: boolean | undefined;
  readonly canOpenLayouts: boolean;
  /** What the floor shows (day, time, view): a change retries a floor that failed to draw. */
  readonly resetKeys: readonly unknown[];
}) {
  const atLabel = formatTime(at);
  const list = view === 'list' && !loading && !error && shown.length > 0;
  return (
    <ErpSection
      title="Floor"
      description={`Free and booked tables at ${atLabel}.`}
      landmark
      collapsible={false}
      padded={!list}
      className="min-w-0"
      resetKeys={resetKeys}
    >
      {loading ? (
        <ErpGrid min="20rem" role="status" aria-busy="true" aria-label="Loading the floor">
          <Skeleton className="h-48 w-full" />
          <Skeleton className="h-48 w-full" />
        </ErpGrid>
      ) : error ? (
        <LoadFailed title="Could not load the floor." error={error} onRetry={onRetry} />
      ) : !canReadLayouts ? (
        <EmptyState
          icon={<LayoutGridIcon />}
          title="Table layouts are restricted"
          hint="You need access to table layouts to view the floor plan."
        />
      ) : layouts.length === 0 ? (
        <FirstVisitOrArchived
          entity="TableLayout"
          scope="floor"
          plural="table layouts"
          icon={LayoutGridIcon}
          listPath={canOpenLayouts ? erpModulePath('reservations', 'tables') : undefined}
          action={
            newLayoutHref && <NewButton noun="table layout" to={newLayoutHref} shortcut={false} />
          }
        >
          <EmptyStatePresentational
            icon={LayoutGridIcon}
            title={newLayoutHref ? 'Add your first table layout' : 'No table layouts yet'}
            description={
              newLayoutHref
                ? 'Add each area of the floor and how many tables it has, then see here which are free.'
                : 'Each area of the floor shows here with its free and booked tables once it is added.'
            }
          >
            {newLayoutHref && <NewButton noun="table layout" to={newLayoutHref} shortcut={false} />}
          </EmptyStatePresentational>
        </FirstVisitOrArchived>
      ) : shown.length === 0 && party > 0 ? (
        <EmptyState
          icon={<LayoutGridIcon />}
          title={`No free table fits a party of ${party}.`}
          hint="Choose another time or change the number of seats."
          action={
            <Btn variant="ghost" onClick={onClearParty}>
              Clear party size
            </Btn>
          }
        />
      ) : shown.length === 0 ? (
        <EmptyState
          icon={<LayoutGridIcon />}
          title="Every table layout is inactive."
          hint="Inactive layouts are hidden."
          action={
            <Btn variant="ghost" onClick={onShowInactive}>
              Show inactive layouts
            </Btn>
          }
        />
      ) : list ? (
        <FloorList layouts={shown} atLabel={atLabel} isToday={isToday} canOpen={canOpenLayouts} />
      ) : (
        <ErpGrid min="20rem">
          {shown.map((layout) => (
            <LayoutCard
              key={layout.id}
              layout={layout}
              refs={refs}
              onOpen={onOpen}
              now={now}
              isToday={isToday}
            />
          ))}
        </ErpGrid>
      )}
    </ErpSection>
  );
}
