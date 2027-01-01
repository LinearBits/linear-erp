import { useMemo, useRef, useState, type FormEvent, type MouseEvent } from 'react';
import { Link, Navigate, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { Building2Icon, SearchIcon } from 'lucide-react';
import { hueForCategory } from '@linearbits/sdk';
import { chromeText, cn, focusRing, InnerSideBarTitle, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import {
  ErpConfigurationContext,
  SettingsNavigationContext,
  type ConfigurationApp,
} from '@erp/hooks/useErpConfiguration';
import { useErpBootstrap, useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { applicationConfiguration } from './applicationConfiguration';
import { ERP_MENU } from './moduleMenu';
import { savedScreenAvailable } from './screens';

const ROOT = erpModulePath('settings');
const ALL = erpModulePath('settings', 'all');

interface Destination {
  readonly href: string;
  readonly title: string;
  readonly app?: ConfigurationApp | undefined;
}

interface DestinationGroup {
  readonly title: string;
  readonly destinations: readonly Destination[];
}

function activeDestination(groups: readonly DestinationGroup[], pathname: string): string {
  const current = pathname.replace(/\/$/, '');
  const destinations = groups.flatMap((group) => group.destinations);
  return (
    destinations.find(({ href }) => href === current)?.href ??
    destinations.find(({ app }) => app?.settings.some((item) => item.href === current))?.href ??
    ''
  );
}

function SettingsSearch({ onSearch }: { readonly onSearch: (query: string) => void }) {
  const [query, setQuery] = useState('');
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    onSearch(query.trim());
  };
  return (
    <form onSubmit={submit} className="relative min-w-0">
      <input
        type="search"
        aria-label="Search all settings"
        placeholder="Search settings"
        className={cn(
          INPUT_CLS,
          'w-full min-w-0 border-border-control bg-field pe-8 hover:border-border-control-hover',
        )}
        value={query}
        onChange={(event) => setQuery(event.target.value)}
      />
      <button
        tabIndex={0}
        type="submit"
        aria-label="Find settings"
        className={cn(
          focusRing,
          'absolute inset-y-0 end-0 grid w-8 place-items-center text-ink3 hover:text-ink',
        )}
      >
        <SearchIcon aria-hidden="true" className="size-3.5" />
      </button>
    </form>
  );
}

export function SettingsWorkspace() {
  const company = useErpCompany();
  const { data } = useErpBootstrap();
  const can = useErpCan();
  const viewer = useErpViewerAccess();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const confirmedLink = useRef<HTMLAnchorElement | null>(null);
  const navigation = useMemo(() => {
    const guards = new Set<(leave: () => void) => void>();
    return {
      register(guard: (leave: () => void) => void) {
        guards.add(guard);
        return () => {
          guards.delete(guard);
        };
      },
      navigate(leave: () => void) {
        [...guards].reduceRight<() => void>((next, guard) => () => guard(next), leave)();
      },
      hasDraft: () => guards.size > 0,
    };
  }, []);
  const configuration = useMemo(
    () => applicationConfiguration(ERP_MENU, { ...viewer, can, enabled: data?.enabledModules }),
    [viewer, can, data?.enabledModules],
  );
  const settingsModule = ERP_MENU.find((module) => module.id === 'settings');
  const destinations = (links: readonly (readonly [string, string])[]): Destination[] =>
    links.flatMap(([path, title]) => {
      const href = erpModulePath('settings', path);
      return settingsModule &&
        savedScreenAvailable(settingsModule, href, can, data?.enabledModules, viewer.canViewPage)
        ? [{ href, title }]
        : [];
    });
  const canViewWorkspaceSettings = can('settings:view');
  const groups: DestinationGroup[] = [
    {
      title: 'Workspace',
      destinations: destinations([
        ['', 'General settings'],
        ['all', 'All settings'],
        ...(canViewWorkspaceSettings ? ([['companies', 'Companies']] as const) : []),
        ['getting-started', 'Getting started'],
        ['apps', 'Apps'],
        ['app', 'App configuration'],
      ]),
    },
    {
      title: 'By app',
      destinations: canViewWorkspaceSettings
        ? configuration.apps.map((app) => ({ ...app, app }))
        : [],
    },
    {
      title: 'Personal',
      destinations: destinations([
        ['preferences', 'Preferences'],
        ['profile', 'My profile'],
      ]),
    },
    {
      title: 'Advanced',
      destinations: destinations([
        ['company-settings', 'Company settings records'],
        ['user-preferences', 'User preference records'],
      ]),
    },
  ];
  if (data !== undefined && !canViewWorkspaceSettings && pathname.replace(/\/$/, '') === ROOT) {
    return <Navigate to={erpModulePath('settings', 'preferences')} replace />;
  }
  const active = activeDestination(groups, pathname);
  const open = (href: string) => navigation.navigate(() => void navigate(href));
  const follow = (event: MouseEvent<HTMLAnchorElement>, href: string) => {
    if (event.button !== 0 || event.ctrlKey || event.shiftKey || event.altKey || event.metaKey)
      return;
    event.preventDefault();
    open(href);
  };
  const followContentLink = (event: MouseEvent<HTMLDivElement>) => {
    if (
      !navigation.hasDraft() ||
      event.defaultPrevented ||
      event.button !== 0 ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey ||
      event.metaKey
    )
      return;
    const link =
      event.target instanceof Element ? event.target.closest<HTMLAnchorElement>('a[href]') : null;
    if (
      !link ||
      link === confirmedLink.current ||
      !event.currentTarget.contains(link) ||
      (link.target && link.target !== '_self') ||
      link.hasAttribute('download') ||
      link.origin !== window.location.origin ||
      link.getAttribute('href')?.startsWith('#') ||
      (link.pathname === window.location.pathname && link.search === window.location.search)
    )
      return;

    event.preventDefault();
    event.stopPropagation();
    navigation.navigate(() => {
      if (!link.isConnected) return;
      confirmedLink.current = link;
      try {
        link.click();
      } finally {
        confirmedLink.current = null;
      }
    });
  };

  return (
    <ErpConfigurationContext.Provider value={configuration}>
      <SettingsNavigationContext.Provider value={navigation}>
        <div className="@container/settings flex min-h-0 min-w-0 flex-1 bg-studio">
          <div className="flex min-h-0 min-w-0 flex-1 flex-col @min-[58rem]/settings:flex-row">
            <aside
              data-erp-hue={settingsModule && hueForCategory(settingsModule.category)}
              className="shrink-0 border-border-default bg-dash-sidebar @min-[58rem]/settings:w-56 @min-[58rem]/settings:overflow-y-auto @min-[58rem]/settings:border-e"
            >
              <div className="flex flex-wrap items-center gap-2 border-b border-border-default px-3 py-2 @min-[58rem]/settings:flex-col @min-[58rem]/settings:items-stretch @min-[58rem]/settings:gap-2.5 @min-[58rem]/settings:py-3">
                {company?.name && (
                  <p
                    className={cn(
                      chromeText.xs,
                      'flex w-full min-w-0 items-center gap-1.5 font-medium text-ink2',
                    )}
                  >
                    <Building2Icon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
                    <span className="truncate" title={company.name}>
                      {company.name}
                    </span>
                  </p>
                )}
                <label className="min-w-0 flex-1 @min-[58rem]/settings:hidden">
                  <span className="sr-only">Settings section</span>
                  <select
                    className={cn(
                      INPUT_CLS,
                      'erp-select w-full border-border-control bg-field hover:border-border-control-hover',
                    )}
                    value={active}
                    onChange={(event) => open(event.target.value)}
                  >
                    {!active && (
                      <option value="" disabled>
                        Settings section
                      </option>
                    )}
                    {groups
                      .filter((group) => group.destinations.length)
                      .map((group) => (
                        <optgroup key={group.title} label={group.title}>
                          {group.destinations.map(({ href, title }) => (
                            <option key={href} value={href}>
                              {title}
                            </option>
                          ))}
                        </optgroup>
                      ))}
                  </select>
                </label>
                {canViewWorkspaceSettings && active !== ROOT && active !== ALL && (
                  <SettingsSearch
                    key={pathname}
                    onSearch={(query) =>
                      open(query ? `${ALL}?${new URLSearchParams({ q: query })}` : ALL)
                    }
                  />
                )}
              </div>
              <nav
                aria-label="Settings sections"
                className="hidden space-y-3.5 px-2 py-3 @min-[58rem]/settings:block"
              >
                {groups
                  .filter((group) => group.destinations.length)
                  .map((group) => (
                    <div key={group.title}>
                      <InnerSideBarTitle className="px-2 pb-1">{group.title}</InnerSideBarTitle>
                      <ul className="space-y-0.5">
                        {group.destinations.map(({ app, href, title }) => {
                          const isActive = active === href;
                          return (
                            <li key={href}>
                              <Link
                                to={href}
                                onClick={(event) => follow(event, href)}
                                aria-current={isActive ? 'page' : undefined}
                                className={cn(
                                  chromeText.sm,
                                  focusRing,
                                  'relative flex min-h-7 items-center gap-2 rounded-[var(--radius)] px-2 py-1 text-foreground-light transition-colors hover:bg-surface-200 hover:text-foreground pointer-coarse:min-h-11',
                                  isActive && 'bg-surface-200 font-medium text-foreground',
                                )}
                              >
                                {isActive ? (
                                  <span
                                    aria-hidden="true"
                                    className="absolute inset-y-1 start-0 w-0.5 rounded-full bg-accent"
                                  />
                                ) : null}
                                {app && (
                                  <app.icon aria-hidden="true" className="size-3.5 shrink-0" />
                                )}
                                <span className="truncate" title={title}>
                                  {title}
                                </span>
                              </Link>
                            </li>
                          );
                        })}
                      </ul>
                    </div>
                  ))}
              </nav>
            </aside>
            <div
              className="flex min-h-0 min-w-0 flex-1 flex-col bg-studio"
              onClickCapture={followContentLink}
            >
              <Outlet />
            </div>
          </div>
        </div>
      </SettingsNavigationContext.Provider>
    </ErpConfigurationContext.Provider>
  );
}
