import { Link } from 'react-router-dom';
import { Building2Icon, CommandIcon, LayoutGridIcon, PinIcon, SearchIcon } from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  SegmentedBarSvg,
  type SegmentedBarItem,
} from '@linearbits/sdk/ui';
import { hueForName, initialsOf } from '@linearbits/sdk';
import { shortcutHint } from '@/lib/utils/keyboard';
import { ERP_PATHS } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';

function greeting(now: Date): string {
  const hour = now.getHours();
  if (hour < 5) return 'Working late';
  if (hour < 12) return 'Good morning';
  if (hour < 18) return 'Good afternoon';
  return 'Good evening';
}

/**
 * Supabase Studio `TopSection`-inspired workspace hero for ERP Home:
 * clean company/workspace title, live subdomain pill, 3-column SingleStat
 * summary row, and primary command/app actions.
 */
export function ErpHomeHero({
  displayName,
  parentWorkspaceName,
  activeHost,
  baseDomain,
  isPersonalMode,
  activeAreas,
  roles,
  modulesOnCount,
  totalScreens,
  pinnedCount,
  categorySegments,
  onOpenPalette,
  onFocusPinned,
}: {
  readonly displayName: string;
  readonly parentWorkspaceName?: string | undefined;
  readonly activeHost?: string | undefined;
  readonly baseDomain?: string | undefined;
  readonly isPersonalMode: boolean;
  readonly activeAreas: string;
  /** Every role the person holds here, by name. */
  readonly roles: readonly string[];
  readonly modulesOnCount: number;
  readonly totalScreens: number;
  readonly pinnedCount: number;
  readonly categorySegments: readonly SegmentedBarItem[];
  readonly onOpenPalette: () => void;
  readonly onFocusPinned: () => void;
}) {
  const now = new Date();
  return (
    <section
      data-erp-hue={hueForName(displayName)}
      className="grid grid-cols-1 items-center gap-6 border-b border-border-default pb-6 lg:grid-cols-[minmax(0,1fr)_auto]"
      aria-label="Workspace"
    >
      <div className="flex min-w-0 flex-col gap-5">
        <div className="flex min-w-0 items-center gap-4">
          <span
            aria-hidden="true"
            className="grid size-12 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-base font-medium text-foreground"
          >
            {isPersonalMode ? (
              <Building2Icon className="size-5 text-foreground-light" strokeWidth={1.5} />
            ) : (
              initialsOf(displayName)
            )}
          </span>
          <div className="min-w-0 wrap-anywhere">
            <p className="heading-meta text-foreground-lighter">
              {greeting(now)} ·{' '}
              {now.toLocaleDateString(undefined, {
                weekday: 'short',
                month: 'short',
                day: 'numeric',
              })}
            </p>
            <h2 className="mt-0.5 text-3xl leading-tight font-medium tracking-tight text-foreground">
              {displayName}
            </h2>
            <p
              className={cn(
                chromeText.xs,
                'mt-1 flex flex-wrap items-center gap-2 text-foreground-light',
              )}
            >
              <span>
                {isPersonalMode
                  ? `Workspace setup${activeAreas ? ` · ${activeAreas} active` : ''}`
                  : [roles.join(', '), parentWorkspaceName ?? ''].filter(Boolean).join(' · ')}
              </span>
              {activeHost && (
                <span className="inline-flex items-center gap-1 rounded-[var(--radius)] border border-border-default bg-surface-75 px-1.5 py-0.5 font-mono text-[12px] text-foreground-light">
                  <span aria-hidden="true" className="size-1.5 rounded-full bg-accent" />
                  {activeHost}.{baseDomain ?? 'linearbits.com'}
                </span>
              )}
            </p>
          </div>
        </div>
        <div
          role="group"
          aria-label="Workspace totals"
          className="flex flex-wrap items-center gap-x-10 gap-y-4"
        >
          <Link
            to={ERP_PATHS.apps}
            className={cn(
              focusRing,
              'group flex min-w-0 items-center gap-3 rounded-[var(--radius)]',
            )}
          >
            <span className="grid size-11 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-foreground-light transition-colors group-hover:bg-surface-200 group-hover:text-foreground">
              <LayoutGridIcon aria-hidden="true" className="size-4" strokeWidth={1.5} />
            </span>
            <span className="min-w-0">
              <span className="heading-meta block text-foreground-lighter">Modules on</span>
              <span className="flex items-center gap-2.5">
                <span className="text-lg leading-tight font-medium text-foreground tabular-nums">
                  {formatCount(modulesOnCount)}
                </span>
                {categorySegments.length > 1 && (
                  <SegmentedBarSvg
                    segments={categorySegments}
                    width={72}
                    height={4}
                    title="Enabled modules by suite group"
                  />
                )}
              </span>
            </span>
          </Link>
          <button
            tabIndex={0}
            type="button"
            className={cn(
              focusRing,
              'group flex min-w-0 items-center gap-3 rounded-[var(--radius)] text-start',
            )}
            onClick={onOpenPalette}
          >
            <span className="grid size-11 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-foreground-light transition-colors group-hover:bg-surface-200 group-hover:text-foreground">
              <SearchIcon aria-hidden="true" className="size-4" strokeWidth={1.5} />
            </span>
            <span className="min-w-0">
              <span className="heading-meta block text-foreground-lighter">Screens</span>
              <span className="block text-lg leading-tight font-medium text-foreground tabular-nums">
                {formatCount(totalScreens)}
              </span>
            </span>
          </button>
          <button
            tabIndex={0}
            type="button"
            className={cn(
              focusRing,
              'group flex min-w-0 items-center gap-3 rounded-[var(--radius)] text-start disabled:opacity-75',
            )}
            disabled={pinnedCount === 0}
            onClick={onFocusPinned}
          >
            <span className="grid size-11 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-foreground-light transition-colors group-hover:bg-surface-200 group-hover:text-foreground">
              <PinIcon aria-hidden="true" className="size-4" strokeWidth={1.5} />
            </span>
            <span className="min-w-0">
              <span className="heading-meta block text-foreground-lighter">Pinned</span>
              <span className="flex items-baseline gap-1.5">
                <span className="text-lg leading-tight font-medium text-foreground tabular-nums">
                  {formatCount(pinnedCount)}
                </span>
                {pinnedCount === 0 && (
                  <span className={cn(chromeText.xs, 'text-foreground-lighter')}>
                    Pin any screen
                  </span>
                )}
              </span>
            </span>
          </button>
        </div>
      </div>
      <div className="erp-hero__actions">
        <Link
          to={ERP_PATHS.apps}
          className={cn(
            chromeText.sm,
            focusRing,
            'inline-flex h-9 items-center gap-1.5 rounded-[var(--radius)] border border-border-control bg-control px-3 font-medium text-foreground transition-colors hover:border-border-control-hover hover:bg-surface-200 active:scale-[0.98]',
          )}
        >
          <LayoutGridIcon aria-hidden="true" className="size-3.5 shrink-0" strokeWidth={1.5} />
          All apps
        </Link>
        <button
          tabIndex={0}
          type="button"
          onClick={onOpenPalette}
          aria-keyshortcuts="Meta+K Control+K"
          className={cn(
            chromeText.sm,
            focusRing,
            'inline-flex h-9 items-center gap-1.5 rounded-[var(--radius)] border border-border-brand bg-primary-solid px-3 font-medium text-primary-solid-foreground transition-colors hover:bg-primary-solid-hover active:scale-[0.98]',
          )}
        >
          <CommandIcon aria-hidden="true" className="size-3.5 shrink-0" strokeWidth={1.5} />
          Jump to…
          <kbd
            aria-hidden="true"
            className="ms-1 rounded border border-current/25 bg-black/10 px-1 py-0.5 font-mono text-[12px]"
          >
            {shortcutHint('K')}
          </kbd>
        </button>
      </div>
    </section>
  );
}
