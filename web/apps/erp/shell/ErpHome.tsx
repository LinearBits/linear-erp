import { lazy, Suspense, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  ArrowRightIcon,
  Building2Icon,
  ChevronDownIcon,
  ClockIcon,
  HomeIcon,
  LayoutGridIcon,
  ListIcon,
  PinIcon,
  PinOffIcon,
  SearchIcon,
  ServerCogIcon,
  XIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  focusRing,
  Select,
  Skeleton,
  TextInput,
  type SegmentedBarItem,
} from '@linearbits/sdk/ui';
import { platformAdminUrl } from '@/lib/adminUrl';
import { safeLocal } from '@/lib/persistence/safeStorage';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { ErrorBoundary } from '@/shell/ErrorBoundary';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import { hueForCategory, isPersonalReady } from '@linearbits/sdk';
import { formatCount } from '@erp/kit/format';
import { sessionRoleNames } from '@erp/kit/roleAccess';
import { ButtonLink } from '@erp/components/ButtonLink';
import { useWorkspaceCreation } from './erpRuntime';
import { ErpPage } from '@erp/components/ErpPage';
import {
  erpPrefsScopeKey,
  updateErpPrefs,
  useErpPrefs,
  withPinToggled,
  type ErpScreenRef,
} from '@erp/hooks/useErpPrefs';
import { useSlashFocus } from '@erp/components/pageKeys';
import { useErpBootstrap, useErpCan, useErpCompany, useErpSession } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpCurrentWorkspace, useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import type { ErpModuleInfo, ErpModuleMenu } from '@erp/kit/moduleMenu';
import { useErpChrome } from './erpChrome';
import { filterModulesForProductMode } from '@/lib/navigation/productMode';
import { ERP_MENU, groupErpModules, isErpModuleEnabled } from './moduleMenu';
import { ErpHomeHero } from './ErpHomeHero';
import { ErpHomeModuleCard, ErpHomeScreenChips } from './ErpHomeParts';
import { ErpHomeStart } from './ErpHomeStart';
import { ErpScreenLink } from './ErpScreenLink';
import { WorkspaceOnboardingCards } from './WorkspacePicker';
import {
  moduleLandingAvailable,
  moduleScreens,
  resolveModuleScreenHref,
  savedScreenAvailable,
  searchScreens,
} from './screens';

const ErpHomeBusinessPulse = lazy(() => import('./ErpHomeBusinessPulse'));

/** "Learning, Career & Workspace": the rail groups this viewer can actually open. */
export function activeAreasLabel(modules: readonly ErpModuleMenu[]): string {
  const areas = groupErpModules(modules).map((group) => group.category);
  if (areas.length <= 1) return areas.join('');
  return `${areas.slice(0, -1).join(', ')} & ${areas[areas.length - 1]}`;
}

const ERP_HOME_VIEW_KEY = 'lb:erp-home-view';
const ERP_HOME_BANNER_KEY = 'lb:erp-home-personal-banner';

/** Where a workspace owner turns modules on, once the settings module provides it. */
function moduleSettingsPath(): string | null {
  const settings = ERP_MENU.find((m) => m.id === 'settings');
  const page = settings?.pages?.find((p) => p.path === 'apps');
  return settings && page ? erpModulePath(settings.id, page.path) : null;
}

/** `/` & `/erp`: Linear ERP workspace hub with Business Pulse, onboarding, and ERP suites. */
export function ErpHome() {
  const navigate = useNavigate();
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const directory = useErpWorkspaces({ background: true });
  const { canCreate } = useWorkspaceCreation(directory.data);
  const can = useErpCan();
  const viewerAccess = useErpViewerAccess();
  const [moduleQuery, setModuleQuery] = useState('');
  const [category, setCategory] = useState('');
  const searchRef = useRef<HTMLInputElement>(null);
  const resultsRef = useRef<HTMLUListElement>(null);
  useSlashFocus(searchRef);
  const [moduleView, setModuleView] = useState<'compact' | 'cards'>(() =>
    safeLocal.getItem(ERP_HOME_VIEW_KEY) === 'cards' ? 'cards' : 'compact',
  );
  const [bannerOpen, setBannerOpen] = useState(
    () => safeLocal.getItem(ERP_HOME_BANNER_KEY) !== '0',
  );
  const setHomeView = (next: 'compact' | 'cards') => {
    setModuleView(next);
    safeLocal.setItem(ERP_HOME_VIEW_KEY, next);
  };
  const toggleBanner = () => {
    const next = !bannerOpen;
    setBannerOpen(next);
    safeLocal.setItem(ERP_HOME_BANNER_KEY, next ? '1' : '0');
  };
  const prefs = useErpPrefs();
  const chrome = useErpChrome();
  const tenantId = session.status === 'ready' ? session.selection.tenantId : null;
  const scopeKey = erpPrefsScopeKey(tenantId);
  const workspace = useErpCurrentWorkspace();
  const roles = sessionRoleNames(bootstrap.data?.roles, bootstrap.data?.role ?? workspace?.role);
  const enabled = bootstrap.data?.enabledModules;
  const erpModules = filterModulesForProductMode(ERP_MENU, 'erp');
  const accessible = erpModules.filter((m) => viewerAccess.canViewModule(m));
  const openable = new Map(
    accessible
      .filter((module) => isErpModuleEnabled(module, enabled))
      .flatMap((module) => {
        const screens = moduleScreens(module, can, enabled, viewerAccess.canViewPage);
        const landing = moduleLandingAvailable(module, can, enabled, viewerAccess.canViewPage);
        const href = landing ? resolveModuleScreenHref(module) : screens[0]?.href;
        return href
          ? [[module.id, { href, count: screens.length + Number(landing) }] as const]
          : [];
      }),
  );
  const on = accessible.filter((module) => openable.has(module.id));
  const off = accessible.filter((m) => !isErpModuleEnabled(m, enabled));
  const companyLocked = viewerAccess.isPersonalMode
    ? erpModules.filter((m: ErpModuleInfo) => !isPersonalReady(m))
    : [];
  const totalScreens = [...openable.values()].reduce((total, module) => total + module.count, 0);
  const settingsHref = moduleSettingsPath();
  const settingsModule = on.find((module) => module.id === 'settings');
  const settingsPath =
    settingsHref &&
    settingsModule &&
    savedScreenAvailable(settingsModule, settingsHref, can, enabled, viewerAccess.canViewPage)
      ? settingsHref
      : null;
  const name =
    workspace?.tenantName ?? (viewerAccess.isPersonalMode ? 'Linear ERP' : 'Company workspace');
  const company = useErpCompany();
  const pendingInvites = directory.data?.invitations.length ?? 0;
  const savedWorkspaces = directory.data?.workspaces.length ?? 0;
  const activeAreas = activeAreasLabel(on);
  const canReturnTo = (screen: ErpScreenRef) => {
    const module = on.find((candidate) => candidate.id === screen.moduleId);
    return (
      module && savedScreenAvailable(module, screen.path, can, enabled, viewerAccess.canViewPage)
    );
  };
  const pinnedScreens = (prefs.pinned[scopeKey] ?? []).filter(canReturnTo);
  const pinnedPaths = new Set(pinnedScreens.map((screen) => screen.path));
  const shortcuts = useRef<HTMLDivElement>(null);
  const recentScreens = (prefs.recents[scopeKey] ?? [])
    .filter((screen) => !pinnedPaths.has(screen.path) && canReturnTo(screen))
    .slice(0, 6);
  const query = moduleQuery.trim();
  const groupedOn = groupErpModules(on);
  const selectedGroup = groupedOn.find((group) => group.category === category);
  const compactCategoryGrid =
    !query &&
    !selectedGroup &&
    groupedOn.length > 1 &&
    groupedOn.every((group) => group.modules.length === 1);
  const matches = query
    ? searchScreens(selectedGroup?.modules ?? on, can, enabled, query, viewerAccess.canViewPage)
    : [];
  const clearSearch = () => {
    setModuleQuery('');
    setCategory('');
    searchRef.current?.focus();
  };
  const categorySegments: readonly SegmentedBarItem[] = groupedOn.slice(0, 6).map((group, idx) => ({
    label: group.category,
    value: group.modules.length,
    tone: idx === 0 ? 'accent' : idx === 1 ? 'good' : idx === 2 ? 'warn' : 'muted',
  }));
  const activeCompanyMeta = company
    ? workspace?.companies.find((c) => c.id === company.id)
    : undefined;
  const hasCompanyHosts = Boolean(workspace?.companies.some((c) => Boolean(c.host)));
  const activeHost = activeCompanyMeta?.host || (hasCompanyHosts ? undefined : workspace?.host);
  const displayName = company?.name ?? name;
  return (
    <ErpPage size="default" icon={HomeIcon} eyebrow={company?.name ? name : undefined} title="Home">
      <div className="flex flex-col gap-5">
        <ErpHomeHero
          displayName={displayName}
          parentWorkspaceName={company?.name ? name : undefined}
          activeHost={activeHost}
          baseDomain={directory.data?.baseDomain}
          isPersonalMode={viewerAccess.isPersonalMode}
          activeAreas={activeAreas}
          roles={roles}
          modulesOnCount={on.length}
          totalScreens={totalScreens}
          pinnedCount={pinnedScreens.length}
          categorySegments={categorySegments}
          onOpenPalette={chrome.openPalette}
          onFocusPinned={() => shortcuts.current?.querySelector('a')?.focus()}
        />

        {viewerAccess.isPersonalMode && (
          <section
            aria-label="Company ERP workspace status"
            className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-border-default bg-surface-100 px-3 py-2"
          >
            <div className="flex min-w-0 items-center gap-2.5">
              <span className="erp-chip size-8" data-erp-hue="indigo">
                <Building2Icon className="size-4" />
              </span>
              <div className="min-w-0">
                <p className={cn(chromeText.sm, 'font-semibold text-ink')}>
                  {savedWorkspaces > 0
                    ? `You belong to ${savedWorkspaces} company ERP ${savedWorkspaces === 1 ? 'workspace' : 'workspaces'}`
                    : pendingInvites > 0
                      ? `You have ${pendingInvites} pending company ${pendingInvites === 1 ? 'invitation' : 'invitations'}`
                      : canCreate
                        ? 'Create a company workspace to get started'
                        : 'Join a company workspace to unlock all ERP modules'}
                </p>
                {bannerOpen && (
                  <p className={cn(chromeText.xs, 'text-ink3')}>
                    {savedWorkspaces > 0
                      ? 'Switch to a company workspace'
                      : pendingInvites > 0
                        ? 'Accept an invitation'
                        : canCreate
                          ? 'Create a company workspace'
                          : 'Ask a workspace owner for an invitation'}{' '}
                    to access Sales, Finance, Inventory, HR, and Automations ({companyLocked.length}{' '}
                    business {companyLocked.length === 1 ? 'module' : 'modules'}).
                  </p>
                )}
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <ButtonLink to={ERP_PATHS.workspaces} variant="primary">
                {savedWorkspaces > 0
                  ? 'Switch workspace'
                  : pendingInvites > 0
                    ? 'Review invitations'
                    : canCreate
                      ? 'Create company workspace'
                      : 'Workspaces'}
              </ButtonLink>
              {directory.data?.canLaunchPlatformAdmin && (
                <Btn
                  variant="quiet"
                  icon={<ServerCogIcon className="size-3.5" />}
                  onClick={() => navigateToAppUrl(platformAdminUrl())}
                >
                  Platform Admin
                </Btn>
              )}
              <button
                tabIndex={0}
                type="button"
                onClick={toggleBanner}
                aria-expanded={bannerOpen}
                aria-label={bannerOpen ? 'Collapse workspace details' : 'Expand workspace details'}
                className={cn(
                  focusRing,
                  'grid size-7 place-items-center rounded-md text-ink3 hover:bg-surface-200 hover:text-ink pointer-coarse:size-11',
                )}
              >
                <ChevronDownIcon
                  aria-hidden="true"
                  className={cn(
                    'size-3.5 transition-transform motion-reduce:transition-none',
                    !bannerOpen && '-rotate-90',
                  )}
                />
              </button>
            </div>
          </section>
        )}

        {viewerAccess.isPersonalMode && (
          <WorkspaceOnboardingCards
            response={directory.data}
            onOpen={(selection) => directory.open(selection)}
            onCreated={(selection) => {
              directory.open(selection);
              void navigate(ERP_PATHS.gettingStarted);
            }}
            showEmptyState={false}
          />
        )}

        <ErpHomeStart />

        {(pinnedScreens.length > 0 || recentScreens.length > 0) && (
          <div ref={shortcuts} className="flex flex-col gap-2">
            <ErpHomeScreenChips title="Pinned" icon={PinIcon} screens={pinnedScreens} />
            <ErpHomeScreenChips title="Continue" icon={ClockIcon} screens={recentScreens} />
          </div>
        )}

        {!viewerAccess.isPersonalMode && (
          <ErrorBoundary label="erp-home-business-pulse" fallback={null}>
            <Suspense
              fallback={
                can('reports:view') ? (
                  <Skeleton className="h-28 w-full" ariaLabel="Loading today’s figures" />
                ) : null
              }
            >
              <ErpHomeBusinessPulse accessibleModules={accessible} />
            </Suspense>
          </ErrorBoundary>
        )}

        {on.length > 0 && (
          <div role="search" className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-0 flex-[1_1_16rem] sm:max-w-md">
              <SearchIcon
                aria-hidden="true"
                className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-ink3"
              />
              <TextInput
                ref={searchRef}
                id="erp-module-search"
                name="module-search"
                type="search"
                aria-label="Find a module or screen"
                placeholder="Find a module or screen"
                className="border-border-control bg-field pl-8 hover:border-border-control-hover"
                value={moduleQuery}
                onChange={(event) => setModuleQuery(event.target.value)}
                onKeyDown={(event) => {
                  if (event.nativeEvent.isComposing) return;
                  if (event.key === 'Escape') {
                    event.preventDefault();
                    clearSearch();
                  }
                  if (event.key === 'Enter' && matches.length > 0) {
                    event.preventDefault();
                    resultsRef.current?.querySelector('a')?.click();
                  }
                }}
              />
            </div>
            {groupedOn.length > 1 && (
              <div className="relative inline-flex max-w-full items-center">
                <Select
                  id="erp-module-category"
                  name="module-category"
                  aria-label="Module category"
                  className="w-auto max-w-full appearance-none bg-none pe-8"
                  value={selectedGroup?.category ?? ''}
                  onChange={(event) => setCategory(event.target.value)}
                  options={[
                    { label: 'All categories', value: '' },
                    ...groupedOn.map(({ category }) => ({ label: category, value: category })),
                  ]}
                />
                <ChevronDownIcon
                  aria-hidden="true"
                  className="pointer-events-none absolute end-2.5 size-3.5 text-ink3"
                />
              </div>
            )}
            {(query || selectedGroup) && (
              <Btn variant="quiet" icon={<XIcon className="size-3.5" />} onClick={clearSearch}>
                Clear
              </Btn>
            )}
            <div
              role="group"
              aria-label="Module card density"
              className="ms-auto inline-flex items-center gap-0.5 rounded-lg border border-border-default bg-surface-75 p-0.5"
            >
              <button
                tabIndex={0}
                type="button"
                aria-pressed={moduleView === 'compact'}
                onClick={() => setHomeView('compact')}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'inline-flex h-7 items-center gap-1 rounded-md px-2 font-medium transition-colors pointer-coarse:h-11',
                  moduleView === 'compact'
                    ? 'bg-surface-100 text-ink shadow-xs'
                    : 'text-ink3 hover:text-ink',
                )}
              >
                <ListIcon aria-hidden="true" className="size-3.5" />
                <span>Compact</span>
              </button>
              <button
                tabIndex={0}
                type="button"
                aria-pressed={moduleView === 'cards'}
                onClick={() => setHomeView('cards')}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'inline-flex h-7 items-center gap-1 rounded-md px-2 font-medium transition-colors pointer-coarse:h-11',
                  moduleView === 'cards'
                    ? 'bg-surface-100 text-ink shadow-xs'
                    : 'text-ink3 hover:text-ink',
                )}
              >
                <LayoutGridIcon aria-hidden="true" className="size-3.5" />
                <span>Cards</span>
              </button>
            </div>
          </div>
        )}
        {query && (
          <section aria-label="Matching screens">
            <p className={cn(chromeText.sm, 'mb-2 text-ink3')} role="status">
              {matches.length
                ? `${formatCount(matches.length)} ${matches.length === 1 ? 'match' : 'matches'}`
                : 'No modules or screens match.'}
            </p>
            <ul
              ref={resultsRef}
              className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,15rem),1fr))] gap-2"
            >
              {matches.map(({ href, to, label, module, hue }) => (
                <li
                  key={to}
                  data-erp-hue={hue}
                  className="erp-card group flex min-w-0 items-center gap-1 border pe-1.5"
                >
                  <ErpScreenLink
                    href={href}
                    className={cn(
                      focusRing,
                      'flex h-full min-w-0 flex-1 items-center gap-2.5 rounded-[var(--erp-card-radius)] px-3 py-2.5',
                    )}
                  >
                    <span
                      aria-hidden="true"
                      className="erp-chip size-8 transition-[border-color,color,background-color] duration-150 group-hover:border-[var(--eh-line)] group-hover:bg-[var(--eh-soft)] group-hover:text-[var(--eh-ink)]"
                    >
                      <module.icon className="size-4" strokeWidth={1.6} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span
                        className={cn(
                          chromeText.sm,
                          'block truncate font-medium tracking-[-0.01em] text-ink',
                        )}
                      >
                        {label}
                      </span>
                      {label !== module.title && (
                        <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                          {module.title}
                        </span>
                      )}
                    </span>
                    <ArrowRightIcon
                      aria-hidden="true"
                      className="size-3.5 shrink-0 text-ink3 opacity-60 transition-[opacity,transform,color] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] group-hover:translate-x-0.5 group-hover:text-[var(--eh-ink)] group-hover:opacity-100 motion-reduce:transition-none rtl:-scale-x-100 rtl:group-hover:-translate-x-0.5"
                    />
                  </ErpScreenLink>
                  <button
                    tabIndex={0}
                    type="button"
                    aria-label={`Pin ${label} to the sidebar`}
                    aria-pressed={pinnedPaths.has(to)}
                    title={pinnedPaths.has(to) ? 'Unpin from the sidebar' : 'Pin to the sidebar'}
                    className={cn(
                      focusRing,
                      'grid size-8 shrink-0 place-items-center rounded text-ink3 hover:bg-surface-200 aria-pressed:text-accent-text pointer-coarse:size-11',
                    )}
                    onClick={() =>
                      updateErpPrefs((p) =>
                        withPinToggled(p, scopeKey, { path: to, label, moduleId: module.id }),
                      )
                    }
                  >
                    {pinnedPaths.has(to) ? (
                      <PinOffIcon className="size-4" aria-hidden="true" />
                    ) : (
                      <PinIcon className="size-4" aria-hidden="true" />
                    )}
                  </button>
                </li>
              ))}
            </ul>
          </section>
        )}
        {!query && (
          <div
            className={
              compactCategoryGrid
                ? 'grid grid-cols-1 gap-4 border-t border-border-muted pt-4 md:grid-cols-2 lg:grid-cols-3'
                : 'flex flex-col gap-5'
            }
          >
            {(selectedGroup ? [selectedGroup] : groupedOn).map((group) => (
              <section
                key={group.category}
                data-erp-hue={hueForCategory(group.category)}
                aria-labelledby={`erp-cat-${group.category}`}
                className={cn(
                  'flex flex-col gap-2.5',
                  !compactCategoryGrid && 'border-t border-border-muted pt-5',
                )}
              >
                <h2
                  id={`erp-cat-${group.category}`}
                  className="heading-meta flex items-center gap-2 text-foreground-light"
                >
                  <span>{group.category}</span>
                  <span className="rounded-full border border-border-muted bg-surface-75/80 px-1.5 py-px font-mono text-[12px] leading-4 font-normal text-foreground-lighter normal-case tabular-nums">
                    {group.modules.length}
                  </span>
                </h2>
                <div
                  className={
                    compactCategoryGrid
                      ? 'grid grid-cols-1 gap-2.5'
                      : moduleView === 'compact'
                        ? 'grid grid-cols-[repeat(auto-fill,minmax(min(100%,13.5rem),1fr))] gap-2.5'
                        : 'grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] gap-3.5'
                  }
                >
                  {group.modules.map((module) => (
                    <ErpHomeModuleCard
                      key={module.id}
                      module={module}
                      href={openable.get(module.id)?.href}
                      screens={openable.get(module.id)?.count ?? 1}
                      compact={moduleView === 'compact'}
                    />
                  ))}
                </div>
              </section>
            ))}
          </div>
        )}
        {!query && !selectedGroup && off.length > 0 && (
          <details className="erp-home-off group/off">
            <summary
              className={cn(
                chromeText.sm,
                focusRing,
                'cursor-pointer rounded-[calc(var(--radius)-2px)] py-1 font-medium text-ink2 hover:text-ink',
              )}
            >
              Not enabled in this workspace ({off.length})
            </summary>
            <p className={cn(chromeText.xs, 'mt-1 mb-3 text-ink3')}>
              {settingsPath ? (
                <>
                  A workspace owner can turn these on in{' '}
                  <Link
                    to={settingsPath}
                    className={cn(focusRing, 'text-ink underline underline-offset-2')}
                  >
                    Settings → Apps
                  </Link>
                  .
                </>
              ) : (
                'A workspace owner can turn these on in the workspace settings.'
              )}
            </p>
            <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,15rem),1fr))] gap-2">
              {off.map((module) => (
                <div key={module.id} data-erp-hue={hueForCategory(module.category)}>
                  <ErpHomeModuleCard module={module} href={undefined} screens={0} />
                </div>
              ))}
            </div>
          </details>
        )}
      </div>
    </ErpPage>
  );
}
