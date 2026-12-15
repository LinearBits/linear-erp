import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react';
import {
  ChevronDown,
  ChevronsDownUp,
  ChevronsUpDown,
  Command,
  Compass,
  Home,
  LayoutGrid,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
} from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  INPUT_CLS,
  ProgressRingSvg,
  RADIUS_CTRL,
} from '@linearbits/sdk/ui';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { subscribeAppLocation } from '@/lib/navigation/useAppLocation';
import { shortcutHint } from '@/lib/utils/keyboard';
import { ERP_PATHS } from '@erp/erpPaths';
import { hueForCategory } from '@linearbits/sdk';
import { updateErpPrefs, useErpPrefs, withFoldToggled } from '@erp/hooks/useErpPrefs';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { ERP_MODULES, groupErpModules, isErpModuleEnabled } from './moduleRegistry';
import { GuestSignIn } from './GuestSignIn';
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
 * Shared Unified ERP left rail: renders WorkspaceSwitcher (or Sign in for
 * guests), search, Home, Pinned Screens, Admin console, Learn's own section
 * under Learning, and all ERP_CATEGORIES (`Overview`,
 * `Learning`, `Career`, `Sales`, ..., `Workspace`). Works both inside `ErpLayout`
 * and standalone across `/learn/*` and `/jobs/*`.
 */
export function ErpSidebarContent({
  collapsed,
  onToggleCollapse,
  onNavigate,
  onOpenPalette,
  navigateTo,
  learnSection,
}: {
  readonly collapsed: boolean;
  readonly onToggleCollapse?: (() => void) | undefined;
  readonly onNavigate?: (() => void) | undefined;
  readonly onOpenPalette?: (() => void) | undefined;
  readonly navigateTo?: ((href: string) => void) | undefined;
  /** Learn's own sidebar content, shown under the Learning category on the expanded rail. */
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
  const categoryHeadings = useRef(new Map<string, HTMLButtonElement>());
  const pendingJump = useRef<string | null>(null);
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
  // Keep Tech Prep routes cleanly in TechPrepRail and ERP routes focused on business modules.
  const visible = ERP_MODULES.filter(
    (m) =>
      isErpModuleEnabled(m, enabled) &&
      viewerAccess.canViewModule(m) &&
      (!isGuest || opensOutsideErp(m)) &&
      (!isErpWorkspaceRoute || (m.category !== 'Learning' && m.category !== 'Career')),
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

  function revealCategory() {
    const category = pendingJump.current;
    const nav = navRef.current;
    if (!category || !nav) return;
    const heading = categoryHeadings.current.get(category);
    if (!heading) return;
    pendingJump.current = null;
    heading.focus({ preventScroll: true });
    nav.scrollTop += heading.getBoundingClientRect().top - nav.getBoundingClientRect().top - 4;
  }
  useLayoutEffect(revealCategory);

  if (!isErpWorkspaceRoute) {
    return (
      <TechPrepRail
        collapsed={collapsed}
        isGuest={isGuest}
        currentPath={currentPath}
        navRef={navRef}
        learnSlot={learnSlot}
        modules={visible}
        enabled={enabled}
        can={can}
        canViewPage={viewerAccess.canViewPage}
        canOpenAdmin={viewerAccess.canOpenAdmin}
        canLaunchPlatformAdmin={!isGuest && directory.data?.canLaunchPlatformAdmin === true}
        onNavigate={onNavigate}
        onSelect={handleSelect}
        onToggleCollapse={onToggleCollapse}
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
        className={collapsed ? 'mt-1.5 border-t border-edge pt-1.5' : 'mt-2'}
      >
        {!collapsed && (
          <button
            type="button"
            ref={(node) => {
              if (node) categoryHeadings.current.set(group.category, node);
              else categoryHeadings.current.delete(group.category);
            }}
            aria-expanded={!folded}
            onClick={() => updateErpPrefs((p) => withFoldToggled(p, group.category))}
            className={cn(
              chromeText.xs,
              focusRing,
              'erp-rail__category flex w-full items-center gap-1.5 rounded px-2 font-semibold text-ink3 hover:text-ink',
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
          <ul className="flex flex-col gap-0.5">
            {group.modules.map((module) => {
              const open = moduleOpen(module);
              const children =
                open && !collapsed
                  ? guestSafe(moduleScreens(module, can, enabled, viewerAccess.canViewPage))
                  : [];
              return (
                <li key={module.id}>
                  <ModuleLink
                    module={module}
                    collapsed={collapsed}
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
    <>
      {!collapsed && onToggleCollapse && groups.length > 1 && (
        <nav className="erp-rail__jump" aria-label="Jump to suite group">
          {groups.map(({ category, modules }) => {
            const Icon = modules[0]?.icon;
            if (!Icon) return null;
            return (
              <button
                type="button"
                key={category}
                aria-label={`Jump to ${category}`}
                title={category}
                aria-current={modules.some(moduleOpen) ? 'location' : undefined}
                className={focusRing}
                onClick={() => {
                  pendingJump.current = category;
                  setQuery('');
                  if (focus.others.some((other) => other.category === category)) {
                    setRevealedFor(openCategory);
                  }
                  if (prefs.foldedCategories.includes(category)) {
                    updateErpPrefs((p) => withFoldToggled(p, category));
                  } else if (!needle) revealCategory();
                }}
              >
                <Icon className="size-4" aria-hidden="true" />
              </button>
            );
          })}
        </nav>
      )}
      {isGuest ? (
        <GuestSignIn collapsed={collapsed} onNavigate={onNavigate} />
      ) : (
        <WorkspaceSwitcher collapsed={collapsed} onSelect={handleSelect} />
      )}
      <div className={cn('flex shrink-0 gap-1.5 px-2 pt-2', collapsed && 'flex-col items-center')}>
        {onOpenPalette && (
          <button
            type="button"
            onClick={onOpenPalette}
            aria-keyshortcuts="Meta+K Control+K"
            title={`Search & jump to any screen (${shortcutHint('K')})`}
            className={cn(
              chromeText.xs,
              focusRing,
              RADIUS_CTRL,
              'erp-rail__command flex min-w-0 items-center gap-2 border border-edge bg-panel px-2 text-ink3 hover:border-edge2 hover:text-ink',
              collapsed ? 'size-9 justify-center px-0' : 'flex-1',
            )}
          >
            <Command aria-hidden="true" className="size-3.5 shrink-0" />
            {collapsed ? (
              <span className="sr-only">Jump to</span>
            ) : (
              <>
                <span className="flex-1 truncate text-left">Jump to…</span>
                <kbd aria-hidden="true" className="erp-kbd">
                  {shortcutHint('K')}
                </kbd>
              </>
            )}
          </button>
        )}
        {onToggleCollapse && (
          <button
            type="button"
            onClick={onToggleCollapse}
            data-erp-rail-toggle=""
            aria-label={collapsed ? 'Expand the sidebar' : 'Collapse the sidebar'}
            aria-keyshortcuts="["
            title={collapsed ? 'Expand ([)' : 'Collapse ([)'}
            className={cn(
              focusRing,
              RADIUS_CTRL,
              'grid size-9 shrink-0 place-items-center text-ink3 hover:bg-panel2 hover:text-ink',
              !onOpenPalette && !collapsed && 'ms-auto',
            )}
          >
            {collapsed ? (
              <PanelLeftOpen aria-hidden="true" className="size-4 rtl:-scale-x-100" />
            ) : (
              <PanelLeftClose aria-hidden="true" className="size-4 rtl:-scale-x-100" />
            )}
          </button>
        )}
      </div>

      {!collapsed && (
        <div className="flex shrink-0 items-center gap-1 px-2 pt-1.5">
          <label className="relative block min-w-0 flex-1">
            <span className="sr-only">Find a screen</span>
            <Search
              aria-hidden="true"
              className="erp-rail__search-icon pointer-events-none absolute top-1/2 size-3.5 -translate-y-1/2 text-ink3"
            />
            <input
              id="erp-rail-search"
              name="rail-search"
              type="search"
              value={query}
              placeholder="Find a screen"
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(event) => {
                if (event.key !== 'Escape' || !query) return;
                event.preventDefault();
                setQuery('');
              }}
              className={cn(INPUT_CLS, 'erp-rail__search w-full ps-8')}
            />
          </label>
          {groups.length > 1 && (() => {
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
                aria-label={allFolded ? 'Expand all app categories' : 'Collapse all app categories'}
                title={allFolded ? 'Expand all categories' : 'Collapse all categories'}
                className={cn(
                  focusRing,
                  RADIUS_CTRL,
                  'grid size-8 shrink-0 place-items-center border border-edge bg-panel text-ink3 hover:border-edge2 hover:text-ink pointer-coarse:size-11',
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
        className="erp-rail__nav min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain px-2 pb-3"
      >
        {needle ? (
          matches.length ? (
            <ul className="flex flex-col gap-0.5" aria-label="Matching screens">
              {matches.map((match) => {
                const Icon = match.module.icon;
                return (
                  <li key={`${match.to}:${match.href}`}>
                    <UnifiedLink href={match.href} hue={match.hue} onSelect={handleSelect}>
                      <span aria-hidden="true" className="erp-chip size-6">
                        <Icon className="size-3.5" />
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
            <UnifiedLink
              href={ERP_PATHS.workspace}
              alias={ERP_PATHS.home}
              exact
              hue="indigo"
              title={collapsed ? 'Home' : undefined}
              onSelect={handleSelect}
              className={cn('mt-1', collapsed && 'justify-center px-0')}
            >
              <span aria-hidden="true" className="erp-chip size-6">
                <Home className="size-3.5" />
              </span>
              {collapsed ? <span className="sr-only">Home</span> : 'Home'}
            </UnifiedLink>
            {!isGuest && (
              <UnifiedLink
                href={ERP_PATHS.apps}
                exact
                hue="indigo"
                title={collapsed ? 'Apps' : undefined}
                onSelect={handleSelect}
                className={cn('mt-0.5', collapsed && 'justify-center px-0')}
              >
                <span aria-hidden="true" className="erp-chip size-6">
                  <LayoutGrid className="size-3.5" />
                </span>
                {collapsed ? <span className="sr-only">Apps</span> : 'Apps'}
              </UnifiedLink>
            )}
            <UnifiedLink
              href="/learn"
              exact
              hue="teal"
              title={collapsed ? 'Back to Tech Prep' : undefined}
              onSelect={handleSelect}
              className={cn('mt-0.5', collapsed && 'justify-center px-0')}
            >
              <span aria-hidden="true" className="erp-chip size-6">
                <Compass className="size-3.5" />
              </span>
              {collapsed ? <span className="sr-only">Tech Prep</span> : 'Tech Prep'}
            </UnifiedLink>

            <PinnedScreens collapsed={collapsed} onSelect={handleSelect} />

            <AdminLinks
              collapsed={collapsed}
              showConsole={viewerAccess.canOpenAdmin}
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
      {!isGuest && !collapsed && visible.length > 0 && (
        <footer
          aria-label="Workspace suite coverage"
          className="flex shrink-0 items-center justify-between gap-2 border-t border-edge/70 bg-panel2/35 px-2.5 py-1.5"
        >
          <span className="inline-flex min-w-0 items-center gap-1.5">
            <ProgressRingSvg
              value={visible.length}
              max={Math.max(visible.length, ERP_MODULES.length)}
              size={18}
              strokeWidth={2.2}
              tone="accent"
            />
            <span className={cn(chromeText.xs, 'truncate font-medium tabular-nums text-ink3')}>
              {visible.length}/{ERP_MODULES.length} suites
            </span>
          </span>
          <span className={cn(chromeText.xs, 'shrink-0 tabular-nums text-ink3')}>
            {groups.length} {groups.length === 1 ? 'group' : 'groups'}
          </span>
        </footer>
      )}
    </>
  );
}
