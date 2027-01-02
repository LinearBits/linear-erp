import { useEffect, useId, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import {
  ChevronDownIcon,
  ChevronsDownUpIcon,
  ChevronsUpDownIcon,
  HomeIcon,
  SearchXIcon,
  ServerCogIcon,
} from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  SidebarControlMenu,
  SidebarFrame,
  SidebarGroup,
  SidebarRowIcon,
  type SidebarBehavior,
} from '@linearbits/sdk/ui';
import { platformAdminUrl } from '@/lib/adminUrl';
import { filterModulesForProductMode } from '@/lib/navigation/productMode';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { subscribeAppLocation } from '@/lib/navigation/useAppLocation';
import { ERP_PATHS } from '@erp/erpPaths';
import { hueForCategory } from '@linearbits/sdk';
import { updateErpPrefs, useErpPrefs, withFoldToggled } from '@erp/hooks/useErpPrefs';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { ERP_MENU, groupErpModules, isErpModuleEnabled } from './moduleMenu';
import { ErpSidebarHelpPopover } from './ErpSidebarHelpPopover';
import { RailSearch, useRailSearch } from './RailSearch';
import { TechPrepRail } from './TechPrepRail';
import { WorkspaceDirectoryRail } from './WorkspaceDirectoryRail';
import { focusRailGroups, OtherAppsToggle } from './ErpRailFocus';
import {
  groupScreenEntries,
  isErpOnlyHref,
  moduleReachable,
  moduleScreens,
  opensOutsideErp,
  searchScreens,
  type ErpScreenEntry,
} from './screens';
import {
  ErpRailPulse,
  isModuleOpen,
  ModuleLink,
  PinnedScreens,
  RailLink,
  UnifiedLink,
} from './ErpSidebarLinks';

function ScreenGroup({
  label,
  count,
  children,
}: {
  readonly label: string;
  readonly count: number;
  readonly children: ReactNode;
}) {
  const [expanded, setExpanded] = useState(true);
  return (
    <li>
      <button
        tabIndex={0}
        type="button"
        aria-expanded={expanded}
        onClick={() => setExpanded(!expanded)}
        className={cn(focusRing, 'erp-nav-caption erp-nav-section')}
      >
        <span className="truncate">{label}</span>
        <span aria-hidden="true" className="ms-auto font-normal tabular-nums">
          {count}
        </span>
        <ChevronDownIcon
          aria-hidden="true"
          className={cn(
            'size-3 shrink-0 motion-safe:transition-transform',
            !expanded && '-rotate-90 rtl:rotate-90',
          )}
        />
      </button>
      {expanded && <ul aria-label={label}>{children}</ul>}
    </li>
  );
}

function ScreenRows({
  screens,
  onSelect,
}: {
  readonly screens: readonly ErpScreenEntry[];
  readonly onSelect: (href: string) => void;
}) {
  const sections = groupScreenEntries(screens);
  if (sections.length === 1 && !sections[0]?.group) {
    const firstRecord = screens.findIndex((entry) => entry.surface);
    if (firstRecord > 0) {
      sections[0] = { items: screens.slice(0, firstRecord) };
      sections.push({ group: 'Records', items: screens.slice(firstRecord) });
    }
  }
  return (
    <ul className="erp-nav-screens">
      {sections.map(({ group, items }) => {
        const rows = items.map((entry) => (
          <li key={entry.href}>
            <UnifiedLink
              href={entry.href}
              exact={entry.href === '/jobs' || entry.href === '/learn'}
              nested
              hue={entry.hue}
              title={entry.label}
              onSelect={onSelect}
            >
              {entry.page?.icon && <SidebarRowIcon icon={entry.page.icon} />}
              <span className="min-w-0 truncate">{entry.label}</span>
            </UnifiedLink>
          </li>
        ));
        return group ? (
          <ScreenGroup key={group} label={group} count={items.length}>
            {rows}
          </ScreenGroup>
        ) : (
          rows
        );
      })}
    </ul>
  );
}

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
  const [preview, setPreview] = useState<{ path: string; id: string | null } | null>(null);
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
    setPreview(null);
    onNavigate?.();
    if (navigateTo) {
      navigateTo(href);
    } else {
      navigateToAppUrl(href);
    }
  };

  const isWorkspacesDirectory =
    currentPath === ERP_PATHS.workspaces || currentPath.startsWith(`${ERP_PATHS.workspaces}/`);
  const isErpWorkspaceRoute =
    !isWorkspacesDirectory &&
    (currentPath === ERP_PATHS.home || currentPath.startsWith(`${ERP_PATHS.home}/`));
  const enabled = bootstrap.data?.enabledModules;
  const { isGuest } = viewerAccess;
  const accessibleCrossMode = ERP_MENU.filter(
    (m) => isErpModuleEnabled(m, enabled) && viewerAccess.canViewModule(m),
  );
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
    const key = JSON.stringify([currentPath, collapsed, needle]);
    if (lastReveal.current === key) return;
    const nav = navRef.current;
    if (!nav?.clientHeight) return;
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
  }, [currentPath, collapsed, needle]);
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
  const learnSlot = collapsed ? null : learnSection;
  if (isWorkspacesDirectory) {
    return (
      <WorkspaceDirectoryRail
        collapsed={collapsed}
        showTooltips={showTooltips}
        isGuest={isGuest}
        canLaunchPlatformAdmin={!isGuest && directory.data?.canLaunchPlatformAdmin === true}
        sidebarBehavior={sidebarBehavior}
        autoCollapsed={autoCollapsed}
        navRef={navRef}
        onChangeBehavior={onChangeBehavior}
        onPopoverOpenChange={onPopoverOpenChange}
        onNavigate={onNavigate}
        onSelect={handleSelect}
      />
    );
  }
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

  const renderModule = (module: (typeof visible)[number]) => {
    const open = moduleOpen(module);
    const screens =
      !collapsed && module.id !== 'settings'
        ? guestSafe(moduleScreens(module, can, enabled, viewerAccess.canViewPage))
        : [];
    const expanded =
      screens.length > 0 && (preview?.path === currentPath ? preview.id === module.id : open);
    const label = (expanded ? 'Collapse ' : 'Expand ') + module.title + ' screens';
    return (
      <li key={module.id} data-erp-hue={hueForCategory(module.category)} className="erp-nav-app">
        <div className="erp-nav-app-row" data-open={open || undefined}>
          <ModuleLink
            module={module}
            collapsed={collapsed}
            showTooltips={showTooltips}
            open={open}
            hasChildren={expanded}
            onSelect={handleSelect}
          />
          {screens.length > 0 && (
            <button
              type="button"
              tabIndex={0}
              aria-label={label}
              title={label}
              aria-expanded={expanded}
              className={cn(focusRing, 'erp-nav-disclosure')}
              onClick={() => setPreview({ path: currentPath, id: expanded ? null : module.id })}
            >
              <ChevronDownIcon
                aria-hidden="true"
                className={cn(
                  'size-3.5 motion-safe:transition-transform',
                  !expanded && '-rotate-90 rtl:rotate-90',
                )}
              />
            </button>
          )}
        </div>
        {expanded && <ScreenRows key={currentPath} screens={screens} onSelect={handleSelect} />}
      </li>
    );
  };

  const renderGroup = (group: (typeof groups)[number]) => {
    const folded = !collapsed && prefs.foldedCategories.includes(group.category);
    const current =
      !collapsed && group.category === openCategory ? group.modules.find(moduleOpen) : undefined;
    const rest = group.modules.filter((module) => module !== current);
    return (
      <div key={group.category} className="erp-nav-category">
        {current && <ul className="erp-nav-current">{renderModule(current)}</ul>}
        {rest.length > 0 && (
          <SidebarGroup
            label={current ? `More in ${group.category}` : group.category}
            data-erp-hue={hueForCategory(group.category)}
            collapsed={collapsed}
            folded={folded}
            onToggle={() => updateErpPrefs((p) => withFoldToggled(p, group.category))}
          >
            <ul className="flex flex-col gap-0.5">{rest.map(renderModule)}</ul>
          </SidebarGroup>
        )}
      </div>
    );
  };

  const allCategories = groups.map((g) => g.category);
  const allFolded = allCategories.every((c) => prefs.foldedCategories.includes(c));
  const toggleAll = () => {
    setPreview(allFolded ? null : { path: currentPath, id: null });
    updateErpPrefs((p) => ({
      ...p,
      foldedCategories: allFolded ? [] : allCategories,
    }));
  };

  return (
    <SidebarFrame
      collapsed={collapsed}
      label="Workspace apps"
      navRef={navRef}
      tools={
        !collapsed && (
          <div className="erp-nav-tools">
            <RailSearch {...searchProps} label="Find a screen" placeholder="Filter screens…" />
            {!needle && groups.length > 1 && (
              <button
                tabIndex={0}
                type="button"
                aria-pressed={allFolded}
                onClick={toggleAll}
                aria-label={allFolded ? 'Expand all app categories' : 'Collapse all app categories'}
                title={allFolded ? 'Expand all categories' : 'Collapse all categories'}
                className={cn(focusRing, 'erp-nav-toggle')}
              >
                {allFolded ? (
                  <ChevronsUpDownIcon aria-hidden="true" className="size-3.5" />
                ) : (
                  <ChevronsDownUpIcon aria-hidden="true" className="size-3.5" />
                )}
              </button>
            )}
          </div>
        )
      }
      belowNav={!collapsed && !needle ? <ErpRailPulse /> : undefined}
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
          <ErpSidebarHelpPopover
            collapsed={collapsed}
            showTooltips={showTooltips}
            onNavigate={onNavigate}
            onOpenChange={onPopoverOpenChange}
          />
        </>
      }
    >
      <div className="erp-nav" data-compact={collapsed || undefined}>
        {needle ? (
          matches.length ? (
            <>
              <p role="status" className="erp-nav-caption">
                {matches.length} {matches.length === 1 ? 'match' : 'matches'}
              </p>
              <ul
                className="erp-nav-matches flex flex-col gap-0.5"
                aria-label="Matching screens"
                onKeyDown={onResultKeyDown}
              >
                {matches.map((match) => {
                  return (
                    <li key={`${match.to}:${match.href}`}>
                      <UnifiedLink
                        href={match.href}
                        hue={match.hue}
                        onSelect={handleSelect}
                        title={match.label}
                      >
                        <SidebarRowIcon icon={match.page?.icon ?? match.module.icon} />
                        <span className="min-w-0 flex-1">
                          <span className="block truncate font-medium text-ink">{match.label}</span>
                          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                            {match.label === match.module.title
                              ? match.module.category
                              : match.module.title}
                          </span>
                        </span>
                      </UnifiedLink>
                    </li>
                  );
                })}
              </ul>
            </>
          ) : (
            <p
              role="status"
              className={cn(chromeText.xs, 'px-2 py-6 text-center wrap-anywhere text-ink2')}
            >
              <SearchXIcon aria-hidden="true" className="mx-auto mb-2 size-5 text-ink3" />
              No screen matches “{query.trim()}”.
              <button
                type="button"
                tabIndex={0}
                className={cn(
                  focusRing,
                  'mx-auto mt-1 block p-2 font-medium text-accent-text hover:underline',
                )}
                onClick={searchProps.clear}
              >
                Clear search
              </button>
            </p>
          )
        ) : (
          <>
            <div className="erp-nav-shortcuts">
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
              {!isGuest && directory.data?.canLaunchPlatformAdmin === true && (
                <RailLink
                  label="Platform Admin"
                  icon={ServerCogIcon}
                  href={platformAdminUrl()}
                  hue="amber"
                  collapsed={collapsed}
                  showTooltips={showTooltips}
                  onSelect={handleSelect}
                />
              )}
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
      </div>
    </SidebarFrame>
  );
}
