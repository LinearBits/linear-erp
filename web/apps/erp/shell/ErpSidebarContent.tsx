import { useEffect, useId, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import {
  ChevronDown,
  ChevronsDownUp,
  ChevronsUpDown,
  Home,
  LayoutGrid,
  Search,
} from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  KeyboardShortcut,
  ProgressRingSvg,
  RADIUS_CTRL,
  SidebarControlMenu,
  SidebarTooltip,
  type SidebarBehavior,
} from '@linearbits/sdk/ui';
import { filterModulesForProductMode, productModeForModule } from '@/lib/navigation/productMode';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { subscribeAppLocation } from '@/lib/navigation/useAppLocation';
import { isExtendedFeatureFlagEnabled } from '@/lib/featureFlags';
import { useSiteConfig } from '@/platform/config/siteConfigContext';
import { shortcutHint } from '@/lib/utils/keyboard';
import { ERP_PATHS } from '@erp/erpPaths';
import { hueForCategory } from '@linearbits/sdk';
import { updateErpPrefs, useErpPrefs, withFoldToggled } from '@erp/hooks/useErpPrefs';
import { CHORD_HINT_DELAY_MS, chordHint } from '@erp/kit/navChords';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { ERP_MODULES, groupErpModules, isErpModuleEnabled } from './moduleRegistry';
import { GuestSignIn } from './GuestSignIn';
import { ProductSwitcher } from './ProductSwitcher';
import { ErpSidebarHelpPopover } from './ErpSidebarHelpPopover';
import { RailSearch, useRailSearch } from './RailSearch';
import { TechPrepRail } from './TechPrepRail';
import { focusRailGroups, OtherAppsToggle } from './ErpRailFocus';
import { isErpOnlyHref, moduleScreens, opensOutsideErp, searchScreens } from './screens';
import {
  AdminLinks,
  isModuleOpen,
  LearnSectionSlot,
  ModuleLink,
  PinnedScreens,
  UnifiedLink,
  WorkspaceSwitcher,
} from './ErpSidebarLinks';

/**
 * Shared Unified left rail: renders TechPrepRail on Learn/Jobs routes and the
 * compact ERP business suite rail on `/erp/*` workspaces, both unified with
 * Supabase-style hairline grouping, instant collapsed tooltips, and bottom
 * Sidebar Control (`PanelLeftDashed`) + Help (`?`) footer.
 */
export function ErpSidebarContent({
  collapsed,
  showTooltips = collapsed,
  showUtilityControls = true,
  sidebarBehavior = 'expandable',
  autoCollapsed = false,
  onChangeBehavior,
  onPopoverOpenChange,
  onNavigate,
  onOpenPalette,
  navigateTo,
  learnSection,
}: {
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly showUtilityControls?: boolean | undefined;
  readonly sidebarBehavior?: SidebarBehavior | undefined;
  readonly autoCollapsed?: boolean | undefined;
  readonly onChangeBehavior?: ((next: SidebarBehavior) => void) | undefined;
  readonly onPopoverOpenChange?: ((open: boolean) => void) | undefined;
  readonly onNavigate?: (() => void) | undefined;
  readonly onOpenPalette?: (() => void) | undefined;
  readonly navigateTo?: ((href: string) => void) | undefined;
  /** Learn's own sidebar content, shown on Learn routes when expanded. */
  readonly learnSection?: ReactNode;
}) {
  const bootstrap = useErpBootstrap();
  const directory = useErpWorkspaces({ background: true });
  const can = useErpCan();
  const viewerAccess = useErpViewerAccess();
  const prefs = useErpPrefs();
  const [query, setQuery] = useState('');
  const [revealedFor, setRevealedFor] = useState<string | null>(null);
  const othersId = useId();
  const navRef = useRef<HTMLElement>(null);
  const { searchProps, onResultKeyDown } = useRailSearch(navRef, query, setQuery);
  const lastReveal = useRef('');
  const currentPath = useSyncExternalStore(
    subscribeAppLocation,
    () => window.location.pathname,
    () => '/',
  );

  const handleSelect = (href: string) => {
    setQuery('');
    onNavigate?.();
    if (navigateTo) {
      navigateTo(href);
    } else {
      navigateToAppUrl(href);
    }
  };

  const isErpWorkspaceRoute =
    currentPath === ERP_PATHS.home || currentPath.startsWith(`${ERP_PATHS.home}/`);
  const enabled = bootstrap.data?.enabledModules;
  const { isGuest } = viewerAccess;
  const { config: siteConfig, configTrusted: siteConfigTrusted } = useSiteConfig();
  const erpEnabled = isExtendedFeatureFlagEnabled(siteConfig, 'erp', {
    configTrusted: siteConfigTrusted,
  });
  const accessibleCrossMode = ERP_MODULES.filter(
    (m) => isErpModuleEnabled(m, enabled) && viewerAccess.canViewModule(m),
  );
  const hasLearn = accessibleCrossMode.some((m) => productModeForModule(m) === 'learn');
  const hasCareer = accessibleCrossMode.some((m) => productModeForModule(m) === 'jobs');
  const erpModules = filterModulesForProductMode(ERP_MODULES, 'erp');
  const visible = erpModules.filter(
    (m) =>
      isErpModuleEnabled(m, enabled) &&
      viewerAccess.canViewModule(m) &&
      (!isGuest || opensOutsideErp(m)),
  );
  const guestSafe = <T extends { readonly href: string }>(screens: T[]): T[] =>
    isGuest ? screens.filter((s) => !isErpOnlyHref(s.href)) : screens;
  const needle = collapsed ? '' : query.trim();
  useEffect(() => {
    const nav = navRef.current;
    const key = JSON.stringify([currentPath, collapsed, needle]);
    if (!nav?.clientHeight || lastReveal.current === key) return;
    if (needle) {
      nav.scrollTop = 0;
      lastReveal.current = key;
      return;
    }
    const current = Array.from(nav.querySelectorAll<HTMLElement>('a[aria-current="page"]')).at(-1);
    const active = current ?? nav.querySelector<HTMLElement>('a[data-context]');
    if (!active) return;
    lastReveal.current = key;
    const viewport = nav.getBoundingClientRect();
    const row = active.getBoundingClientRect();
    if (row.top >= viewport.top && row.bottom <= viewport.bottom) return;
    if (nav.closest('dialog')) nav.scrollTop += row.top - viewport.top - 48;
    else if (row.top < viewport.top) nav.scrollTop += row.top - viewport.top - 8;
    else nav.scrollTop += row.bottom - viewport.bottom + 8;
  });
  const matches = needle
    ? guestSafe(searchScreens(visible, can, enabled, needle, viewerAccess.canViewPage))
    : [];
  const groups = groupErpModules(visible);
  const moduleOpen = (module: (typeof visible)[number]) =>
    isModuleOpen(module, currentPath, can, enabled, viewerAccess.canViewPage);
  const openCategory = prefs.railFocus
    ? (groups.find((g) => g.modules.some(moduleOpen))?.category ?? null)
    : null;
  const focus = focusRailGroups(groups, openCategory);
  const revealed = openCategory !== null && revealedFor === openCategory;
  const shown = revealed ? [...focus.primary, ...focus.others] : focus.primary;
  const learnSlot = collapsed ? null : learnSection;
  const learningListed = groups.some((g) => g.category === 'Learning');
  const learningShown = shown.some((g) => g.category === 'Learning');
  const learnInline = learningShown && !prefs.foldedCategories.includes('Learning');
  const learnTop = !learnInline && (!learningListed || learningShown);

  if (!isErpWorkspaceRoute) {
    return (
      <TechPrepRail
        collapsed={collapsed}
        showTooltips={showTooltips}
        showUtilityControls={showUtilityControls}
        isGuest={isGuest}
        currentPath={currentPath}
        navRef={navRef}
        learnSlot={learnSlot}
        modules={accessibleCrossMode}
        canViewPage={viewerAccess.canViewPage}
        canOpenAdmin={viewerAccess.canOpenAdmin}
        canLaunchPlatformAdmin={!isGuest && directory.data?.canLaunchPlatformAdmin === true}
        sidebarBehavior={sidebarBehavior}
        autoCollapsed={autoCollapsed}
        onChangeBehavior={onChangeBehavior}
        onPopoverOpenChange={onPopoverOpenChange}
        onNavigate={onNavigate}
        onSelect={handleSelect}
        onOpenPalette={onOpenPalette}
      />
    );
  }

  const renderGroup = (group: (typeof groups)[number]) => {
    const folded = !collapsed && prefs.foldedCategories.includes(group.category);
    return (
      <div
        key={group.category}
        data-erp-hue={hueForCategory(group.category)}
        className={collapsed ? 'mt-1.5 border-t border-border-default pt-1.5' : 'mt-2'}
      >
        {!collapsed && (
          <button
            type="button"
            aria-expanded={!folded}
            onClick={() => updateErpPrefs((p) => withFoldToggled(p, group.category))}
            className={cn(
              focusRing,
              'heading-meta erp-rail__category flex w-full items-center gap-1.5 rounded px-2 text-foreground-lighter hover:text-ink',
            )}
          >
            <span aria-hidden="true" className="erp-rail__cat-dot size-1.5 rounded-full" />
            <span className="flex-1 text-start">{group.category}</span>
            <ChevronDown
              aria-hidden="true"
              className={cn(
                'size-3 transition-transform motion-reduce:transition-none',
                folded && '-rotate-90 rtl:rotate-90',
              )}
            />
          </button>
        )}
        {!folded && group.category === 'Learning' && learnSlot && (
          <LearnSectionSlot>{learnSlot}</LearnSectionSlot>
        )}
        {!folded && (
          <ul className={cn('flex flex-col gap-0.5', collapsed && 'items-center')}>
            {group.modules.map((module) => {
              const open = moduleOpen(module);
              const children =
                open && !collapsed && module.id !== 'settings'
                  ? guestSafe(moduleScreens(module, can, enabled, viewerAccess.canViewPage))
                  : [];
              return (
                <li key={module.id} className={collapsed ? 'w-full' : undefined}>
                  <ModuleLink
                    module={module}
                    collapsed={collapsed}
                    showTooltips={showTooltips}
                    open={open}
                    hasChildren={children.length > 0}
                    onSelect={handleSelect}
                  />
                  {children.length > 0 && (
                    <ul className="erp-rail__sub mt-0.5 mb-1 ms-[1.1rem] flex flex-col gap-0.5 border-s ps-2">
                      {children.map((link) => (
                        <li key={link.href}>
                          <UnifiedLink
                            href={link.href}
                            exact={link.href === '/jobs' || link.href === '/learn'}
                            hue={hueForCategory(group.category)}
                            onSelect={handleSelect}
                            className="py-0.5 text-[0.8rem]"
                          >
                            <span className="truncate">{link.label}</span>
                          </UnifiedLink>
                        </li>
                      ))}
                    </ul>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </div>
    );
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      {isGuest ? (
        <GuestSignIn collapsed={collapsed} showTooltips={showTooltips} onNavigate={onNavigate} />
      ) : (
        <>
          <ProductSwitcher
            activeProduct="erp"
            collapsed={collapsed}
            showTooltips={showTooltips}
            isGuest={isGuest}
            hasLearn={hasLearn}
            hasCareer={hasCareer}
            erpEnabled={erpEnabled || isErpWorkspaceRoute}
            canOpenAdmin={viewerAccess.canOpenAdmin}
            canLaunchPlatformAdmin={directory.data?.canLaunchPlatformAdmin === true}
            onSelect={handleSelect}
            onOpenChange={onPopoverOpenChange}
          />
          <WorkspaceSwitcher
            collapsed={collapsed}
            showTooltips={showTooltips}
            onSelect={handleSelect}
          />
        </>
      )}
      {onOpenPalette && (
        <div
          className={cn(
            'erp-rail__tools flex shrink-0 gap-1 px-2 pt-2',
            collapsed && 'justify-center px-0',
          )}
        >
          <SidebarTooltip
            label="Search & Jump to…"
            shortcut={shortcutHint('K')}
            enabled={showTooltips}
          >
            <button
              type="button"
              onClick={onOpenPalette}
              aria-label={collapsed ? `Jump to (${shortcutHint('K')})` : undefined}
              aria-keyshortcuts="Meta+K Control+K"
              className={cn(
                chromeText.xs,
                focusRing,
                RADIUS_CTRL,
                'erp-rail__command flex min-w-0 items-center gap-2 border border-border-control bg-field text-foreground-light transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-ink',
                collapsed ? 'size-8 justify-center px-0' : 'flex-1 px-2',
              )}
            >
              <Search aria-hidden="true" className="size-3.5 shrink-0" />
              {!collapsed && (
                <>
                  <span className="flex-1 truncate text-left">Jump to…</span>
                  <KeyboardShortcut keys={['Meta', 'K']} variant="pill" className="erp-kbd" />
                </>
              )}
            </button>
          </SidebarTooltip>
        </div>
      )}

      {!collapsed && (
        <div className="flex shrink-0 items-center gap-1 px-2 pt-1.5">
          <RailSearch {...searchProps} label="Find a screen" placeholder="Filter suites…" />
          {groups.length > 1 &&
            (() => {
              const allCats = groups.map((g) => g.category);
              const allFolded = allCats.every((c) => prefs.foldedCategories.includes(c));
              return (
                <button
                  type="button"
                  aria-pressed={allFolded}
                  onClick={() =>
                    updateErpPrefs((p) => ({
                      ...p,
                      foldedCategories: allFolded ? [] : allCats,
                    }))
                  }
                  aria-label={
                    allFolded ? 'Expand all app categories' : 'Collapse all app categories'
                  }
                  title={allFolded ? 'Expand all categories' : 'Collapse all categories'}
                  className={cn(
                    focusRing,
                    RADIUS_CTRL,
                    'grid size-8 shrink-0 place-items-center border border-border-control bg-field text-foreground-light transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-ink pointer-coarse:size-11',
                  )}
                >
                  {allFolded ? (
                    <ChevronsUpDown aria-hidden="true" className="size-3.5" />
                  ) : (
                    <ChevronsDownUp aria-hidden="true" className="size-3.5" />
                  )}
                </button>
              );
            })()}
        </div>
      )}
      <nav
        ref={navRef}
        aria-label="Workspace apps"
        className="erp-rail__nav min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain px-2 py-2"
      >
        {needle ? (
          matches.length ? (
            <ul
              className="flex flex-col gap-0.5"
              aria-label="Matching screens"
              onKeyDown={onResultKeyDown}
            >
              {matches.map((match) => {
                const Icon = match.module.icon;
                return (
                  <li key={`${match.to}:${match.href}`}>
                    <UnifiedLink href={match.href} hue={match.hue} onSelect={handleSelect}>
                      <span aria-hidden="true" className="erp-chip size-5">
                        <Icon className="size-4" strokeWidth={1.65} />
                      </span>
                      <span className="min-w-0 flex-1 truncate">{match.label}</span>
                      <span
                        className={cn(chromeText.xs, 'max-w-[42%] shrink-0 truncate text-ink3')}
                      >
                        {match.label === match.module.title
                          ? match.module.category
                          : match.module.title}
                      </span>
                    </UnifiedLink>
                  </li>
                );
              })}
            </ul>
          ) : (
            <p role="status" className={cn(chromeText.xs, 'break-words px-2 py-3 text-ink3')}>
              No screen matches “{query.trim()}”.
            </p>
          )
        ) : (
          <>
            {learnSlot && learnTop && <LearnSectionSlot>{learnSlot}</LearnSectionSlot>}
            <div className={cn('flex flex-col gap-0.5', collapsed && 'items-center')}>
              <SidebarTooltip
                label="Home"
                shortcut={chordHint('h')}
                enabled={showTooltips}
                expandedDelayMs={CHORD_HINT_DELAY_MS}
              >
                <UnifiedLink
                  href={ERP_PATHS.workspace}
                  alias={ERP_PATHS.home}
                  exact
                  hue="indigo"
                  onSelect={handleSelect}
                  className={collapsed ? 'w-8 justify-center px-0' : undefined}
                >
                  <span aria-hidden="true" className="erp-chip size-5">
                    <Home className="size-4" strokeWidth={1.65} />
                  </span>
                  {collapsed ? <span className="sr-only">Home</span> : 'Home'}
                </UnifiedLink>
              </SidebarTooltip>
              {!isGuest && (
                <SidebarTooltip
                  label="Apps"
                  shortcut={chordHint('a')}
                  enabled={showTooltips}
                  expandedDelayMs={CHORD_HINT_DELAY_MS}
                >
                  <UnifiedLink
                    href={ERP_PATHS.apps}
                    exact
                    hue="indigo"
                    onSelect={handleSelect}
                    className={collapsed ? 'w-8 justify-center px-0' : undefined}
                  >
                    <span aria-hidden="true" className="erp-chip size-5">
                      <LayoutGrid className="size-4" strokeWidth={1.65} />
                    </span>
                    {collapsed ? <span className="sr-only">Apps</span> : 'Apps'}
                  </UnifiedLink>
                </SidebarTooltip>
              )}
            </div>

            <PinnedScreens
              collapsed={collapsed}
              showTooltips={showTooltips}
              onSelect={handleSelect}
            />

            <AdminLinks
              collapsed={collapsed}
              showTooltips={showTooltips}
              showConsole={false}
              showPlatform={!isGuest && directory.data?.canLaunchPlatformAdmin === true}
              onSelect={handleSelect}
            />

            {focus.primary.map(renderGroup)}
            {focus.others.length > 0 && (
              <>
                <OtherAppsToggle
                  collapsed={collapsed}
                  expanded={revealed}
                  count={focus.hiddenApps}
                  controls={othersId}
                  onToggle={() => setRevealedFor(revealed ? null : openCategory)}
                />
                <div id={othersId} hidden={!revealed}>
                  {revealed && focus.others.map(renderGroup)}
                </div>
              </>
            )}
          </>
        )}
      </nav>
      <footer
        aria-label={
          !isGuest && !collapsed && visible.length > 0
            ? 'Workspace suite coverage'
            : 'Sidebar controls'
        }
        className={cn(
          'erp-rail__foot flex shrink-0 items-center border-t border-border-default bg-dash-sidebar p-1.5',
          collapsed ? 'flex-col gap-1' : 'justify-between gap-1.5',
        )}
      >
        {onChangeBehavior ? (
          <SidebarControlMenu
            value={sidebarBehavior}
            onChange={onChangeBehavior}
            autoCollapsed={autoCollapsed}
            onOpenChange={onPopoverOpenChange}
          />
        ) : null}
        {!isGuest && !collapsed && visible.length > 0 && (
          <span className="inline-flex min-w-0 flex-1 items-center justify-center gap-1.5">
            <ProgressRingSvg
              value={visible.length}
              max={Math.max(visible.length, erpModules.length)}
              size={16}
              strokeWidth={2.2}
              tone="accent"
            />
            <span className={cn(chromeText.xs, 'truncate font-medium tabular-nums text-ink3')}>
              {visible.length}/{erpModules.length} suites
            </span>
          </span>
        )}
        <ErpSidebarHelpPopover
          collapsed={collapsed}
          showTooltips={showTooltips}
          onNavigate={onNavigate}
          onOpenChange={onPopoverOpenChange}
        />
      </footer>
    </div>
  );
}
