/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ErpWorkspaceSummary } from '@erp/platform/bridgeApi';
import type { ErpBootstrap } from '@erp-platform/api/client';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { isPersonalReady, PLATFORM_CATEGORIES, type PlatformModule } from '@linearbits/sdk';
import {
  readAppSidebarBehavior,
  resetAppSidebarPrefsForTests,
  setAppSidebarBehavior,
} from '@/shell/chrome';
import { publishErpWsStatus } from '@erp/hooks/erpEvents';
import {
  DEFAULT_ERP_PREFS,
  readErpPrefs,
  updateErpPrefs,
  withSidebarBehavior,
} from '@erp/hooks/useErpPrefs';
import { groupErpModules } from './moduleMenu';
import { ERP_MODULES } from './moduleRegistry';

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

vi.mock('./waitingApprovals', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./waitingApprovals')>()),
  useWaitingApprovals: () => [],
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
    useErpBootstrap: () => ({
      data: navMock.bootstrap,
      loading: false,
      error: null,
    }),
  };
});

import { WorkspaceGate } from './WorkspaceGate';
import { ErpHome } from './ErpHome';
import { ErpHeaderActions } from './ErpHeaderActions';
import { ErpSidebarContent, ErpSidebarHost } from './ErpSidebar';
import { ErpRailSkeleton } from './ErpRailSkeleton';
import { usePageKeys } from '@erp/components/pageKeys';

describe('Unified ERP shell integration', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    resetAppSidebarPrefsForTests();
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
    updateErpPrefs(() => DEFAULT_ERP_PREFS);
    localStorage.clear();
    resetAppSidebarPrefsForTests();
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

  it('allows signed-in users with zero company ERP workspaces past WorkspaceGate with standalone access', () => {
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

  it('auto-opens primary company workspace even if a legacy personal entry is stored', () => {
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

    window.localStorage.setItem(
      'linear-erp:workspace:v1',
      JSON.stringify({ tenantId: '__personal__', padUserId: 'user-1' }),
    );
    render(
      <MemoryRouter initialEntries={['/']}>
        <WorkspaceGate>
          <div>Unified ERP Shell</div>
        </WorkspaceGate>
      </MemoryRouter>,
    );
    expect(navMock.open).toHaveBeenCalledWith({
      tenantId: 't-1',
      companyId: 'c-1',
    });
  });

  it('renders ERP onboarding and ERP standalone modules without Learn or Jobs on tenantless ErpHome', () => {
    window.history.replaceState(null, '', '/erp/workspace');
    render(
      <MemoryRouter initialEntries={['/erp/workspace']}>
        <ErpHome />
      </MemoryRouter>,
    );

    expect(screen.getByText(/Workspace setup/i)).toBeTruthy();
    expect(screen.queryByText(/Personal & Learning Mode/i)).toBeNull();
    expect(screen.queryByRole('link', { name: /^LinearBits Learn\b/i })).toBeNull();
    expect(screen.queryByRole('link', { name: /^Company site\b/i })).toBeNull();
    expect(screen.queryByRole('link', { name: /^Games\b/i })).toBeNull();
    const docsLink = screen.getByRole('link', { name: /^Docs library\b/i });
    fireEvent.click(docsLink);
    expect(navMock.navigateToAppUrl).not.toHaveBeenCalled();
  });

  it('keeps the company selector out of the ERP sidebar rail (moved to header)', () => {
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
    expect(screen.queryByRole('combobox', { name: 'Company' })).toBeNull();
    expect(screen.queryByRole('link', { name: /Switch workspace/ })).toBeNull();
  });

  it('filters ERP screens and resets search when Escape is pressed', () => {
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
    render(<ErpSidebarContent collapsed={false} />);
    const search = screen.getByLabelText<HTMLInputElement>('Find a screen');
    fireEvent.change(search, { target: { value: 'no matching screens' } });
    expect(screen.getByRole('status').textContent).toContain('no matching screens');
    fireEvent.keyDown(search, { key: 'Escape' });
    expect(search.value).toBe('');
  });

  it('renders context-aware Tech Prep navigation on /learn/* without ProductSwitcher', () => {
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
    expect(screen.queryByRole('link', { name: 'Find jobs' })).toBeNull();
    expect(screen.queryByRole('button', { name: /Switch product/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /Jump to/ })).toBeNull();
  });

  it.each([
    ['/learn', 'c', '/learn/map'],
    ['/jobs/search', 'f', '/jobs/search'],
    ['/jobs', 't', '/jobs/settings'],
  ])('gives every rail row on %s its own g shortcut', (path, key, href) => {
    window.history.replaceState(null, '', path);
    render(<ErpSidebarContent collapsed={false} />);
    fireEvent.keyDown(document.body, { key: 'g' });
    const keys = within(screen.getByRole('status'))
      .getAllByText(/^[a-z]$/i)
      .map((node) => node.textContent!.toLowerCase())
      .filter((letter) => letter !== 'g');
    expect(keys.length).toBeGreaterThan(5);
    expect(new Set(keys).size).toBe(keys.length);
    fireEvent.keyDown(document.body, { key });
    expect(navMock.navigateToAppUrl).toHaveBeenCalledWith(href);
  });

  it('keeps workspace navigation and screen filtering in the ERP rail across account states', () => {
    window.history.replaceState(null, '', '/erp/workspace');
    navMock.canLaunchPlatformAdmin = true;
    const { rerender } = render(<ErpSidebarContent collapsed={false} />);
    const rail = within(screen.getByRole('navigation', { name: 'Workspace apps' }));
    expect(rail.getByRole('link', { name: 'Home' }).getAttribute('aria-current')).toBe('page');
    expect(rail.queryByRole('link', { name: 'Apps' })).toBeNull();
    expect(rail.getByRole('link', { name: 'Platform Admin' }).getAttribute('href')).toBe(
      '/admin/erp',
    );
    expect(screen.getByRole('searchbox', { name: 'Find a screen' })).toBeTruthy();
    navMock.guest = true;
    navMock.accountId = '';
    rerender(<ErpSidebarContent collapsed={false} />);
    expect(screen.queryByRole('button', { name: 'Sign in' })).toBeNull();
    expect(screen.queryByRole('link', { name: /Switch workspace/ })).toBeNull();
  });

  it('gives guests a Sign in row and keeps Tech Prep scoped without ProductSwitcher', () => {
    window.history.replaceState(null, '', '/learn/courses');
    navMock.guest = true;
    navMock.accountId = '';
    render(<ErpSidebarContent collapsed={false} />);

    expect(screen.queryByRole('link', { name: /Workspace:/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Sign in/ }));
    expect(navMock.openAuthDialog).toHaveBeenCalledWith({ source: 'erp-rail' });

    expect(screen.getByRole('link', { name: 'Full-Stack Hub' }).getAttribute('href')).toBe(
      '/learn/tech',
    );
    expect(screen.getByRole('link', { name: 'DSA & Coding' }).getAttribute('href')).toBe(
      '/learn/studio',
    );
    for (const crossMode of ['Sales', 'Finance', 'Docs library', 'Linear Jobs']) {
      expect(screen.queryByRole('link', { name: crossMode })).toBeNull();
    }
    const hrefs = screen.getAllByRole('link').map((a) => a.getAttribute('href') ?? '');
    expect(hrefs.filter((href) => href === '/erp' || href.startsWith('/erp/'))).toEqual([]);
    expect(screen.queryByRole('button', { name: /Switch product/ })).toBeNull();
  });

  it('keeps the Jobs menu on any /jobs page while link highlighting stays exact', () => {
    window.history.replaceState(null, '', '/jobs/settings');
    render(<ErpSidebarContent collapsed={false} />);

    expect(screen.getByRole('link', { name: 'Find jobs' }).getAttribute('href')).toBe(
      '/jobs/search',
    );
    expect(screen.getByRole('link', { name: 'Home' }).getAttribute('aria-current')).toBeNull();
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

  it('keeps Career navigation focused on /jobs/* without dumping Tech Prep tracks inline', () => {
    window.history.replaceState(null, '', '/jobs/search');
    render(<ErpSidebarContent collapsed={false} />);
    const nav = screen.getByRole('navigation', { name: 'Career navigation' });

    const links = within(nav)
      .getAllByRole('link')
      .map((link) => link.getAttribute('href'))
      .filter((href) => href?.startsWith('/jobs'));
    expect(links).toEqual([
      '/jobs',
      '/jobs/pipeline',
      '/jobs/search',
      '/jobs/resumes',
      '/jobs/employer',
    ]);
    expect(within(nav).getByRole('link', { name: 'Find jobs' })).toBeTruthy();
    expect(within(nav).getByRole('link', { name: 'Apply Kit' })).toBeTruthy();
    expect(within(nav).queryByRole('link', { name: 'DSA & Coding' })).toBeNull();
    expect(within(nav).queryByRole('button', { name: /^Show \d+ other apps?$/ })).toBeNull();
  });

  it.each([
    ['/jobs/settings', 'Career navigation'],
    ['/learn/map', 'Tech Prep navigation'],
  ])('renders the active product nav landmark on %s', (path, navName) => {
    window.history.replaceState(null, '', path);
    render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByRole('navigation', { name: navName })).toBeTruthy();
  });

  it('keeps ERP focus preference working inside /erp workspace routes without Tech Prep clutter', () => {
    window.history.replaceState(null, '', '/erp/apps');
    const erpHome = render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByRole('link', { name: 'Home' }).getAttribute('href')).toBe('/erp/workspace');
    expect(screen.queryByRole('button', { name: /Switch product/ })).toBeNull();
    expect(screen.queryByRole('link', { name: /Switch workspace/ })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Tech Prep' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Learn Studio' })).toBeNull();
    erpHome.unmount();

    window.history.replaceState(null, '', '/erp/workspace');
    act(() => updateErpPrefs((p) => ({ ...p, railFocus: false })));
    render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByRole('link', { name: 'Docs library' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /other apps?$/ })).toBeNull();
  });

  it('keeps active product tracks accessible in collapsed icon-rail mode too', () => {
    window.history.replaceState(null, '', '/jobs/search');
    const jobsView = render(<ErpSidebarContent collapsed />);
    expect(screen.getByRole('link', { name: 'Find jobs' })).toBeTruthy();
    jobsView.unmount();

    window.history.replaceState(null, '', '/learn/map');
    render(<ErpSidebarContent collapsed />);
    expect(screen.getByRole('link', { name: 'DSA & Coding' })).toBeTruthy();
  });

  it('keeps product switching out of Tech Prep sidebar rail (owned by header 9-dots launcher)', () => {
    window.history.replaceState(null, '', '/learn/courses');
    navMock.canOpenAdmin = true;
    navMock.canLaunchPlatformAdmin = true;
    render(<ErpSidebarContent collapsed={false} />);
    expect(screen.queryByRole('button', { name: /Switch product/ })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Admin console' })).toBeNull();
  });

  it('provides an inline area filter on the Jobs rail without a Jump button', () => {
    window.history.replaceState(null, '', '/jobs/search');
    render(<ErpSidebarContent collapsed={false} />);
    expect(screen.queryByRole('button', { name: /Jump to/ })).toBeNull();
    const filter = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Filter areas' });
    fireEvent.change(filter, { target: { value: 'hiring' } });
    expect(screen.getByRole('link', { name: 'Hiring' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Pipeline' })).toBeNull();
    fireEvent.change(filter, { target: { value: 'zzz-none' } });
    expect(screen.getByRole('status').textContent).toContain('zzz-none');
  });

  it("renders Learn's section inside the Tech Prep navigation and hides it when collapsed", () => {
    window.history.replaceState(null, '', '/learn/courses');
    const section = <p>Continue where you left off</p>;
    const view = render(<ErpSidebarContent collapsed={false} learnSection={section} />);

    const slot = screen
      .getByText('Continue where you left off')
      .closest('[data-erp-learn-section]');
    const nav = screen.getByRole('navigation', {
      name: 'Tech Prep navigation',
    });
    expect(slot).toBeTruthy();
    expect(nav.contains(slot as Node)).toBe(true);
    view.unmount();

    render(<ErpSidebarContent collapsed learnSection={section} />);
    expect(screen.queryByText('Continue where you left off')).toBeNull();
  });

  it('keeps search and sign-in in the header while preserving the drawer search shortcut', () => {
    window.history.replaceState(null, '', '/learn/courses');
    navMock.guest = true;
    navMock.accountId = '';
    const desktop = render(<ErpSidebarHost />);
    expect(screen.queryByRole('button', { name: /Jump to/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /Sign in/ })).toBeNull();
    desktop.unmount();

    render(<ErpSidebarHost mobileOpen />);
    expect(screen.queryByRole('button', { name: /Jump to|Sign in/ })).toBeNull();
    fireEvent.keyDown(screen.getByRole('dialog', { name: 'Workspace navigation' }), {
      key: 'k',
      ctrlKey: true,
    });
    expect(navMock.openGlobalSearch).toHaveBeenCalledTimes(1);
  });

  it('holds the rail width with a skeleton matching the saved SidebarBehavior', () => {
    const view = render(<ErpRailSkeleton />);
    const skeleton = view.container.querySelector<HTMLElement>('[data-erp-rail-skeleton]');
    // Default is Expand on hover -> reserves only the 48px icon rail.
    expect(skeleton?.style.width).toBe('var(--studio-icon-rail-w, 3rem)');
    expect(skeleton?.getAttribute('aria-hidden')).toBe('true');

    act(() => updateErpPrefs((p) => withSidebarBehavior(p, 'open')));
    expect(skeleton?.style.width).toBe('var(--studio-rail-w, 13.5rem)');

    act(() => updateErpPrefs((p) => withSidebarBehavior(p, 'closed')));
    expect(skeleton?.style.width).toBe('var(--studio-icon-rail-w, 3rem)');
    view.unmount();

    const drawer = render(<ErpRailSkeleton mobileOpen />);
    expect(drawer.container.querySelector('[data-erp-rail-skeleton]')).toBeNull();
  });

  it('auto-collapses pinned Expanded mode on immersive pages via Supabase Sidebar control without mutating saved pref', () => {
    window.history.replaceState(null, '', '/learn/courses');
    setAppSidebarBehavior('open');
    updateErpPrefs((p) => withSidebarBehavior(p, 'open'));
    const rail = () => screen.getByRole('complementary', { name: 'Workspace sidebar' });

    const view = render(<ErpSidebarHost defaultCollapsed />);
    expect(rail().getAttribute('data-collapsed')).toBe('true');
    expect(rail().getAttribute('data-behavior')).toBe('expandable');

    // Bottom Supabase Sidebar control shows Expanded is saved but auto-collapsed on this view.
    fireEvent.click(screen.getByRole('button', { name: 'Sidebar control' }));
    expect(screen.getByText('Auto-collapsed on this view')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Sidebar control' }));

    // Leaving the immersive page restores pinned Expanded seamlessly.
    view.rerender(<ErpSidebarHost defaultCollapsed={false} />);
    expect(rail().getAttribute('data-collapsed')).toBe('false');
    expect(rail().getAttribute('data-behavior')).toBe('open');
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
          <button tabIndex={0} type="button" aria-controls="app-workspace-navigation">
            Open workspace navigation
          </button>
          <PageEscape />
          {open && (
            <ErpSidebarHost
              mobileOpen
              onCloseMobile={close}
              mobileFooter={
                <button tabIndex={0} type="button">
                  Light theme
                </button>
              }
            />
          )}
        </>
      );
    }
    const view = render(<Shell open={false} />);
    const trigger = screen.getByRole('button', {
      name: 'Open workspace navigation',
    });
    trigger.focus();
    view.rerender(<Shell open />);
    const dialog = screen.getByRole('dialog', { name: 'Workspace navigation' });
    expect(document.activeElement).toBe(
      within(dialog).getByRole('button', { name: 'Close navigation menu' }),
    );
    expect(within(dialog).getByRole('button', { name: 'Light theme' })).toBeTruthy();
    const rail = screen.getByRole('complementary', {
      name: 'Workspace sidebar',
    });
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
            <button tabIndex={0} type="button" aria-controls="app-workspace-navigation">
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
      const rail = screen.getByRole('complementary', {
        name: 'Workspace sidebar',
      });
      expect(rail.contains(document.activeElement)).toBe(true);
    });
  });

  it('keeps ProductSwitcher off Tech Prep even when erp is enabled', async () => {
    const { DEFAULT_SITE_CONFIG } = await import('@/lib/siteConfig');
    const { SiteConfigContext } = await import('@/platform/config/siteConfigContext');
    window.history.replaceState(null, '', '/learn/courses');

    render(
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
    expect(screen.queryByRole('button', { name: /Switch product/ })).toBeNull();
  });

  it('surfaces Keyboard shortcuts in the ERP Help popover and omits Theme', () => {
    window.history.replaceState(null, '', '/erp/workspace');
    const onShortcuts = vi.fn();
    window.addEventListener('lb:erp:open-shortcuts', onShortcuts);
    try {
      render(<ErpSidebarContent collapsed={false} />);
      fireEvent.click(screen.getByRole('button', { name: 'Help & support' }));
      const menu = within(screen.getByRole('menu', { name: 'Help & support' }));
      expect(menu.queryByRole('menuitem', { name: /theme/i })).toBeNull();
      fireEvent.click(menu.getByRole('menuitem', { name: 'Keyboard shortcuts' }));
      expect(onShortcuts).toHaveBeenCalledOnce();
    } finally {
      window.removeEventListener('lb:erp:open-shortcuts', onShortcuts);
    }
  });

  it('previews screens without navigating, keeps the active app first and separates records', () => {
    navMock.workspaces = [{ tenantId: 't1' } as ErpWorkspaceSummary];
    window.history.replaceState(null, '', '/erp/sales/promising');
    render(<ErpSidebarContent collapsed={false} />);
    const nav = within(screen.getByRole('navigation', { name: 'Workspace apps' }));
    expect(nav.getByRole('link', { name: 'Order promising' }).getAttribute('aria-current')).toBe(
      'page',
    );
    const records = nav.getByRole('button', { name: 'Records' });
    fireEvent.click(records);
    expect(records.getAttribute('aria-expanded')).toBe('false');
    expect(nav.queryByRole('link', { name: 'Sales orders' })).toBeNull();
    fireEvent.click(records);
    expect(nav.getByRole('link', { name: 'Sales orders' })).toBeTruthy();
    fireEvent.click(nav.getByRole('button', { name: 'Expand Point of sale screens' }));
    expect(nav.queryByRole('link', { name: 'Sales orders' })).toBeNull();
    expect(
      nav
        .getByRole('button', { name: 'Collapse Point of sale screens' })
        .getAttribute('aria-expanded'),
    ).toBe('true');
    expect(navMock.navigateToAppUrl).not.toHaveBeenCalled();
    fireEvent.click(nav.getByRole('button', { name: 'Expand Sales screens' }));
    fireEvent.click(nav.getByRole('button', { name: 'More in Sales' }));
    expect(nav.getByRole('link', { name: 'Order promising' })).toBeTruthy();
    expect(nav.queryByRole('link', { name: 'Point of sale' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Collapse all app categories' }));
    expect(nav.queryByRole('link', { name: 'Order promising' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Expand all app categories' }));
    expect(nav.getByRole('link', { name: 'Order promising' })).toBeTruthy();
  });

  it('shows a result count, supports arrow navigation and restores the screen filter on clear', () => {
    navMock.workspaces = [{ tenantId: 't1' } as ErpWorkspaceSummary];
    window.history.replaceState(null, '', '/erp/workspace');
    render(<ErpSidebarContent collapsed={false} />);
    const input = screen.getByRole('searchbox', { name: 'Find a screen' });
    fireEvent.change(input, { target: { value: 'Order promising' } });
    expect(screen.getByRole('status').textContent).toBe('1 match');
    fireEvent.keyDown(input, { key: 'ArrowDown' });
    expect(document.activeElement?.getAttribute('href')).toBe('/erp/sales/promising');
    fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    expect(document.activeElement).toBe(input);
    fireEvent.change(input, { target: { value: 'nonexistent screen' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(document.activeElement).toBe(input);
    expect(screen.queryByRole('list', { name: 'Matching screens' })).toBeNull();
  });

  it('keeps the g jump hint in the expanded rail and recent screens in the header', () => {
    window.history.replaceState(null, '', '/erp/workspace');
    act(() =>
      updateErpPrefs((p) => ({
        ...p,
        recents: {
          ...p.recents,
          personal: [{ path: '/sales/orders', label: 'Orders', moduleId: 'sales' }],
        },
      })),
    );
    const onKeyDown = vi.fn();
    window.addEventListener('keydown', onKeyDown);
    try {
      render(<ErpSidebarContent collapsed={false} />);
      expect(screen.queryByRole('list', { name: 'Recent screens' })).toBeNull();
      expect(screen.queryByRole('button', { name: 'Recent screens' })).toBeNull();
      expect(screen.getByRole('button', { name: 'Open keyboard jump hints' })).toBeTruthy();
      fireEvent.click(screen.getByRole('button', { name: 'Open keyboard jump hints' }));
      expect(onKeyDown).toHaveBeenCalled();
    } finally {
      window.removeEventListener('keydown', onKeyDown);
    }
  });

  it('reconciles migrated legacy ERP rail prefs and offline Settings changes on mount', async () => {
    window.history.replaceState(null, '', '/learn');
    // Case 1: existing user had ERP rail collapsed before appSidebarPrefs stored behavior.
    updateErpPrefs(() => withSidebarBehavior(DEFAULT_ERP_PREFS, 'closed'));
    const first = render(<ErpSidebarHost />);
    await waitFor(() => {
      expect(readAppSidebarBehavior()).toBe('closed');
    });
    expect(
      screen
        .getByRole('complementary', { name: 'Workspace sidebar' })
        .getAttribute('data-behavior'),
    ).toBe('closed');
    first.unmount();

    // Case 2: user changes Sidebar control in Settings while ErpSidebarHost is unmounted.
    setAppSidebarBehavior('open');
    const second = render(<ErpSidebarHost />);
    await waitFor(() => {
      expect(readErpPrefs().sidebarBehavior).toBe('open');
    });
    expect(
      screen
        .getByRole('complementary', { name: 'Workspace sidebar' })
        .getAttribute('data-behavior'),
    ).toBe('open');
    second.unmount();

    // Skeleton matches the explicit Settings choice on next paint before host mounts.
    const skeletonView = render(<ErpRailSkeleton />);
    const skeleton = skeletonView.container.querySelector<HTMLElement>('[data-erp-rail-skeleton]');
    expect(skeleton?.style.width).toBe('var(--studio-rail-w, 13.5rem)');
  });

  it.each([
    ['/learn', 'Dashboard'],
    ['/learn/map', 'Courses'],
    ['/learn/map/design', 'System Design'],
    ['/learn/plans?practiceView=companies', 'Company Prep'],
    ['/learn/plans?company=google', 'Company Prep'],
    ['/learn/plans', 'Company Prep'],
    ['/learn/plans?practiceView=sets', 'Plans'],
    ['/learn/plans?practiceView=sessions', 'Plans'],
    ['/learn/plans/plan-123', 'Plans'],
    ['/learn/dojo/duel', 'Game Dojos'],
    ['/learn/memory/rooms', 'Memory System'],
    ['/learn/memory/code-to-pattern', 'Memory System'],
    ['/learn/scratch', 'My Scratch'],
    ['/learn/analytics', 'Analytics'],
  ])('lights exactly one Tech Prep row at %s', (url, label) => {
    window.history.replaceState(null, '', url);
    render(<ErpSidebarContent collapsed={false} />);
    const nav = screen.getByRole('navigation', { name: 'Tech Prep navigation' });
    const current = within(nav)
      .getAllByRole('link')
      .filter((link) => link.getAttribute('aria-current') === 'page');
    expect(current.map((link) => link.textContent)).toEqual([label]);
  });

  it('keeps pages that need an account out of a guest rail', () => {
    navMock.guest = true;
    window.history.replaceState(null, '', '/learn');
    render(<ErpSidebarContent collapsed={false} />);
    for (const name of ['My Scratch', 'Analytics']) {
      expect(screen.queryByRole('link', { name })).toBeNull();
    }
    expect(screen.getByRole('link', { name: 'Certifications' })).toBeTruthy();
  });

  it('keeps live status in the rail and filters current, pinned and duplicate screens from header history', async () => {
    try {
      connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'user-1');
      navMock.bootstrap = { permissions: null, enabledModules: new Set(['sales']) } as ErpBootstrap;
      navMock.workspaces = [
        {
          tenantId: 't1',
          tenantName: 'Acme',
          role: 'owner',
          defaultCompanyId: 'c1',
          companies: [{ id: 'c1', name: 'Main Co', currency: 'USD' }],
        } as unknown as ErpWorkspaceSummary,
      ];
      updateErpPrefs((prev) => ({
        ...prev,
        pinned: {
          ...prev.pinned,
          t1: [{ path: '/erp/sales/orders', label: 'Sales orders', moduleId: 'sales' }],
        },
        recents: {
          ...prev.recents,
          t1: [
            { path: '/sales/orders', label: 'Sales orders', moduleId: 'sales' },
            { path: '/erp/sales/quotes', label: 'Quotations', moduleId: 'sales' },
            { path: '/erp/sales/invoices', label: 'Invoices', moduleId: 'sales' },
            { path: '/sales/invoices/', label: 'Invoices dup', moduleId: 'sales' },
          ],
        },
      }));
      window.history.replaceState(null, '', '/erp/sales/quotes');

      render(<ErpSidebarContent collapsed={false} />);
      expect(screen.getByLabelText('Live sync connected')).toBeTruthy();
      act(() => publishErpWsStatus(false));
      expect(screen.getByLabelText('Live sync reconnecting')).toBeTruthy();

      expect(await screen.findByRole('list', { name: 'Pinned screens' })).toBeTruthy();
      expect(screen.queryByRole('list', { name: 'Recent screens' })).toBeNull();
      render(<ErpHeaderActions />);
      fireEvent.click(screen.getByRole('button', { name: 'Recent screens' }));
      const history = within(screen.getByRole('menu', { name: 'Recent screens' }));
      expect(history.getAllByRole('menuitem')).toHaveLength(1);
      fireEvent.click(history.getByRole('menuitem', { name: /Invoices/ }));
      expect(navMock.navigateToAppUrl).toHaveBeenCalledWith('/erp/sales/invoices');
      expect(screen.queryByRole('menu', { name: 'Recent screens' })).toBeNull();
    } finally {
      act(() => publishErpWsStatus(true));
    }
  });
});
