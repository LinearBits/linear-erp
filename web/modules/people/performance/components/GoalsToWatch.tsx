import { useEffect, useRef } from 'react';
import { Link } from 'react-router-dom';
import { FlagIcon } from 'lucide-react';
import {
  announce,
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  Meter,
  RADIUS_CTRL,
  Skeleton,
} from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatPercent, formatQuantity, showingOf } from '@erp/kit/format';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatusMix } from '@erp/components/charts/StatusMix';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import {
  GOAL_STATUSES,
  type Goal,
  type GoalHealth,
  type GoalSummary,
  type GoalWatch,
  WATCH_LIMIT,
} from '../lib/performanceHub';
import { goalLink, goalsPath } from '../lib/paths';

const HEALTH: Readonly<
  Record<GoalHealth, { label: string; tone: 'bad' | 'warn' | 'good' | 'muted' }>
> = {
  overdue: { label: 'Overdue', tone: 'bad' },
  closing: { label: 'Closing in', tone: 'warn' },
  on_track: { label: 'On time', tone: 'good' },
  no_due: { label: 'No due date', tone: 'muted' },
};

function goalMeta(goal: Goal, owner: string): string {
  return [
    owner,
    goal.metric &&
      (goal.target !== null
        ? `${goal.metric}, target ${formatQuantity(goal.target)}`
        : goal.metric),
    goal.due && `due ${dayMediumLabel(goal.due)}`,
  ]
    .filter(Boolean)
    .join(' · ');
}

function WatchRow({ watch, owner }: { readonly watch: GoalWatch; readonly owner: string }) {
  const { goal, health, elapsed } = watch;
  const { label, tone } = HEALTH[health];
  return (
    <li>
      <Link
        to={goalLink(goal.id)}
        className={cn(
          focusRing,
          RADIUS_CTRL,
          '-mx-1.5 flex min-w-0 flex-col gap-1 px-1.5 py-1.5 hover:bg-panel2',
        )}
      >
        <span className="flex min-w-0 items-center gap-2">
          <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-medium')}>
            {goal.name}
          </span>
          <Chip tone={tone} icon={null} className="shrink-0">
            {label}
          </Chip>
        </span>
        <span className={cn(chromeText.xs, 'truncate text-ink3')}>{goalMeta(goal, owner)}</span>
        {elapsed !== null && (
          <Meter
            value={elapsed}
            max={1}
            height={4}
            tone={tone === 'muted' ? 'accent' : tone}
            label={`${goal.name}: ${formatPercent(elapsed * 100, 0)} of its time gone`}
          />
        )}
      </Link>
    </li>
  );
}

/**
 * Goals by status and the active goals that need a look, overdue first. The
 * viewer can list every active goal instead of the first few; "Show all"
 * hands focus to the first goal it adds.
 */
export function GoalsToWatch({
  loaded,
  failed,
  error,
  onRetry,
  summary,
  watch,
  nameOf,
  canCreate,
  showAll,
  onShowAll,
}: {
  readonly loaded: boolean;
  /** The goals could not be read at all. */
  readonly failed: boolean;
  readonly error: string | null | undefined;
  readonly onRetry: () => void;
  readonly summary: GoalSummary;
  readonly watch: readonly GoalWatch[];
  readonly nameOf: (id: string) => string;
  readonly canCreate: boolean;
  readonly showAll: boolean;
  readonly onShowAll: (showAll: boolean) => void;
}) {
  const active = summary.byStatus.active;
  const hidden = active - watch.length;
  const listRef = useRef<HTMLUListElement>(null);
  const focusFrom = useRef<number | null>(null);

  useEffect(() => {
    const from = focusFrom.current;
    if (from === null || !showAll) return;
    focusFrom.current = null;
    listRef.current?.querySelectorAll<HTMLElement>('a[href]')[from]?.focus();
  }, [showAll, watch]);

  const toggleAll = (all: boolean) => {
    onShowAll(all);
    if (!loaded || failed) return;
    announce(
      all
        ? countOf(active, 'active goal')
        : showingOf(Math.min(WATCH_LIMIT, active), active, 'active goal'),
    );
  };

  const showEvery = () => {
    focusFrom.current = watch.length;
    onShowAll(true);
  };

  return (
    <ErpSection
      title="Goals to watch"
      icon={FlagIcon}
      landmark
      count={loaded ? watch.length : undefined}
      resetKeys={[watch]}
      description="Goals record a target, not a measured value, so the bar shows how much of each goal’s time has run, from when it was set to its due date."
      actions={
        showAll || active > WATCH_LIMIT ? (
          <ErpSwitch label="All active" checked={showAll} onChange={toggleAll} />
        ) : undefined
      }
      padded
    >
      {failed ? (
        <LoadFailed bare title="Goals could not load" error={error} onRetry={onRetry} />
      ) : !loaded ? (
        <Skeleton className="h-32 w-full" ariaLabel="Loading goals" />
      ) : (
        <ErpStack tight>
          <StatusMix
            label="Goals by status"
            parts={GOAL_STATUSES.map((s) => ({
              key: s.id,
              label: s.label,
              count: summary.byStatus[s.id],
              tone: s.tone,
            }))}
          />
          {watch.length === 0 ? (
            <EmptyState
              icon={<FlagIcon />}
              title="No active goals"
              hint="Set a goal and activate it to track it here."
              action={
                canCreate ? (
                  <ButtonLink to={`${goalsPath}?new=1`} variant="ghost">
                    New goal
                  </ButtonLink>
                ) : undefined
              }
            />
          ) : (
            <ul ref={listRef} className="m-0 flex list-none flex-col gap-1 p-0">
              {watch.map((w) => (
                <WatchRow key={w.goal.id} watch={w} owner={nameOf(w.goal.employeeId)} />
              ))}
            </ul>
          )}
          {!showAll && hidden > 0 && (
            <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-1.5 text-ink3')}>
              {`${showingOf(watch.length, active, 'active goal')}.`}
              <Btn size="xs" variant="ghost" data-print="hide" onClick={showEvery}>
                Show all
              </Btn>
            </p>
          )}
        </ErpStack>
      )}
    </ErpSection>
  );
}
