import { Link } from 'react-router-dom';
import { LayoutDashboardIcon, LayoutGridIcon, PinIcon, SearchIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { hueForName } from '@linearbits/sdk';
import { ERP_PATHS } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { ErpScreenLink } from './ErpScreenLink';

const totalClass = cn(
  chromeText.sm,
  focusRing,
  'inline-flex items-center gap-1.5 rounded-[var(--radius)] px-2 py-1.5 text-ink2 transition-colors hover:bg-[var(--eh-soft)] hover:text-ink pointer-coarse:min-h-11',
);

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
  dashboardHref,
  onOpenPalette,
  onFocusPinned,
}: {
  readonly displayName: string;
  readonly parentWorkspaceName?: string | undefined;
  readonly activeHost?: string | undefined;
  readonly baseDomain?: string | undefined;
  readonly isPersonalMode: boolean;
  readonly activeAreas: string;
  readonly roles: readonly string[];
  readonly modulesOnCount: number;
  readonly totalScreens: number;
  readonly pinnedCount: number;
  readonly dashboardHref?: string | undefined;
  readonly onOpenPalette: () => void;
  readonly onFocusPinned: () => void;
}) {
  return (
    <section
      data-erp-hue={hueForName(displayName)}
      className="flex flex-wrap items-center gap-x-3 gap-y-2"
      aria-label="Workspace"
    >
      <div className="min-w-0 flex-[1_1_15rem] wrap-anywhere">
        <h2 className="text-base font-semibold text-ink sm:hidden">{displayName}</h2>
        <div className={cn(chromeText.sm, 'flex flex-wrap items-center gap-x-2 gap-y-1 text-ink2')}>
          <span>
            {isPersonalMode
              ? `Workspace setup${activeAreas ? ` · ${activeAreas} active` : ''}`
              : [roles.join(', '), parentWorkspaceName].filter(Boolean).join(' · ')}
          </span>
          {activeHost && (
            <span className="inline-flex items-center gap-1.5 rounded-[var(--radius)] bg-[var(--eh-soft)] px-1.5 py-0.5 font-mono text-[12px] text-[var(--eh-ink)]">
              <span
                aria-hidden="true"
                className="size-1.5 shrink-0 rounded-full bg-[var(--eh-ink)]"
              />
              {activeHost}.{baseDomain ?? 'linearbits.com'}
            </span>
          )}
        </div>
      </div>
      <div
        role="group"
        aria-label="Workspace totals"
        className="flex flex-wrap items-center gap-0.5 rounded-[var(--erp-card-radius)] border border-border-default bg-surface-100 p-0.5"
      >
        <Link to={ERP_PATHS.apps} title="All apps" className={totalClass}>
          <LayoutGridIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          <span>Modules on</span>
          <strong className="font-semibold text-ink">{formatCount(modulesOnCount)}</strong>
        </Link>
        <button
          tabIndex={0}
          type="button"
          className={totalClass}
          onClick={onOpenPalette}
          title="Search screens and records"
          aria-keyshortcuts="Meta+K Control+K"
        >
          <SearchIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          <span>Screens</span>
          <strong className="font-semibold text-ink">{formatCount(totalScreens)}</strong>
        </button>
        <button
          tabIndex={0}
          type="button"
          className={cn(totalClass, 'disabled:opacity-70 disabled:hover:bg-transparent')}
          disabled={pinnedCount === 0}
          onClick={onFocusPinned}
          title={pinnedCount === 0 ? 'Pin any screen' : 'Focus pinned screens'}
        >
          <PinIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          <span>Pinned</span>
          <strong className="font-semibold text-ink">{formatCount(pinnedCount)}</strong>
        </button>
      </div>
      {dashboardHref && (
        <ErpScreenLink
          href={dashboardHref}
          className={cn(
            chromeText.sm,
            focusRing,
            'inline-flex min-h-9 items-center justify-center gap-2 rounded-[var(--radius)] bg-primary-solid px-3 font-semibold text-primary-solid-foreground transition-colors hover:bg-primary-solid-hover pointer-coarse:min-h-11',
          )}
        >
          <LayoutDashboardIcon aria-hidden="true" className="size-4" />
          Open Dashboard
        </ErpScreenLink>
      )}
    </section>
  );
}
