/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { BookOpenIcon, BriefcaseBusinessIcon, CoinsIcon, ScanTextIcon } from 'lucide-react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { parseErpPrefs, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { LauncherApp, LauncherViewer } from './launcherApps';

const mocks = vi.hoisted(() => ({
  navigateToAppUrl: vi.fn(),
  apps: [] as LauncherApp[],
  isGuest: false,
}));

vi.mock('@/lib/navigation/appRoute', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/navigation/appRoute')>();
  return { ...actual, navigateToAppUrl: (url: string) => mocks.navigateToAppUrl(url) };
});

vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({ isGuest: mocks.isGuest }),
}));

vi.mock('./launcherApps', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./launcherApps')>();
  return { ...actual, useLauncherApps: () => mocks.apps };
});

const { AppLauncherGrid } = await import('./AppLauncher');
const { AppLauncherMenu } = await import('./AppLauncherMenu');
const { ERP_ALL_MODULES } = await import('./moduleRegistry');
const {
  currentLauncherAppId,
  groupLauncherApps,
  launcherApps,
  lockedLauncherApps,
  pickLauncherApps,
  searchLauncherApps,
} = await import('./launcherApps');

const PRACTICE: LauncherApp = {
  id: 'learn-practice',
  title: 'Practice',
  category: 'Learning',
  icon: BookOpenIcon,
  hue: 'violet',
  href: '/learn/plans',
  roots: ['/erp/learn-practice', '/learn/plans'],
  exact: ['/learn/plans', '/learn'],
  screens: [],
};
const JOBS: LauncherApp = {
  id: 'career-jobs',
  title: 'Jobs',
  category: 'Career',
  icon: BriefcaseBusinessIcon,
  hue: 'sky',
  href: '/jobs',
  roots: ['/erp/career-jobs', '/jobs'],
  exact: ['/jobs'],
  screens: [],
};
const RESUME: LauncherApp = {
  id: 'resume-parser',
  title: 'Résumé Parser',
  category: 'Career',
  icon: ScanTextIcon,
  hue: 'sky',
  href: '/erp/resume-parser',
  roots: ['/erp/resume-parser'],
  exact: ['/erp/resume-parser'],
  screens: [],
};
const FINANCE: LauncherApp = {
  id: 'finance',
  title: 'Finance',
  description: 'Ledgers, invoices and payments',
  category: 'Finance',
  icon: CoinsIcon,
  hue: 'emerald',
  href: '/erp/finance',
  roots: ['/erp/finance'],
  exact: ['/erp/finance'],
  screens: [{ label: 'Purchase bills', href: '/erp/finance/bills' }],
};
const APPS: LauncherApp[] = [PRACTICE, JOBS, RESUME, FINANCE];

function module(id: string, category: string, extra: Partial<PlatformModule> = {}): PlatformModule {
  return { id, title: id, category, icon: CoinsIcon, ...extra } as PlatformModule;
}

const viewer: LauncherViewer = {
  can: () => true,
  enabled: undefined,
  canViewModule: () => true,
  canViewPage: () => true,
  isGuest: false,
};

function storedPrefs() {
  return parseErpPrefs(window.localStorage.getItem('erp.prefs.v1'));
}

function tabStops(): string[] {
  return screen
    .getAllByRole('link')
    .filter((link) => link.tabIndex === 0 && link.hasAttribute('data-launcher-tile'))
    .map((link) => link.textContent ?? '');
}

beforeEach(() => {
  mocks.apps = APPS;
  mocks.isGuest = false;
  window.history.replaceState(null, '', '/learn');
  updateErpPrefs((prefs) => ({ ...prefs, pinnedApps: [], recentApps: [] }));
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('launcherApps', () => {
  it('lists the modules the viewer can open, at the URL each one opens', () => {
    const apps = launcherApps(
      [
        module('finance', 'Finance'),
        module('jobs', 'Career', { basePath: '/jobs' }),
        module('hidden', 'Sales'),
      ],
      { ...viewer, canViewModule: (m) => m.id !== 'hidden' },
    );
    expect(apps.map((app) => [app.id, app.href])).toEqual([
      ['finance', '/erp/finance'],
      ['jobs', '/jobs'],
    ]);
    expect(apps[1]?.roots).toEqual(['/erp/jobs', '/jobs']);
  });

  it('claims a page of a shared tree only at its exact URL', () => {
    const [practice] = launcherApps(
      [
        module('practice', 'Learning', {
          pages: [
            { path: '', title: 'Plans', href: '/learn/plans' },
            { path: 'home', title: 'Home', href: '/learn' },
            { path: 'map', title: 'Map', href: '/learn/map' },
          ],
        } as Partial<PlatformModule>),
      ],
      viewer,
    );
    expect(practice?.href).toBe('/learn/plans');
    expect(practice?.exact).toEqual(['/learn/plans', '/learn']);
    expect(practice?.roots).toEqual(['/erp/practice', '/learn/plans', '/learn/map']);
    expect(practice?.screens.map((s) => s.label)).toEqual(['Home', 'Map']);
    expect(practice?.screenCount).toBe(3);
  });

  it('keeps a guest out of screens behind the sign-in wall', () => {
    const apps = launcherApps(
      [module('finance', 'Finance'), module('jobs', 'Career', { basePath: '/jobs' })],
      { ...viewer, isGuest: true },
    );
    expect(apps.map((app) => app.id)).toEqual(['jobs']);
  });

  it('adds the consoles an administrator may open', () => {
    const apps = launcherApps([], { ...viewer, canOpenAdmin: true, canOpenPlatformAdmin: true });
    expect(apps.map((app) => app.title)).toEqual(['Admin console', 'Platform Admin']);
    expect(launcherApps([], viewer)).toEqual([]);
  });

  it('partitions modules strictly by mode and excludes company/starter from all modes', () => {
    const allMods = [
      module('finance', 'Finance'),
      module('docs', 'Workspace'),
      module('dev-tools', 'Automation'),
      module('learn-studio', 'Learning', { basePath: '/learn/studio' }),
      module('games', 'Workspace', { basePath: '/games' }),
      module('career-jobs', 'Career', { basePath: '/jobs' }),
      module('company', 'Overview', { basePath: '/company' }),
      module('starter', 'Workspace'),
    ];
    expect(
      launcherApps(allMods, {
        ...viewer,
        mode: 'erp',
        canOpenAdmin: true,
        canOpenPlatformAdmin: true,
      }).map((a) => a.id),
    ).toEqual(['finance', 'docs', 'dev-tools', 'platform-admin']);
    expect(
      launcherApps(allMods, {
        ...viewer,
        mode: 'learn',
        canOpenAdmin: true,
        canOpenPlatformAdmin: true,
      }).map((a) => a.id),
    ).toEqual(['learn-studio', 'games', 'admin-console']);
    expect(
      launcherApps(allMods, {
        ...viewer,
        mode: 'jobs',
        canOpenAdmin: true,
        canOpenPlatformAdmin: true,
      }).map((a) => a.id),
    ).toEqual(['career-jobs']);
  });

  it('groups by category and picks apps by id in the order asked', () => {
    expect(groupLauncherApps(APPS).map((group) => group.category)).toEqual([
      'Learning',
      'Career',
      'Finance',
    ]);
    expect(pickLauncherApps(APPS, ['finance', 'gone', 'career-jobs']).map((a) => a.id)).toEqual([
      'finance',
      'career-jobs',
    ]);
  });

  it('searches without accents or case, best match first', () => {
    expect(searchLauncherApps(APPS, 'RESUME').map((m) => m.app.id)).toEqual(['resume-parser']);
    // Title start, then a later title word, then a screen inside the app.
    expect(searchLauncherApps(APPS, 'p').map((m) => m.app.id)).toEqual([
      'learn-practice',
      'resume-parser',
      'finance',
    ]);
    expect(searchLauncherApps(APPS, 'career').map((m) => m.app.id)).toEqual([
      'career-jobs',
      'resume-parser',
    ]);
    expect(searchLauncherApps(APPS, 'ledgers payments').map((m) => m.app.id)).toEqual(['finance']);
    expect(searchLauncherApps(APPS, 'zzz')).toEqual([]);
  });

  it('finds an app by a screen inside it and opens that screen', () => {
    expect(searchLauncherApps(APPS, 'bills')).toEqual([
      { app: FINANCE, href: '/erp/finance/bills', hint: 'Purchase bills' },
    ]);
  });

  it('names the one app that owns the open page, the most specific first', () => {
    const admin = launcherApps([], { ...viewer, canOpenAdmin: true, canOpenPlatformAdmin: true });
    expect(currentLauncherAppId(APPS, '/jobs/pipeline')).toBe('career-jobs');
    expect(currentLauncherAppId(APPS, '/erp/finance/invoices?tab=open')).toBe('finance');
    expect(currentLauncherAppId(APPS, '/learn/')).toBe('learn-practice');
    expect(currentLauncherAppId(APPS, '/learn/map')).toBeNull();
    expect(currentLauncherAppId(APPS, '/erp')).toBeNull();
    expect(currentLauncherAppId(admin, '/admin/users')).toBe('admin-console');
    expect(currentLauncherAppId(admin, '/admin/erp')).toBe('platform-admin');
  });

  it('does not advertise a platform-only switch in company settings or personal mode', () => {
    const edge = module('edge-functions', 'Automation', { backendModules: ['edge_functions'] });
    for (const personal of [true, false]) {
      expect(
        lockedLauncherApps([edge], {
          canViewModule: () => !personal,
          enabled: personal ? undefined : new Set(['sales']),
          needsCompanyWorkspace: () => personal,
        }),
      ).toBeNull();
    }
  });

  it('lists what a company workspace would add, or what this one has off', () => {
    const modules = [module('sales', 'Sales'), module('notes', 'Workspace')];
    expect(
      lockedLauncherApps(modules, {
        enabled: undefined,
        canViewModule: (m) => m.id === 'notes',
        needsCompanyWorkspace: (m) => m.id === 'sales',
      }),
    ).toMatchObject({ reason: 'workspace', apps: [{ id: 'sales' }] });
    expect(
      lockedLauncherApps(
        [module('sales', 'Sales', { backendModules: ['sales'] } as Partial<PlatformModule>)],
        {
          enabled: new Set(['finance']),
          canViewModule: () => true,
          needsCompanyWorkspace: () => false,
        },
      ),
    ).toMatchObject({ reason: 'disabled', apps: [{ id: 'sales' }] });
    expect(
      lockedLauncherApps(modules, {
        enabled: undefined,
        canViewModule: () => true,
        needsCompanyWorkspace: () => false,
      }),
    ).toBeNull();
  });
});

describe('AppLauncherGrid', () => {
  it('draws one tile per app under its category and marks the current one', () => {
    render(<AppLauncherGrid apps={APPS} onOpen={vi.fn()} />);
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Learning',
      'Career',
      'Finance',
    ]);
    const practice = screen.getByRole('link', { name: 'Practice' });
    expect(practice.getAttribute('href')).toBe('/learn/plans');
    expect(practice.getAttribute('aria-current')).toBe('page');
    expect(screen.getByRole('link', { name: 'Finance' }).getAttribute('aria-current')).toBeNull();
  });

  it('opens a tile in place, and leaves a modified click to the browser', () => {
    const onOpen = vi.fn();
    render(<AppLauncherGrid apps={APPS} onOpen={onOpen} />);
    fireEvent.click(screen.getByRole('link', { name: 'Jobs' }));
    expect(onOpen).toHaveBeenCalledWith('/jobs');
    fireEvent.click(screen.getByRole('link', { name: 'Finance' }), { metaKey: true });
    expect(onOpen).toHaveBeenCalledTimes(1);
  });

  it('filters as you type and opens the first match on Enter', () => {
    const onOpen = vi.fn();
    render(<AppLauncherGrid apps={APPS} onOpen={onOpen} />);
    const search = screen.getByRole('searchbox', { name: 'Search apps' });
    fireEvent.change(search, { target: { value: 'fin' } });
    const matches = screen.getByRole('list', { name: 'Matching apps' });
    expect(within(matches).getAllByRole('link')).toHaveLength(1);
    fireEvent.keyDown(search, { key: 'Enter' });
    expect(onOpen).toHaveBeenCalledWith('/erp/finance');
    fireEvent.change(search, { target: { value: 'zzz' } });
    expect(screen.getByRole('status').textContent).toContain('No app matches');
  });

  it('counts available and locked matches and clears back to the unfiltered app grid', () => {
    render(
      <AppLauncherGrid
        apps={APPS}
        onOpen={vi.fn()}
        locked={{
          reason: 'workspace',
          apps: [{ ...FINANCE, id: 'locked-finance', title: 'Finance tools' }],
        }}
      />,
    );
    const search = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search apps' });
    fireEvent.change(search, { target: { value: 'fin' } });
    expect(screen.getByRole('status').textContent).toBe('1 available · 1 locked');
    fireEvent.click(screen.getByRole('button', { name: 'Clear app search' }));
    expect(search.value).toBe('');
    expect(document.activeElement).toBe(search);
    expect(screen.getByRole('link', { name: 'Jobs' })).toBeTruthy();
  });

  it('shows the screen a search matched and opens the app there', () => {
    const onOpen = vi.fn();
    render(<AppLauncherGrid apps={APPS} onOpen={onOpen} />);
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'bills' } });
    const tile = screen.getByRole('link', { name: /Finance/ });
    expect(tile.textContent).toContain('Purchase bills');
    fireEvent.click(tile);
    expect(onOpen).toHaveBeenCalledWith('/erp/finance/bills');
  });

  it.each(['configuration', 'finance configuration'])('opens app settings for “%s”', (query) => {
    const modules = ERP_ALL_MODULES.filter(
      (item) => item.id === 'finance' || item.id === 'settings',
    );
    const apps = launcherApps(modules, viewer);
    const onOpen = vi.fn();
    render(<AppLauncherGrid apps={apps} onOpen={onOpen} />);

    fireEvent.change(screen.getByRole('searchbox'), { target: { value: query } });
    const link = screen.getByRole('link', { name: /Finance/ });
    expect(link.getAttribute('href')).toBe('/erp/settings/app/finance');
    fireEvent.click(link);
    expect(onOpen).toHaveBeenCalledWith('/erp/settings/app/finance');
  });

  it('pins an app to the top from its tile, and unpins it with P', () => {
    render(<AppLauncherGrid apps={APPS} onOpen={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Pin Finance' }));
    expect(storedPrefs().pinnedApps).toEqual(['finance']);
    const pinned = screen.getByRole('region', { name: 'Pinned' });
    const tile = within(pinned).getByRole('link', { name: 'Finance' });
    expect(screen.getAllByRole('button', { name: 'Unpin Finance' })).toHaveLength(2);

    tile.focus();
    fireEvent.keyDown(tile, { key: 'p' });
    expect(storedPrefs().pinnedApps).toEqual([]);
    expect(screen.queryByRole('region', { name: 'Pinned' })).toBeNull();
    // The unpinned tile is gone: focus lands back on a tile, not on the page body.
    expect(document.activeElement?.hasAttribute('data-launcher-tile')).toBe(true);
  });

  it('lists recently opened apps, leaving out the current and the pinned ones', () => {
    updateErpPrefs((prefs) => ({
      ...prefs,
      pinnedApps: ['career-jobs'],
      recentApps: ['learn-practice', 'finance', 'career-jobs', 'resume-parser'],
    }));
    render(<AppLauncherGrid apps={APPS} onOpen={vi.fn()} />);
    const recent = screen.getByRole('region', { name: 'Recent' });
    expect(
      within(recent)
        .getAllByRole('link')
        .map((link) => link.textContent),
    ).toEqual(['Finance', 'Résumé Parser']);
  });

  it('moves the Tab stop to a visible app when filtering out the focused category', () => {
    render(<AppLauncherGrid apps={APPS} onOpen={vi.fn()} />);
    screen.getByRole('link', { name: 'Jobs' }).focus();
    fireEvent.click(screen.getByRole('button', { name: 'Finance' }));
    expect(tabStops()).toEqual(['Finance']);
    fireEvent.click(screen.getByRole('button', { name: 'Career' }));
    expect(tabStops()).toEqual(['Jobs']);
  });

  it('keeps the tiles to one Tab stop and moves between them with the arrows', () => {
    render(<AppLauncherGrid apps={APPS} onOpen={vi.fn()} />);
    expect(tabStops()).toEqual(['Practice']);
    const practice = screen.getByRole('link', { name: 'Practice' });
    practice.focus();
    fireEvent.keyDown(practice, { key: 'ArrowRight' });
    expect(document.activeElement).toBe(screen.getByRole('link', { name: 'Jobs' }));
    expect(tabStops()).toEqual(['Jobs']);
    fireEvent.keyDown(document.activeElement as HTMLElement, { key: 'End' });
    expect(document.activeElement).toBe(screen.getByRole('link', { name: 'Finance' }));
  });

  it('follows the visible row when a later category fills a gap next to a lifted card', () => {
    render(<AppLauncherGrid apps={APPS} onOpen={vi.fn()} />);
    const position = (name: string, x: number, y: number) => {
      const link = screen.getByRole('link', { name });
      vi.spyOn(link, 'getBoundingClientRect').mockReturnValue(new DOMRect(x, y, 170, 230));
      return link;
    };
    const first = position('Practice', 0, 0);
    const below = position('Jobs', 0, 270);
    position('Résumé Parser', 180, 270);
    const beside = position('Finance', 180, -3);
    first.focus();
    fireEvent.keyDown(first, { key: 'ArrowRight' });
    expect(document.activeElement).toBe(beside);
    fireEvent.keyDown(beside, { key: 'ArrowRight' });
    expect(document.activeElement).toBe(below);
  });

  it('uses inline SVG icons on the app cards and keeps the header menu compact', () => {
    const { container, rerender } = render(<AppLauncherGrid apps={APPS} onOpen={vi.fn()} />);
    const finance = container.querySelector('[data-app-id="finance"]');
    expect(finance?.querySelector('svg.erp-app-card__icon[aria-hidden="true"]')).toBeTruthy();
    expect(container.querySelector('.erp-app-card [data-sheet]')).toBeNull();
    rerender(<AppLauncherGrid apps={APPS} variant="menu" onOpen={vi.fn()} />);
    expect(container.querySelector('.erp-app-card__icon, [data-app-art]')).toBeNull();
    expect(screen.getByRole('link', { name: 'Finance' })).toBeTruthy();
  });

  it('links to app availability without promising the plan includes every app', () => {
    const onOpen = vi.fn();
    render(
      <AppLauncherGrid
        apps={APPS}
        onOpen={onOpen}
        locked={{
          reason: 'disabled',
          href: '/erp/settings/apps',
          apps: [{ id: 'tips', title: 'Tips', category: 'Sales', icon: CoinsIcon, hue: 'orange' }],
        }}
      />,
    );
    fireEvent.click(screen.getByRole('link', { name: 'Check availability in Settings' }));
    expect(onOpen).toHaveBeenCalledWith('/erp/settings/apps');
  });

  it('shows the apps the viewer cannot open yet with the way to get them', () => {
    const onOpen = vi.fn();
    render(
      <AppLauncherGrid
        apps={APPS}
        onOpen={onOpen}
        locked={{
          reason: 'workspace',
          href: '/erp/workspaces',
          apps: [
            { id: 'sales', title: 'Sales', category: 'Sales', icon: CoinsIcon, hue: 'orange' },
          ],
        }}
      />,
    );
    const locked = screen.getByRole('region', { name: /With a company workspace/ });
    expect(
      within(locked).getByRole('link', { name: 'Sales needs a company workspace' }),
    ).toBeTruthy();
    fireEvent.click(within(locked).getByRole('link', { name: 'View workspaces' }));
    expect(onOpen).toHaveBeenCalledWith('/erp/workspaces');

    // A search that only a locked app answers says so instead of "no match".
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'sales' } });
    expect(screen.getByRole('status').textContent).toBe('0 available · 1 locked');
    expect(screen.getByRole('link', { name: 'Sales needs a company workspace' })).toBeTruthy();
  });
});

describe('AppLauncherMenu', () => {
  it('drops the launcher from the header button and moves to the picked app', () => {
    render(<AppLauncherMenu />);
    const trigger = screen.getByRole('button', { name: 'Apps' });
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    expect(screen.queryByRole('dialog')).toBeNull();
    fireEvent.click(trigger);
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    const dialog = screen.getByRole('dialog', { name: 'Apps' });
    fireEvent.click(within(dialog).getByRole('link', { name: 'Finance' }));
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/erp/finance');
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('hands the move to a host that navigates its own way', () => {
    const onOpen = vi.fn();
    render(<AppLauncherMenu onOpen={onOpen} />);
    fireEvent.click(screen.getByRole('button', { name: 'Apps' }));
    fireEvent.click(screen.getByRole('link', { name: 'Jobs' }));
    expect(onOpen).toHaveBeenCalledWith('/jobs');
    expect(mocks.navigateToAppUrl).not.toHaveBeenCalled();
  });

  it('closes on Escape and hands focus back to the button', () => {
    render(<AppLauncherMenu />);
    const trigger = screen.getByRole('button', { name: 'Apps' });
    fireEvent.click(trigger);
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' });
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('closes on a press outside it', () => {
    render(<AppLauncherMenu />);
    fireEvent.click(screen.getByRole('button', { name: 'Apps' }));
    fireEvent.pointerDown(document.body);
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('keeps Tab inside the open menu', () => {
    window.history.replaceState(null, '', '/erp/finance');
    render(<AppLauncherMenu />);
    fireEvent.click(screen.getByRole('button', { name: 'Apps' }));
    const search = screen.getByRole('searchbox', { name: 'Search apps' });
    const all = screen.getByRole('link', { name: 'All apps' });
    all.focus();
    fireEvent.keyDown(all, { key: 'Tab' });
    expect(document.activeElement).toBe(search);
    fireEvent.keyDown(search, { key: 'Tab', shiftKey: true });
    expect(document.activeElement).toBe(all);
  });

  it('links signed-in ERP viewers to the full Apps page, and hides it in Learn, Jobs, or guest mode', () => {
    window.history.replaceState(null, '', '/erp/finance');
    const { unmount } = render(<AppLauncherMenu />);
    fireEvent.click(screen.getByRole('button', { name: 'Apps' }));
    fireEvent.click(screen.getByRole('link', { name: 'All apps' }));
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/erp/apps');
    unmount();

    window.history.replaceState(null, '', '/learn');
    const learn = render(<AppLauncherMenu />);
    fireEvent.click(screen.getByRole('button', { name: 'Apps' }));
    expect(screen.queryByRole('link', { name: 'All apps' })).toBeNull();
    learn.unmount();

    window.history.replaceState(null, '', '/jobs/pipeline');
    const jobs = render(<AppLauncherMenu />);
    fireEvent.click(screen.getByRole('button', { name: 'Apps' }));
    expect(screen.queryByRole('link', { name: 'All apps' })).toBeNull();
    jobs.unmount();

    window.history.replaceState(null, '', '/erp/finance');
    mocks.isGuest = true;
    render(<AppLauncherMenu />);
    fireEvent.click(screen.getByRole('button', { name: 'Apps' }));
    expect(screen.queryByRole('link', { name: 'All apps' })).toBeNull();
  });

  it('remembers the app the viewer is in as their most recent', () => {
    window.history.replaceState(null, '', '/jobs/pipeline');
    render(<AppLauncherMenu />);
    expect(storedPrefs().recentApps).toEqual(['career-jobs']);
    act(() => {
      window.history.pushState(null, '', '/erp/finance');
      window.dispatchEvent(new PopStateEvent('popstate'));
    });
    expect(storedPrefs().recentApps).toEqual(['finance', 'career-jobs']);
  });

  it('draws nothing when the viewer has no app to open', () => {
    mocks.apps = [];
    const { container } = render(<AppLauncherMenu />);
    expect(container.innerHTML).toBe('');
  });

  it('filters launcher apps by suite pill and shows empty-search SVG when nothing matches', () => {
    render(<AppLauncherMenu />);
    fireEvent.click(screen.getByRole('button', { name: 'Apps' }));
    const suiteGroup = screen.getByRole('group', { name: 'Filter apps by suite' });
    const financePill = within(suiteGroup).getByRole('button', { name: 'Finance' });
    fireEvent.click(financePill);
    expect(financePill.getAttribute('aria-pressed')).toBe('true');
    expect(screen.getByRole('heading', { name: 'Finance' })).toBeTruthy();
    expect(screen.queryByRole('heading', { name: 'Career' })).toBeNull();

    const search = screen.getByRole('searchbox', { name: 'Search apps' });
    fireEvent.change(search, { target: { value: 'zzzz-no-such-app' } });
    expect(screen.getByText('Try another app name or category.')).toBeTruthy();
  });
});
