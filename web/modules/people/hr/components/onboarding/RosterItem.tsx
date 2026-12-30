import { chromeText, cn, focusRing, Meter, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { dayRangeLabel } from '@erp/kit/days';
import { formatCount, formatPercent } from '@erp/kit/format';
import { Monogram } from '@erp/components/CommerceBlocks';
import type { RosterEntry } from '../../lib/people';

export type RosterLayout = 'list' | 'grid';

/** One person on the onboarding roster: a row in the list, or a card in the grid. */
export function RosterItem({
  entry,
  hasChecklistData,
  hasDepartmentData,
  active,
  cursor,
  today,
  newSince,
  layout,
  onPick,
}: {
  readonly entry: RosterEntry;
  readonly hasChecklistData: boolean;
  readonly hasDepartmentData: boolean;
  readonly active: boolean;
  /** `useListCursor`'s row props: marked and scrolled into view under the keyboard cursor (`j` / `k`). */
  readonly cursor: {
    readonly 'data-active': 'true' | undefined;
    readonly ref: ((row: HTMLElement | null) => void) | undefined;
  };
  readonly today: string;
  /** The first hire day that counts as new. */
  readonly newSince: string;
  readonly layout: RosterLayout;
  readonly onPick: () => void;
}) {
  const { done, total, percent } = entry.progress;
  const complete = total > 0 && done === total;
  const hire = entry.person.hireDate;
  const isNew = hire !== null && hire >= newSince && hire <= today;
  const grid = layout === 'grid';
  return (
    <li className="min-w-0">
      <button
        type="button"
        aria-pressed={active}
        onClick={onPick}
        tabIndex={0}
        {...cursor}
        className={cn(
          'erp-cursor-row',
          focusRing,
          RADIUS_CTRL,
          'flex w-full min-w-0 text-start transition-colors motion-reduce:transition-none',
          grid
            ? 'h-full flex-col gap-2 border p-3'
            : 'flex-wrap items-center gap-x-3 gap-y-1.5 border px-2.5 py-2',
          active
            ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]'
            : grid
              ? 'border-edge bg-panel hover:border-[var(--eh-line)] hover:bg-panel2'
              : 'border-transparent hover:bg-panel2',
        )}
      >
        <span className={cn('flex min-w-0 items-center gap-2.5', !grid && 'flex-[1_1_12rem]')}>
          <Monogram name={entry.person.name} size="sm" />
          <span className="min-w-0 flex-1">
            <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
              {entry.person.name}
            </span>
            <span className={cn(chromeText.xs, 'flex min-w-0 items-center gap-1.5 text-ink3')}>
              {hasDepartmentData && (
                <span className="truncate">{entry.department || 'No department'}</span>
              )}
              {hire && (
                <span className={cn('shrink-0', isNew && 'font-medium text-good')}>
                  {`${hasDepartmentData ? '· ' : ''}${hire > today ? 'starts' : 'hired'} ${dayRangeLabel(hire, hire)}`}
                </span>
              )}
            </span>
          </span>
        </span>
        <span
          className={cn(
            'flex min-w-0 items-center gap-2',
            grid ? 'w-full' : 'w-full sm:w-52 sm:flex-none',
          )}
        >
          {!hasChecklistData ? (
            <span className={cn(chromeText.xs, 'ms-auto text-ink3')}>Progress unavailable</span>
          ) : total > 0 ? (
            <>
              <Meter
                as="span"
                className="min-w-0 flex-1"
                value={percent}
                max={100}
                height={grid ? 5 : 3}
                tone={complete ? 'good' : 'accent'}
                label={`${entry.person.name}: ${formatPercent(percent, 0)} onboarded`}
              />
              <span
                className={cn(
                  chromeText.xs,
                  'erp-num w-10 shrink-0 font-medium',
                  complete ? 'text-good' : 'text-[var(--eh-ink)]',
                )}
              >
                {`${formatCount(done)}/${formatCount(total)}`}
              </span>
            </>
          ) : (
            <span className={cn(chromeText.xs, 'ms-auto shrink-0 text-ink3')}>No checklist</span>
          )}
        </span>
      </button>
    </li>
  );
}
