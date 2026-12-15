/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ErpWorkspaceSummary } from '@erp/platform/bridgeApi';
import type { ErpBootstrap } from '@erp-platform/api/client';
import {
  connectErpWorkspace,
  enterPersonalWorkspace,
  resetErpSessionForTests,
} from '@erp-platform/api/session';
import { isPersonalReady, PLATFORM_CATEGORIES, type PlatformModule } from '@linearbits/sdk';
import { updateErpPrefs, withFoldToggled } from '@erp/hooks/useErpPrefs';
import { ERP_MODULES, groupErpModules } from './moduleRegistry';

const navMock = vi.hoisted(() => ({
  navigateToAppUrl: vi.fn(),
  workspaces: [] as ErpWorkspaceSummary[],
  workspacesLoading: false,
  canCreateWorkspace: true,
  accountId: 'user-1',
  open: vi.fn(),
  guest: false,
  canOpenAdmin: false,
  canLaunchPlatformAdmin: false,
  openAuthDialog: vi.fn(),
  openGlobalSearch: vi.fn(),
  bootstrap: undefined as ErpBootstrap | undefined,
}));

vi.mock('@/platform/session/authDialogStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/platform/session/authDialogStore')>();
  return { ...actual, openAuthDialog: navMock.openAuthDialog };
});

vi.mock('@/shell/search/searchEvents', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/shell/search/searchEvents')>();
  return { ...actual, openGlobalSearch: navMock.openGlobalSearch };
});

vi.mock('@/lib/navigation/appRoute', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/navigation/appRoute')>();
  return {
    ...actual,
    navigateToAppUrl: (url: string, opts?: { replace?: boolean }) =>
      opts ? navMock.navigateToAppUrl(url, opts) : navMock.navigateToAppUrl(url),
  };
});

vi.mock('@/shell/auth/ProductAuthGate', () => ({
  ProductAuthGate: ({ title }: { title: string }) => <div>AuthGate: {title}</div>,
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: navMock.accountId, loading: false }),
  useErpWorkspaces: () => ({
    data: {
      workspaces: navMock.workspaces,
      invitations: [],
      canCreateWorkspace: navMock.canCreateWorkspace,
      canLaunchPlatformAdmin: navMock.canLaunchPlatformAdmin,
      moduleCount: ERP_MODULES.length,
    },
    loading: navMock.workspacesLoading,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
    open: navMock.open,
  }),
  useErpCurrentWorkspace: () => navMock.workspaces[0],
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@erp-platform/api/client')>();
  return {
    ...actual,
    fetchErpBootstrap: vi.fn().mockResolvedValue({
      enabledModules: new Set(['sales']),
      companies: [{ id: 'c-1', name: 'Acme US', isDefault: true }],
      permissions: null,
      role: 'tenant_admin',
    }),
  };
});

vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({
    isPersonalMode: navMock.workspaces.length === 0,
    isGuest: navMock.guest,
    canOpenAdmin: navMock.canOpenAdmin,
    canViewModule: (mod: PlatformModule) => navMock.workspaces.length > 0 || isPersonalReady(mod),
    canViewPage: () => true,
  }),
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@erp/hooks/useErpSession')>();
  return {
    ...actual,
    useErpBootstrap: () => ({ data: navMock.bootstrap, loading: false, error: null }),
  };
});

import { WorkspaceGate } from './WorkspaceGate';
import { ErpHome } from './ErpHome';
import { ErpSidebarContent, ErpSidebarHost } from './ErpSidebar';
import { ErpRailSkeleton } from './ErpRailSkeleton';
import { usePageKeys } from '@erp/components/pageKeys';

describe('Unified ERP shell integration', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    resetErpSessionForTests();
    navMock.accountId = 'user-1';
    navMock.workspaces = [];
    navMock.workspacesLoading = false;
    navMock.bootstrap = undefined;
    navMock.guest = false;
    navMock.canOpenAdmin = false;
    navMock.canLaunchPlatformAdmin = false;
  });

  afterEach(() => {
    cleanup();
    updateErpPrefs((p) => ({ ...p, railCollapsed: false, railFocus: true, foldedCategories: [] }));
  });

  it('registers Learning and Career categories with Personal-ready native modules', () => {
    expect(PLATFORM_CATEGORIES).toContain('Learning');
    expect(PLATFORM_CATEGORIES).toContain('Career');
    const grouped = new Map(
      groupErpModules(ERP_MODULES).map((group) => [group.category, group.modules.map((m) => m.id)]),
    );
    expect(grouped.get('Learning')).toEqual(
      expect.arrayContaining([
        'learn-studio',
        'learn-practice',
        'learn-memory',
        'learn-collab',
        'big-o-city',
        'palaces',
      ]),
    );
    expect(grouped.get('Career')).toEqual(expect.arrayContaining(['career-jobs', 'resume-parser']));
  });

  it('allows signed-in users with zero company ERP workspaces straight past WorkspaceGate into Personal Mode', () => {
    render(
      <MemoryRouter initialEntries={['/']}>
        <WorkspaceGate>
          <div>Unified ERP Shell</div>
        </WorkspaceGate>
      </MemoryRouter>,
    );

    expect(screen.getByText('Unified ERP Shell')).toBeTruthy();
    expect(navMock.open).not.toHaveBeenCalled();
  });

  it('auto-opens primary company workspace unless user opted into Personal Mode', () => {
    navMock.workspaces = [
      {
        tenantId: 't-1',
        tenantName: 'Acme Corp',
        erpUserId: 'eu-1',
        email: 'user@linearbits.com',
        role: 'tenant_admin',
        defaultCompanyId: 'c-1',
        companies: [{ id: 'c-1', name: 'Acme US' }],
        enabledModules: ['sales'],
      },
    ];

    const first = render(
      <MemoryRouter initialEntries={['/']}>
        <WorkspaceGate>
          <div>Unified ERP Shell</div>
        </WorkspaceGate>
      </MemoryRouter>,
    );
    expect(navMock.open).toHaveBeenCalledWith({ tenantId: 't-1', companyId: 'c-1' });
    first.unmount();

    navMock.open.mockClear();
    enterPersonalWorkspace('user-1');
    render(
      <MemoryRouter initialEntries={['/']}>
        <WorkspaceGate>
          <div>Unified ERP Shell</div>
        </WorkspaceGate>
      </MemoryRouter>,
    );
    expect(navMock.open).not.toHaveBeenCalled();
  });

  it('renders Personal & Learning Mode welcome hero inside ErpHome and opens Learn modules natively', () => {
    render(
      <MemoryRouter initialEntries={['/']}>
        <ErpHome />
      </MemoryRouter>,
    );

    expect(screen.getByText(/Personal & Learning Mode/i)).toBeTruthy();
    const learnLink = screen.getByRole('link', { name: /Learn Studio/i });
    fireEvent.click(learnLink);
    const studioHref = ERP_MODULES.find((m) => m.id === 'learn-studio')?.pages?.[0]?.href;
    expect(studioHref).toBeTruthy();
    expect(navMock.navigateToAppUrl).toHaveBeenCalledWith(studioHref);
  });

  it('shows the company the server works in when the session names none', () => {
    window.history.replaceState(null, '', '/erp/workspace');
    navMock.bootstrap = {
      enabledModules: new Set(),
      permissions: null,
      role: 'manager',
      companyId: 'c-2',
      companies: [
        { id: 'c-1', name: 'Acme US', isDefault: true },
        { id: 'c-2', name: 'Acme UK', isDefault: false },
      ],
    };
    connectErpWorkspace({ tenantId: 't-1' }, 'user-1');
    render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Company' }).value).toBe('c-2');
  });

  it('clears the screen filter and focuses the selected suite group', () => {
    window.history.replaceState(null, '', '/erp/workspace');
    navMock.workspaces = [
      {
        tenantId: 't-1',
        tenantName: 'Acme',
        erpUserId: 'eu-1',
        email: 'user@linearbits.com',
        role: 'tenant_admin',
        defaultCompanyId: 'c-1',
        companies: [{ id: 'c-1', name: 'Acme' }],
        enabledModules: ['sales', 'finance'],
      },
    ];
    render(<ErpSidebarContent collapsed={false} onToggleCollapse={() => {}} />);
    const search = screen.getByLabelText<HTMLInputElement>('Find a screen');
    fireEvent.change(search, { target: { value: 'no matching screens' } });
    const jumps = screen.getByRole('navigation', { name: 'Jump to suite group' });
    fireEvent.click(within(jumps).getByRole('button', { name: 'Jump to Sales' }));
    expect(search.value).toBe('');
    expect(document.activeElement?.textContent).toBe('Sales');
  });

  it('renders streamlined Tech Prep navigation on /learn/* without ERP workspace clutter', async () => {
    window.history.replaceState(null, '', '/learn/courses');
    navMock.workspaces = [
      {
        tenantId: 't-1',
        tenantName: 'Acme Corp',
        erpUserId: 'eu-1',
        email: 'user@linearbits.com',
        role: 'tenant_admin',
        defaultCompanyId: 'c-1',
        companies: [{ id: 'c-1', name: 'Acme US' }],
        enabledModules: ['sales'],
      },
    ];
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'user-1');
    render(<ErpSidebarContent collapsed={false} />);

    expect(screen.getByRole('navigation', { name: 'Tech Prep navigation' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Show \d+ other apps?$/ })).toBeNull();
    expect(screen.queryByRole('link', { name: /Acme Corp/ })).toBeNull();
    expect(screen.queryByLabelText('Workspace suite coverage')).toBeNull();
    const jobsLink = await screen.findByRole('link', { name: 'Linear Jobs' });
    fireEvent.click(jobsLink);
    expect(navMock.navigateToAppUrl).toHaveBeenCalledWith('/jobs');
  });

  it('shows suite coverage only inside a signed-in workspace', () => {
    window.history.replaceState(null, '', '/erp');
    const { rerender } = render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByLabelText('Workspace suite coverage')).toBeTruthy();
    navMock.guest = true;
    navMock.accountId = '';
    rerender(<ErpSidebarContent collapsed={false} />);
    expect(screen.queryByLabelText('Workspace suite coverage')).toBeNull();
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeTruthy();
  });

  it('gives guests a Sign in row and only native Tech Prep and Career entries', async () => {
    window.history.replaceState(null, '', '/learn/courses');
    navMock.guest = true;
    navMock.accountId = '';
    render(<ErpSidebarContent collapsed={false} />);

    expect(screen.queryByRole('link', { name: /Workspace:/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Sign in/ }));
    expect(navMock.openAuthDialog).toHaveBeenCalledWith({ source: 'erp-rail' });

    expect(screen.getByRole('link', { name: 'Linear Jobs' }).getAttribute('href')).toBe('/jobs');
    expect(screen.getByRole('link', { name: 'Full-Stack Hub' }).getAttribute('href')).toBe(
      '/learn/tech',
    );
    expect(screen.getByRole('link', { name: 'DSA & Coding' }).getAttribute('href')).toBe(
      '/learn/studio',
    );
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'Résumé Parser' } });
    expect((await screen.findByRole('link', { name: 'Résumé Parser' })).getAttribute('href')).toBe(
      '/jobs/resume-parser',
    );
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: '' } });
    for (const erpOnly of ['Sales', 'Finance', 'Docs library']) {
      expect(screen.queryByRole('link', { name: erpOnly })).toBeNull();
    }
    const hrefs = screen.getAllByRole('link').map((a) => a.getAttribute('href') ?? '');
    expect(hrefs.filter((href) => href === '/erp' || href.startsWith('/erp/'))).toEqual([]);
  });

  it('keeps Linear Jobs open on any /jobs page while link highlighting stays exact', () => {
    window.history.replaceState(null, '', '/jobs/settings');
    render(<ErpSidebarContent collapsed={false} />);

    expect(screen.getByRole('link', { name: 'Find Jobs' }).getAttribute('href')).toBe(
      '/jobs/search',
    );
    expect(
      screen.getByRole('link', { name: 'Linear Jobs' }).getAttribute('aria-current'),
    ).toBeNull();
  });

  it.each([
    ['/erp/workspace', 'page'],
    ['/erp', 'page'],
    ['/erp/apps', null],
  ])('sets the Home marker correctly at %s for a company workspace', (path, current) => {
    navMock.workspaces = [
      {
        tenantId: 't-1',
        tenantName: 'Acme Corp',
        erpUserId: 'eu-1',
        email: 'user@linearbits.com',
        role: 'tenant_admin',
        defaultCompanyId: 'c-1',
        companies: [{ id: 'c-1', name: 'Acme US' }],
        enabledModules: ['sales'],
      },
    ];
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'user-1');
    window.history.replaceState(null, '', path);
    render(<ErpSidebarContent collapsed />);
    expect(screen.getByRole('link', { name: 'Home' }).getAttribute('aria-current')).toBe(current);
  });

  it('keeps Tech Prep and Career tracks directly reachable without an Other apps gate', () => {
    window.history.replaceState(null, '', '/jobs/search');
    render(<ErpSidebarContent collapsed={false} />);
    const nav = screen.getByRole('navigation', { name: 'Tech Prep navigation' });

    expect(within(nav).getByRole('link', { name: 'Linear Jobs' })).toBeTruthy();
    expect(within(nav).getByRole('link', { name: 'Find Jobs' })).toBeTruthy();
    expect(within(nav).getByRole('link', { name: 'DSA & Coding' })).toBeTruthy();
    expect(within(nav).getByRole('link', { name: 'Full-Stack Hub' })).toBeTruthy();
    expect(within(nav).queryByRole('button', { name: /^Show \d+ other apps?$/ })).toBeNull();
  });

  it.each([
    ['/jobs/settings', 'Career'],
    ['/learn/map', 'Tech Prep'],
  ])('puts the active product first on %s', (path, first) => {
    window.history.replaceState(null, '', path);
    render(<ErpSidebarContent collapsed={false} />);
    const nav = screen.getByRole('navigation', { name: 'Tech Prep navigation' });
    const groups = within(nav).getAllByRole('list', { name: /^(Tech Prep|Career)$/ });
    expect(groups[0]?.getAttribute('aria-label')).toBe(first);
  });

  it('matches accents in the Jobs rail and restores track navigation with Escape', () => {
    window.history.replaceState(null, '', '/jobs/search');
    render(<ErpSidebarContent collapsed={false} />);
    const search = screen.getByRole('searchbox', { name: 'Search Tech Prep & Career tracks' });
    fireEvent.change(search, { target: { value: 'resumes' } });
    const results = screen.getByRole('list', { name: 'Matching screens' });
    expect(within(results).getAllByRole('link').length).toBeGreaterThan(0);
    fireEvent.keyDown(search, { key: 'ArrowDown' });
    expect(results.contains(document.activeElement)).toBe(true);
    fireEvent.keyDown(document.activeElement!, { key: 'ArrowUp' });
    expect(document.activeElement).toBe(search);
    fireEvent.keyDown(search, { key: 'ArrowUp' });
    expect(results.contains(document.activeElement)).toBe(true);
    fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    expect(document.activeElement).toBe(search);
    expect(screen.getByRole('list', { name: 'Career' })).toBeTruthy();
  });

  it('finds screens of Tech Prep and Career modules from the rail search', () => {
    window.history.replaceState(null, '', '/jobs/search');
    render(<ErpSidebarContent collapsed={false} />);

    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'Learn Studio' } });
    expect(
      within(screen.getByRole('list', { name: 'Matching screens' })).getAllByRole('link', {
        name: /Learn Studio/,
      }).length,
    ).toBeGreaterThan(0);
  });

  it('keeps ERP focus preference working inside /erp workspace routes without Tech Prep clutter', () => {
    window.history.replaceState(null, '', '/erp/apps');
    const erpHome = render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByRole('link', { name: 'Home' }).getAttribute('href')).toBe('/erp/workspace');
    expect(screen.getByRole('link', { name: 'Tech Prep' }).getAttribute('href')).toBe('/learn');
    expect(screen.queryByRole('link', { name: 'Learn Studio' })).toBeNull();
    erpHome.unmount();

    window.history.replaceState(null, '', '/erp/workspace');
    act(() => updateErpPrefs((p) => ({ ...p, railFocus: false })));
    render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByRole('link', { name: 'Docs library' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /other apps?$/ })).toBeNull();
  });

  it('keeps Tech Prep tracks accessible in collapsed rail mode too', () => {
    window.history.replaceState(null, '', '/jobs/search');
    render(<ErpSidebarContent collapsed />);
    expect(screen.getByRole('link', { name: 'DSA & Coding' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Find Jobs' })).toBeTruthy();
  });

  it('shows the admin console to Learn admins, with the ERP platform tab under it', () => {
    window.history.replaceState(null, '', '/learn/courses');
    navMock.canOpenAdmin = true;
    navMock.canLaunchPlatformAdmin = true;
    render(<ErpSidebarContent collapsed={false} />);

    const adminLink = screen.getByRole('link', { name: 'Admin console' });
    expect(adminLink.getAttribute('href')).toBe('/admin');
    expect(screen.getByRole('link', { name: 'ERP platform' }).getAttribute('href')).toBe(
      '/admin/erp',
    );
    expect(screen.queryByRole('link', { name: 'Platform Admin' })).toBeNull();
    fireEvent.click(adminLink);
    expect(navMock.navigateToAppUrl).toHaveBeenCalledWith('/admin');
  });

  it('keeps a Platform Admin row for ERP platform operators who are not Learn admins', () => {
    window.history.replaceState(null, '', '/learn/courses');
    navMock.canLaunchPlatformAdmin = true;
    const view = render(<ErpSidebarContent collapsed={false} />);

    expect(screen.queryByRole('link', { name: 'Admin console' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Platform Admin' }).getAttribute('href')).toBe(
      '/admin/erp',
    );
    view.unmount();

    navMock.canLaunchPlatformAdmin = false;
    render(<ErpSidebarContent collapsed={false} />);
    expect(screen.queryByRole('link', { name: /Admin/ })).toBeNull();
  });

  it("renders Learn's section inside the Tech Prep navigation and hides it when collapsed", () => {
    window.history.replaceState(null, '', '/learn/courses');
    const section = <p>Continue where you left off</p>;
    const view = render(<ErpSidebarContent collapsed={false} learnSection={section} />);

    const slot = screen
      .getByText('Continue where you left off')
      .closest('[data-erp-learn-section]');
    const nav = screen.getByRole('navigation', { name: 'Tech Prep navigation' });
    expect(slot).toBeTruthy();
    expect(nav.contains(slot as Node)).toBe(true);
    view.unmount();

    render(<ErpSidebarContent collapsed learnSection={section} />);
    expect(screen.queryByText('Continue where you left off')).toBeNull();
  });

  it('opens the unified Cmd+K search palette from the rail button', () => {
    window.history.replaceState(null, '', '/learn/courses');
    render(<ErpSidebarHost />);
    fireEvent.click(screen.getByRole('button', { name: /Jump to/ }));
    expect(navMock.openGlobalSearch).toHaveBeenCalledTimes(1);
  });

  it('holds the rail width with a skeleton while the rail chunk loads', () => {
    const view = render(<ErpRailSkeleton />);
    const skeleton = view.container.querySelector<HTMLElement>('[data-erp-rail-skeleton]');
    expect(skeleton?.style.width).toBe('var(--studio-rail-w, 14.5rem)');
    expect(skeleton?.getAttribute('aria-hidden')).toBe('true');

    act(() => updateErpPrefs((p) => ({ ...p, railCollapsed: true })));
    expect(skeleton?.style.width).toBe('var(--studio-icon-rail-w, 3rem)');
    view.unmount();

    const drawer = render(<ErpRailSkeleton mobileOpen />);
    expect(drawer.container.querySelector('[data-erp-rail-skeleton]')).toBeNull();
  });

  it('starts collapsed on immersive pages without touching the saved rail pref', () => {
    window.history.replaceState(null, '', '/learn/courses');
    updateErpPrefs((p) => ({ ...p, railCollapsed: false }));
    const savedCollapsed = () =>
      (JSON.parse(localStorage.getItem('erp.prefs.v1') ?? '{}') as { railCollapsed?: boolean })
        .railCollapsed === true;
    const rail = () => screen.getByRole('complementary', { name: 'Workspace sidebar' });

    const view = render(<ErpSidebarHost defaultCollapsed />);
    expect(rail().getAttribute('data-collapsed')).toBe('true');

    fireEvent.click(screen.getByRole('button', { name: 'Expand the sidebar' }));
    expect(rail().getAttribute('data-collapsed')).toBe('false');
    fireEvent.click(screen.getByRole('button', { name: 'Collapse the sidebar' }));
    expect(rail().getAttribute('data-collapsed')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'Expand the sidebar' }));
    expect(savedCollapsed()).toBe(false);

    view.rerender(<ErpSidebarHost defaultCollapsed={false} />);
    expect(rail().getAttribute('data-collapsed')).toBe('false');
    view.rerender(<ErpSidebarHost defaultCollapsed />);
    expect(rail().getAttribute('data-collapsed')).toBe('true');

    view.rerender(<ErpSidebarHost defaultCollapsed mobileOpen />);
    expect(rail().getAttribute('data-collapsed')).toBe('false');
  });

  it('focuses the mobile drawer and lets it handle Escape before page shortcuts', () => {
    window.history.replaceState(null, '', '/learn/courses');
    const close = vi.fn();
    const pageEscape = vi.fn();
    function PageEscape() {
      usePageKeys({ Escape: pageEscape });
      return null;
    }
    function Shell({ open }: { open: boolean }) {
      return (
        <>
          <button type="button" aria-controls="app-workspace-navigation">
            Open workspace navigation
          </button>
          <PageEscape />
          {open && (
            <ErpSidebarHost
              mobileOpen
              onCloseMobile={close}
              mobileFooter={<button type="button">Light theme</button>}
            />
          )}
        </>
      );
    }
    const view = render(<Shell open={false} />);
    const trigger = screen.getByRole('button', { name: 'Open workspace navigation' });
    trigger.focus();
    view.rerender(<Shell open />);
    const dialog = screen.getByRole('dialog', { name: 'Workspace navigation' });
    expect(document.activeElement).toBe(
      within(dialog).getByRole('button', { name: 'Close navigation menu' }),
    );
    expect(within(dialog).getByRole('button', { name: 'Light theme' })).toBeTruthy();
    const rail = screen.getByRole('complementary', { name: 'Workspace sidebar' });
    const link = within(rail).getAllByRole('link')[0]!;
    link.focus();
    fireEvent.keyDown(link, { key: 'Escape' });
    expect(pageEscape).not.toHaveBeenCalled();
    fireEvent(dialog, new Event('cancel', { cancelable: true }));
    expect(close).toHaveBeenCalledTimes(1);
    view.rerender(<Shell open={false} />);
    expect(document.activeElement).toBe(trigger);
  });

  it('sizes the skeleton collapsed on immersive pages', () => {
    const view = render(<ErpRailSkeleton defaultCollapsed />);
    const skeleton = view.container.querySelector<HTMLElement>('[data-erp-rail-skeleton]');
    expect(skeleton?.style.width).toBe('var(--studio-icon-rail-w, 3rem)');
  });

  it('moves focus to the persistent rail when the open drawer loses its phone trigger', async () => {
    window.history.replaceState(null, '', '/learn/courses');
    function Shell({ phone }: { phone: boolean }) {
      return (
        <>
          {phone && (
            <button type="button" aria-controls="app-workspace-navigation">
              Open workspace navigation
            </button>
          )}
          <ErpSidebarHost mobileOpen={phone} />
        </>
      );
    }
    const view = render(<Shell phone />);
    expect(document.activeElement).toBe(
      screen.getByRole('button', { name: 'Close navigation menu' }),
    );
    view.rerender(<Shell phone={false} />);
    await waitFor(() => {
      const rail = screen.getByRole('complementary', { name: 'Workspace sidebar' });
      expect(rail.contains(document.activeElement)).toBe(true);
    });
  });

  it('shows the quiet Linear ERP footer switcher on Tech Prep only when erp is enabled', async () => {
    const { DEFAULT_SITE_CONFIG } = await import('@/lib/siteConfig');
    const { SiteConfigContext } = await import('@/platform/config/siteConfigContext');
    window.history.replaceState(null, '', '/learn/courses');

    const { rerender } = render(
      <SiteConfigContext.Provider
        value={{
          config: {
            ...DEFAULT_SITE_CONFIG,
            featureFlags: { ...DEFAULT_SITE_CONFIG.featureFlags, erp: true },
          },
          loading: false,
          settled: true,
          error: null,
          fromRemote: false,
          configTrusted: true,
          refresh: async () => {},
        }}
      >
        <ErpSidebarContent collapsed={false} />
      </SiteConfigContext.Provider>,
    );
    expect(screen.getByRole('link', { name: 'Linear ERP' }).getAttribute('href')).toBe('/erp');

    rerender(
      <SiteConfigContext.Provider
        value={{
          config: {
            ...DEFAULT_SITE_CONFIG,
            featureFlags: { ...DEFAULT_SITE_CONFIG.featureFlags, erp: false },
          },
          loading: false,
          settled: true,
          error: null,
          fromRemote: false,
          configTrusted: true,
          refresh: async () => {},
        }}
      >
        <ErpSidebarContent collapsed={false} />
      </SiteConfigContext.Provider>,
    );
    expect(screen.queryByRole('link', { name: 'Linear ERP' })).toBeNull();
  });
});
