import { useEffect, useId, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import { ChevronsDownUpIcon, ChevronsUpDownIcon, HomeIcon, LayoutGridIcon } from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  ProgressRingSvg,
  RADIUS_CTRL,
  SidebarCommandButton,
  SidebarControlMenu,
  SidebarFrame,
  SidebarGroup,
  SidebarRowIcon,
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
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { ERP_MENU, groupErpModules, isErpModuleEnabled } from './moduleMenu';
import { GuestSignIn } from './GuestSignIn';
import { ProductSwitcher } from './ProductSwitcher';
import { ErpSidebarHelpPopover } from './ErpSidebarHelpPopover';
import { RailSearch, useRailSearch } from './RailSearch';
import { TechPrepRail } from './TechPrepRail';
import { focusRailGroups, OtherAppsToggle } from './ErpRailFocus';
import {
  groupScreenEntries,
  isErpOnlyHref,
  moduleReachable,
  moduleScreens,
  opensOutsideErp,
  searchScreens,
} from './screens';
import {
  AdminLinks,
  isModuleOpen,
  LearnSectionSlot,
  ModuleLink,
  PinnedScreens,
  RAIL_SUBLIST,
  RailLink,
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
  const accessibleCrossMode = ERP_MENU.filter(
    (m) => isErpModuleEnabled(m, enabled) && viewerAccess.canViewModule(m),
  );
  const hasLearn = accessibleCrossMode.some((m) => productModeForModule(m) === 'learn');
  const hasCareer = accessibleCrossMode.some((m) => productModeForModule(m) === 'jobs');
  const erpModules = filterModulesForProductMode(ERP_MENU, 'erp');
  const visible = erpModules.filter(
    (m) =>
      isErpModuleEnabled(m, enabled) &&
      viewerAccess.canViewModule(m) &&
      (!isGuest || opensOutsideErp(m)) &&
      // Until the role's grants are read, nothing is known to be closed.
      (!bootstrap.data || moduleReachable(m, can, enabled, viewerAccess.canViewPage)),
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
      <SidebarGroup
        key={group.category}
        label={group.category}
        data-erp-hue={hueForCategory(group.category)}
        collapsed={collapsed}
        folded={folded}
        onToggle={() => updateErpPrefs((p) => withFoldToggled(p, group.category))}
      >
        {group.category === 'Learning' && learnSlot && (
          <LearnSectionSlot>{learnSlot}</LearnSectionSlot>
        )}
        <ul className="flex flex-col gap-0.5">
          {group.modules.map((module) => {
            const open = moduleOpen(module);
            const children =
              open && !collapsed && module.id !== 'settings'
                ? guestSafe(moduleScreens(module, can, enabled, viewerAccess.canViewPage))
                : [];
            return (
              <li key={module.id}>
                <ModuleLink
                  module={module}
                  collapsed={collapsed}
                  showTooltips={showTooltips}
                  open={open}
                  hasChildren={children.length > 0}
                  onSelect={handleSelect}
                />
                {children.length > 0 && (
                  <ul className={RAIL_SUBLIST}>
                    {groupScreenEntries(children).map((section, idx) =>
                      section.group ? (
                        <li key={section.group} className={idx === 0 ? undefined : 'pt-1.5'}>
                          <div
                            className={cn(
                              chromeText.tight,
                              'px-2 pb-0.5 font-semibold tracking-wider text-ink3 uppercase',
                            )}
                          >
                            {section.group}
                          </div>
                          <ul aria-label={section.group} className="flex flex-col gap-0.5">
                            {section.items.map((link) => (
                              <li key={link.href}>
                                <UnifiedLink
                                  href={link.href}
                                  exact={link.href === '/jobs' || link.href === '/learn'}
                                  nested
                                  hue={hueForCategory(group.category)}
                                  onSelect={handleSelect}
                                >
                                  <span className="truncate">{link.label}</span>
                                </UnifiedLink>
                              </li>
                            ))}
                          </ul>
                        </li>
                      ) : (
                        section.items.map((link) => (
                          <li key={link.href}>
                            <UnifiedLink
                              href={link.href}
                              exact={link.href === '/jobs' || link.href === '/learn'}
                              nested
                              hue={hueForCategory(group.category)}
                              onSelect={handleSelect}
                            >
                              <span className="truncate">{link.label}</span>
                            </UnifiedLink>
                          </li>
                        ))
                      ),
                    )}
                  </ul>
                )}
              </li>
            );
          })}
        </ul>
      </SidebarGroup>
    );
  };

  const allCategories = groups.map((g) => g.category);
  const allFolded = allCategories.every((c) => prefs.foldedCategories.includes(c));
  const showCoverage = !isGuest && !collapsed && visible.length > 0;

  return (
    <SidebarFrame
      collapsed={collapsed}
      label="Workspace apps"
      navRef={navRef}
      header={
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
          {!isGuest ? (
            <WorkspaceSwitcher
              collapsed={collapsed}
              showTooltips={showTooltips}
              onSelect={handleSelect}
            />
          ) : showUtilityControls ? (
            <GuestSignIn
              collapsed={collapsed}
              showTooltips={showTooltips}
              onNavigate={onNavigate}
            />
          ) : null}
        </>
      }
      tools={
        <>
          {showUtilityControls && onOpenPalette && (
            <SidebarCommandButton
              collapsed={collapsed}
              showTooltip={showTooltips}
              onOpen={onOpenPalette}
              shortcut={shortcutHint('K')}
            />
          )}
          {!collapsed && (
            <div className="flex items-center gap-1">
              <RailSearch {...searchProps} label="Find a screen" placeholder="Filter suites…" />
              {groups.length > 1 && (
                <button
                  tabIndex={0}
                  type="button"
                  aria-pressed={allFolded}
                  onClick={() =>
                    updateErpPrefs((p) => ({
                      ...p,
                      foldedCategories: allFolded ? [] : allCategories,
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
                    <ChevronsUpDownIcon aria-hidden="true" className="size-3.5" />
                  ) : (
                    <ChevronsDownUpIcon aria-hidden="true" className="size-3.5" />
                  )}
                </button>
              )}
            </div>
          )}
        </>
      }
      footerLabel={showCoverage ? 'Workspace suite coverage' : undefined}
      footer={
        <>
          {onChangeBehavior ? (
            <SidebarControlMenu
              value={sidebarBehavior}
              onChange={onChangeBehavior}
              autoCollapsed={autoCollapsed}
              onOpenChange={onPopoverOpenChange}
            />
          ) : null}
          {showCoverage && (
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
        </>
      }
    >
      {needle ? (
        matches.length ? (
          <ul
            className="flex flex-col gap-0.5"
            aria-label="Matching screens"
            onKeyDown={onResultKeyDown}
          >
            {matches.map((match) => {
              return (
                <li key={`${match.to}:${match.href}`}>
                  <UnifiedLink href={match.href} hue={match.hue} onSelect={handleSelect}>
                    <SidebarRowIcon icon={match.module.icon} />
                    <span className="min-w-0 flex-1 truncate">{match.label}</span>
                    <span className={cn(chromeText.xs, 'max-w-[42%] shrink-0 truncate text-ink3')}>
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
          <div className="flex flex-col gap-0.5">
            <RailLink
              label="Home"
              icon={HomeIcon}
              chord="h"
              href={ERP_PATHS.workspace}
              alias={ERP_PATHS.home}
              exact
              hue="indigo"
              collapsed={collapsed}
              showTooltips={showTooltips}
              onSelect={handleSelect}
            />
            {!isGuest && (
              <RailLink
                label="Apps"
                icon={LayoutGridIcon}
                chord="a"
                href={ERP_PATHS.apps}
                exact
                hue="indigo"
                collapsed={collapsed}
                showTooltips={showTooltips}
                onSelect={handleSelect}
              />
            )}
            <AdminLinks
              collapsed={collapsed}
              showTooltips={showTooltips}
              showConsole={false}
              showPlatform={!isGuest && directory.data?.canLaunchPlatformAdmin === true}
              onSelect={handleSelect}
            />
          </div>

          <PinnedScreens
            collapsed={collapsed}
            showTooltips={showTooltips}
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
    </SidebarFrame>
  );
}
