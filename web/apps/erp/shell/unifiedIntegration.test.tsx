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

  it('renders unified ErpSidebarContent for /learn/* routes without react-router basename lock-in', async () => {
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

    expect(screen.getByRole('navigation', { name: 'Workspace apps' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Show \d+ other apps?$/ }));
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

  it('gives guests a Sign in row and only native Learn and Jobs entries', () => {
    window.history.replaceState(null, '', '/learn/courses');
    navMock.guest = true;
    navMock.accountId = '';
    render(<ErpSidebarContent collapsed={false} />);

    expect(screen.queryByRole('link', { name: /Workspace:/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Sign in/ }));
    expect(navMock.openAuthDialog).toHaveBeenCalledWith({ source: 'erp-rail' });

    fireEvent.click(screen.getByRole('button', { name: /^Show \d+ other apps?$/ }));
    expect(screen.getByRole('link', { name: 'Linear Jobs' }).getAttribute('href')).toBe('/jobs');
    expect(screen.getByRole('link', { name: 'Learn Studio' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Résumé Parser' }).getAttribute('href')).toBe(
      '/jobs/resume-parser',
    );
    for (const erpOnly of ['Big O City', 'Docs library']) {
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
    ['/', 'page'],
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

  it("lists only the open app's category and keeps the other apps one click away", () => {
    window.history.replaceState(null, '', '/jobs/search');
    render(<ErpSidebarContent collapsed={false} />);
    const nav = screen.getByRole('navigation', { name: 'Workspace apps' });

    expect(within(nav).getByRole('link', { name: 'Linear Jobs' })).toBeTruthy();
    expect(within(nav).getByRole('link', { name: 'Find Jobs' })).toBeTruthy();
    expect(within(nav).queryByRole('link', { name: 'Learn Studio' })).toBeNull();
    expect(within(nav).queryByRole('button', { name: 'Learning' })).toBeNull();

    const toggle = within(nav).getByRole('button', { name: /^Show \d+ other apps?$/ });
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    fireEvent.click(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(toggle.getAttribute('aria-label')).toBe('Hide other apps');
    const learnStudio = within(nav).getByRole('link', { name: 'Learn Studio' });
    expect(
      within(nav).getByRole('button', { name: 'Career' }).compareDocumentPosition(learnStudio),
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);

    fireEvent.click(toggle);
    expect(within(nav).queryByRole('link', { name: 'Learn Studio' })).toBeNull();
  });

  it('finds screens of hidden apps from the rail search', () => {
    window.history.replaceState(null, '', '/jobs/search');
    render(<ErpSidebarContent collapsed={false} />);

    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'Learn Studio' } });
    expect(
      within(screen.getByRole('list', { name: 'Matching screens' })).getAllByRole('link', {
        name: /Learn Studio/,
      }).length,
    ).toBeGreaterThan(0);
  });

  it('lists every app off an app page or with the focus preference off', () => {
    window.history.replaceState(null, '', '/');
    const home = render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByRole('link', { name: 'Learn Studio' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Linear Jobs' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /other apps?$/ })).toBeNull();
    home.unmount();

    window.history.replaceState(null, '', '/jobs/search');
    act(() => updateErpPrefs((p) => ({ ...p, railFocus: false })));
    render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByRole('link', { name: 'Learn Studio' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /other apps?$/ })).toBeNull();
  });

  it('keeps the collapsed rail focused too, with the toggle as an icon button', () => {
    window.history.replaceState(null, '', '/jobs/search');
    render(<ErpSidebarContent collapsed />);
    expect(screen.queryByRole('link', { name: 'Learn Studio' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /^Show \d+ other apps?$/ }));
    expect(screen.getByRole('link', { name: 'Learn Studio' })).toBeTruthy();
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

  it("renders Learn's section under the Learning header, at the top when folded, never collapsed", () => {
    window.history.replaceState(null, '', '/learn/courses');
    const section = <p>Continue where you left off</p>;
    const view = render(<ErpSidebarContent collapsed={false} learnSection={section} />);

    const slot = screen
      .getByText('Continue where you left off')
      .closest('[data-erp-learn-section]');
    const learningHeader = screen.getByRole('button', { name: 'Learning' });
    expect(slot?.parentElement).toBe(learningHeader.parentElement);
    expect(learningHeader.compareDocumentPosition(slot as Node)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );

    act(() => updateErpPrefs((p) => withFoldToggled(p, 'Learning')));
    const nav = screen.getByRole('navigation', { name: 'Workspace apps' });
    const topSlot = within(nav).getByText('Continue where you left off');
    const home = within(nav).getByRole('link', { name: 'Home' });
    expect(topSlot.compareDocumentPosition(home)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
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
    expect(skeleton?.style.width).toBe('14.5rem');
    expect(skeleton?.getAttribute('aria-hidden')).toBe('true');

    act(() => updateErpPrefs((p) => ({ ...p, railCollapsed: true })));
    expect(skeleton?.style.width).toBe('3.5rem');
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
    expect(skeleton?.style.width).toBe('3.5rem');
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
});
