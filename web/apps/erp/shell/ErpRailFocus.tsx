import { ChevronDownIcon, EllipsisIcon } from 'lucide-react';
import { chromeText, cn, SidebarRowIcon, sidebarRowClass } from '@linearbits/sdk/ui';

interface RailGroup {
  readonly category: string;
  readonly modules: readonly unknown[];
}

export interface RailFocus<G extends RailGroup> {
  /** Groups listed straight away: the open app's category, or every group when nothing is open. */
  readonly primary: readonly G[];
  /** Groups that wait behind the "Other apps" toggle. */
  readonly others: readonly G[];
  /** How many apps the toggle holds. */
  readonly hiddenApps: number;
}

/**
 * Splits the rail's category groups around the category of the open app. With
 * no app open (Home, Apps, admin) or the open category missing, nothing is held back.
 */
export function focusRailGroups<G extends RailGroup>(
  groups: readonly G[],
  openCategory: string | null,
): RailFocus<G> {
  const active = openCategory ? groups.find((g) => g.category === openCategory) : undefined;
  if (!active) return { primary: groups, others: [], hiddenApps: 0 };
  const others = groups.filter((g) => g !== active);
  return {
    primary: [active],
    others,
    hiddenApps: others.reduce((sum, g) => sum + g.modules.length, 0),
  };
}

export function OtherAppsToggle({
  collapsed,
  expanded,
  count,
  controls,
  onToggle,
}: {
  readonly collapsed: boolean;
  readonly expanded: boolean;
  readonly count: number;
  readonly controls: string;
  readonly onToggle: () => void;
}) {
  const label = expanded
    ? 'Hide other apps'
    : `Show ${count} other ${count === 1 ? 'app' : 'apps'}`;
  return (
    <button
      tabIndex={0}
      type="button"
      aria-label={label}
      aria-expanded={expanded}
      aria-controls={controls}
      title={collapsed ? label : undefined}
      onClick={onToggle}
      data-erp-rail-others=""
      className={cn(
        sidebarRowClass({ collapsed }),
        'mt-2 text-foreground-lighter',
        !collapsed && 'w-full',
      )}
    >
      <SidebarRowIcon icon={EllipsisIcon} />
      {!collapsed && (
        <>
          <span className="min-w-0 flex-1 truncate text-start">
            {expanded ? 'Hide other apps' : 'Other apps'}
          </span>
          {!expanded && <span className={cn(chromeText.xs, 'tabular-nums')}>{count}</span>}
          <ChevronDownIcon
            aria-hidden="true"
            className={cn(
              'size-3 shrink-0 transition-transform motion-reduce:transition-none',
              expanded ? 'rotate-180' : '-rotate-90 rtl:rotate-90',
            )}
          />
        </>
      )}
    </button>
  );
}
