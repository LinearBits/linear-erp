import { lazy, Suspense, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  ArrowRight,
  ArrowUpRight,
  Building2,
  ChevronDown,
  Clock,
  Command,
  Home,
  LayoutGrid,
  List,
  Pin,
  Search,
  ServerCog,
  X,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  focusRing,
  SegmentedBarSvg,
  TextInput,
  type SegmentedBarItem,
} from '@linearbits/sdk/ui';
import { platformAdminUrl } from '@/lib/adminUrl';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { shortcutHint } from '@/lib/utils/keyboard';
import { ErrorBoundary } from '@/shell/ErrorBoundary';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import {
  hueForCategory,
  hueForName,
  initialsOf,
  isPersonalReady,
  type PlatformModule,
} from '@linearbits/sdk';
import { humanize } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { ButtonLink } from '@erp/components/ButtonLink';
import { useWorkspaceCreation } from './erpRuntime';
import { ErpPage } from '@erp/components/ErpPage';
import { erpPrefsScopeKey, useErpPrefs, type ErpScreenRef } from '@erp/hooks/useErpPrefs';
import {
  useErpBootstrap,
  useErpCan,
  useErpCompany,
  useErpRole,
  useErpSession,
} from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpCurrentWorkspace, useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { useErpChrome } from './erpChrome';
import { filterModulesForProductMode } from '@/lib/navigation/productMode';
import { ERP_MODULES, groupErpModules, isErpModuleEnabled } from './moduleRegistry';
import { ErpHomeModuleCard, ErpHomeScreenChips } from './ErpHomeParts';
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
export function activeAreasLabel(modules: readonly PlatformModule[]): string {
  const areas = groupErpModules(modules).map((group) => group.category);
  if (areas.length <= 1) return areas.join('');
  return `${areas.slice(0, -1).join(', ')} & ${areas[areas.length - 1]}`;
}

function greeting(now: Date): string {
  const hour = now.getHours();
  if (hour < 5) return 'Working late';
  if (hour < 12) return 'Good morning';
  if (hour < 18) return 'Good afternoon';
  return 'Good evening';
}

const ERP_HOME_VIEW_KEY = 'lb:erp-home-view';
const ERP_HOME_BANNER_KEY = 'lb:erp-home-personal-banner';

function readHomeView(): 'compact' | 'cards' {
  try {
    return typeof window !== 'undefined' &&
      window.localStorage.getItem(ERP_HOME_VIEW_KEY) === 'cards'
      ? 'cards'
      : 'compact';
  } catch {
    return 'compact';
  }
}

function readHomeBannerOpen(): boolean {
  try {
    return (
      typeof window === 'undefined' || window.localStorage.getItem(ERP_HOME_BANNER_KEY) !== '0'
    );
  } catch {
    return true;
  }
}

/** Where a workspace owner turns modules on, once the settings module provides it. */
function moduleSettingsPath(): string | null {
  const settings = ERP_MODULES.find((m) => m.id === 'settings');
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
  const [moduleView, setModuleView] = useState<'compact' | 'cards'>(readHomeView);
  const [bannerOpen, setBannerOpen] = useState<boolean>(readHomeBannerOpen);
  const setHomeView = (next: 'compact' | 'cards') => {
    setModuleView(next);
    try {
      window.localStorage.setItem(ERP_HOME_VIEW_KEY, next);
    } catch {
      // Ignore storage errors
    }
  };
  const toggleBanner = () => {
    const next = !bannerOpen;
    setBannerOpen(next);
    try {
      window.localStorage.setItem(ERP_HOME_BANNER_KEY, next ? '1' : '0');
    } catch {
      // Ignore storage errors
    }
  };
  const prefs = useErpPrefs();
  const chrome = useErpChrome();
  const tenantId = session.status === 'ready' ? session.selection.tenantId : null;
  const scopeKey = erpPrefsScopeKey(tenantId);
  const workspace = useErpCurrentWorkspace();
  const role = useErpRole() ?? workspace?.role;
  const enabled = bootstrap.data?.enabledModules;
  const erpModules = filterModulesForProductMode(ERP_MODULES, 'erp');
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
    ? erpModules.filter((m) => !isPersonalReady(m))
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
  const now = new Date();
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
  const matches = query ? searchScreens(on, can, enabled, query, viewerAccess.canViewPage) : [];
  const groupedOn = groupErpModules(on);
  const categorySegments: readonly SegmentedBarItem[] = groupedOn.slice(0, 6).map((group, idx) => ({
    label: group.category,
    value: group.modules.length,
    tone: idx === 0 ? 'accent' : idx === 1 ? 'good' : idx === 2 ? 'warn' : 'muted',
  }));
  return (
    <ErpPage icon={Home} eyebrow={name} title="Home">
      <div className="flex flex-col gap-3">
        <section data-erp-hue={hueForName(name)} className="erp-hero" aria-label="Workspace">
          <div className="erp-hero__identity">
            <span aria-hidden="true" className="erp-chip erp-chip--solid size-11 text-lg font-bold">
              {viewerAccess.isPersonalMode ? <Building2 className="size-5" /> : initialsOf(name)}
            </span>
            <div className="min-w-0 wrap-anywhere">
              <p className={cn(chromeText.xs, 'font-medium text-ink3')}>
                {greeting(now)} ·{' '}
                {now.toLocaleDateString(undefined, {
                  weekday: 'long',
                  month: 'long',
                  day: 'numeric',
                })}
              </p>
              <h2 className="heading-title erp-hero__title text-ink">{name}</h2>
              <p className={cn(chromeText.xs, 'mt-0.5 text-ink2')}>
                {viewerAccess.isPersonalMode
                  ? `Workspace setup${activeAreas ? ` · ${activeAreas} active` : ''}`
                  : `${humanize(role ?? '')}${company ? ` · ${company.name}` : ''}`}
              </p>
            </div>
          </div>
          <div className="erp-hero__actions">
            <Link
              to={ERP_PATHS.apps}
              className={cn(
                chromeText.sm,
                focusRing,
                'inline-flex min-h-9 items-center gap-1.5 rounded-[var(--erp-tile-radius)] border border-border-control bg-surface-100 px-2.5 font-semibold text-ink transition-colors hover:border-border-control-hover hover:bg-surface-200',
              )}
            >
              <LayoutGrid aria-hidden="true" className="size-3.5 shrink-0" />
              All apps
            </Link>
            <button
              type="button"
              onClick={chrome.openPalette}
              aria-keyshortcuts="Meta+K Control+K"
              className={cn(
                chromeText.sm,
                focusRing,
                'inline-flex min-h-9 items-center gap-1.5 rounded-[var(--erp-tile-radius)] border border-border-brand bg-primary-solid px-2.5 font-medium text-primary-solid-foreground transition-colors hover:bg-primary-solid-hover',
              )}
            >
              <Command aria-hidden="true" className="size-3.5 shrink-0" />
              Jump to…
              <kbd aria-hidden="true" className="erp-kbd ms-auto">
                {shortcutHint('K')}
              </kbd>
            </button>
          </div>
        </section>
        <div role="group" aria-label="Workspace totals" className="erp-overview">
          <Link to={ERP_PATHS.apps} className={focusRing}>
            <span>
              Modules on <ArrowUpRight aria-hidden="true" />
            </span>
            <strong>{formatCount(on.length)}</strong>
            {categorySegments.length > 1 && (
              <SegmentedBarSvg
                segments={categorySegments}
                width={156}
                height={4}
                title="Enabled modules by suite group"
              />
            )}
          </Link>
          <button type="button" className={focusRing} onClick={chrome.openPalette}>
            <span>
              Screens <Search aria-hidden="true" />
            </span>
            <strong>{formatCount(totalScreens)}</strong>
          </button>
          <button
            type="button"
            className={focusRing}
            disabled={pinnedScreens.length === 0}
            onClick={() => shortcuts.current?.querySelector('a')?.focus()}
          >
            <span>
              Pinned <Pin aria-hidden="true" />
            </span>
            <strong>{formatCount(pinnedScreens.length)}</strong>
          </button>
        </div>

        {viewerAccess.isPersonalMode && (
          <section
            aria-label="Company ERP workspace status"
            className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-border-default bg-surface-100 px-3 py-2"
          >
            <div className="flex min-w-0 items-center gap-2.5">
              <span className="erp-chip size-8" data-erp-hue="indigo">
                <Building2 className="size-4" />
              </span>
              <div className="min-w-0">
                <p className={cn(chromeText.sm, 'font-semibold text-ink')}>
                  {savedWorkspaces > 0
                    ? `You belong to ${savedWorkspaces} company ERP ${savedWorkspaces === 1 ? 'workspace' : 'workspaces'}`
                    : pendingInvites > 0
                      ? `You have ${pendingInvites} pending company ${pendingInvites === 1 ? 'invitation' : 'invitations'}`
                      : canCreate
                        ? 'Create a company workspace to get started'
                        : 'Join a company workspace to unlock all ERP suites'}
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
                    business suites).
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
                  icon={<ServerCog className="size-3.5" />}
                  onClick={() => navigateToAppUrl(platformAdminUrl())}
                >
                  Platform Admin
                </Btn>
              )}
              <button
                type="button"
                onClick={toggleBanner}
                aria-expanded={bannerOpen}
                aria-label={bannerOpen ? 'Collapse workspace details' : 'Expand workspace details'}
                className={cn(
                  focusRing,
                  'grid size-7 place-items-center rounded-md text-ink3 hover:bg-surface-200 hover:text-ink pointer-coarse:size-11',
                )}
              >
                <ChevronDown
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

        {(pinnedScreens.length > 0 || recentScreens.length > 0) && (
          <div ref={shortcuts} className="flex flex-col gap-2">
            <ErpHomeScreenChips title="Pinned" icon={Pin} screens={pinnedScreens} />
            <ErpHomeScreenChips title="Continue" icon={Clock} screens={recentScreens} />
          </div>
        )}

        {!viewerAccess.isPersonalMode && (
          <ErrorBoundary label="erp-home-business-pulse" fallback={null}>
            <Suspense fallback={null}>
              <ErpHomeBusinessPulse accessibleModules={accessible} />
            </Suspense>
          </ErrorBoundary>
        )}

        {on.length > 0 && (
          <div role="search" className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-0 flex-[1_1_16rem] sm:max-w-md">
              <Search
                aria-hidden="true"
                className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-ink3"
              />
              <TextInput
                id="erp-module-search"
                name="module-search"
                type="search"
                aria-label="Find a module or screen"
                placeholder="Find a module or screen"
                className="border-border-control bg-field pl-8 hover:border-border-control-hover"
                value={moduleQuery}
                onChange={(event) => setModuleQuery(event.target.value)}
              />
            </div>
            {query && (
              <Btn
                variant="quiet"
                icon={<X className="size-3.5" />}
                onClick={() => setModuleQuery('')}
              >
                Clear
              </Btn>
            )}
            <div
              role="group"
              aria-label="Module card density"
              className="ms-auto inline-flex items-center gap-0.5 rounded-lg border border-border-default bg-surface-75 p-0.5"
            >
              <button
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
                <List aria-hidden="true" className="size-3.5" />
                <span>Compact</span>
              </button>
              <button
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
                <LayoutGrid aria-hidden="true" className="size-3.5" />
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
            <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,15rem),1fr))] gap-2">
              {matches.map(({ href, to, label, module, hue }) => (
                <li key={to} data-erp-hue={hue}>
                  <ErpScreenLink
                    href={href}
                    className="erp-card flex h-full min-w-0 items-center gap-2.5 border border-border-default bg-surface-100 px-3 py-2.5 transition-colors hover:border-border-control-hover"
                  >
                    <span aria-hidden="true" className="erp-chip size-8">
                      <module.icon className="size-4" />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>
                        {label}
                      </span>
                      {label !== module.title && (
                        <span className={cn(chromeText.xs, 'text-ink3')}>{module.title}</span>
                      )}
                    </span>
                    <ArrowRight
                      aria-hidden="true"
                      className="size-4 shrink-0 text-ink3 rtl:-scale-x-100"
                    />
                  </ErpScreenLink>
                </li>
              ))}
            </ul>
          </section>
        )}
        {!query &&
          groupedOn.map((group) => (
            <section
              key={group.category}
              data-erp-hue={hueForCategory(group.category)}
              aria-labelledby={`erp-cat-${group.category}`}
              className="erp-band p-2.5"
            >
              <h2
                id={`erp-cat-${group.category}`}
                className="heading-meta mb-1.5 flex items-center gap-1.5 text-[var(--eh-ink)]"
              >
                <span aria-hidden="true" className="erp-rail__cat-dot size-2 rounded-full" />
                {group.category}
                <span className="font-normal text-ink3 normal-case">
                  · {group.modules.length} {group.modules.length === 1 ? 'module' : 'modules'}
                </span>
              </h2>
              <div
                className={
                  moduleView === 'compact'
                    ? 'grid grid-cols-[repeat(auto-fill,minmax(min(100%,12.5rem),1fr))] gap-1.5'
                    : 'grid grid-cols-[repeat(auto-fill,minmax(min(100%,15rem),1fr))] gap-2'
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
        {!query && off.length > 0 && (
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
