/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetAppSidebarPrefsForTests, setAppSidebarBehavior } from '@/shell/chrome';
import { AppHeaderProvider, useAppHeaderActionHostRefs } from '@/shell/AppHeaderContext';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpLayout } from './ErpLayout';
import { ErpSidebarContent } from './ErpSidebarContent';
import { ErpSidebarHost } from './ErpSidebarHost';

const state = vi.hoisted(() => ({
  pathname: '/erp/workspaces',
  canLaunchPlatformAdmin: true,
  canOpenAdmin: false,
  autoCollapsedSeen: [] as boolean[],
  captureSidebarProps: false,
}));

vi.mock('@/lib/navigation/useAppLocation', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/navigation/useAppLocation')>();
  return {
    ...actual,
    useAppPathname: () => state.pathname,
  };
});

vi.mock('./ErpHeaderActions', () => ({
  ErpHeaderActions: () => <div data-testid="erp-header-actions" />,
}));

vi.mock('@erp/hooks/useErpHost', () => ({ usePlatformHostValue: () => ({}) }));
vi.mock('@erp/platform/wsClient', () => ({ connectErpWebSocket: vi.fn() }));
vi.mock('@erp-platform/api/platformApi', () => ({ fetchActiveAnnouncements: vi.fn() }));
vi.mock('@erp/hooks/useAutoWorkspaceConnect', () => ({
  useAutoWorkspaceConnect: () => undefined,
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'loading' }),
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => true,
  useErpCompany: () => undefined,
}));

vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({
    isGuest: false,
    canOpenAdmin: state.canOpenAdmin,
    canViewModule: () => true,
    canViewPage: () => true,
  }),
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpWorkspaces: () => ({
    data: {
      workspaces: [],
      invitations: [],
      canCreateWorkspace: false,
      canLaunchPlatformAdmin: state.canLaunchPlatformAdmin,
      moduleCount: 0,
    },
  }),
  useErpCurrentWorkspace: () => undefined,
}));

vi.mock('./ErpRailSkeleton', () => ({
  ERP_RAIL_EXPANDED_W: '13.5rem',
  useCompactErpRail: () => false,
}));

vi.mock('./ErpSidebarContent', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./ErpSidebarContent')>();
  return {
    ErpSidebarContent: (props: Parameters<typeof actual.ErpSidebarContent>[0]) => {
      if (state.captureSidebarProps) {
        state.autoCollapsedSeen.push(Boolean(props.autoCollapsed));
      }
      return actual.ErpSidebarContent(props);
    },
  };
});

function HeaderHostSlot() {
  const { setActionsHost } = useAppHeaderActionHostRefs();
  return <div ref={setActionsHost} data-testid="header-slot" />;
}

beforeEach(() => {
  state.pathname = '/erp/workspaces';
  state.canLaunchPlatformAdmin = true;
  state.canOpenAdmin = false;
  state.autoCollapsedSeen = [];
  state.captureSidebarProps = false;
  window.history.replaceState({}, '', '/erp/workspaces');
  window.localStorage.clear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  resetAppSidebarPrefsForTests();
});

afterEach(() => {
  cleanup();
});

describe('ERP workspace directory chrome', () => {
  it('omits ErpHeaderActions on /erp/workspaces and mounts them inside workspace routes', () => {
    const view = render(
      <AppHeaderProvider>
        <HeaderHostSlot />
        <ErpLayout>
          <p>Directory</p>
        </ErpLayout>
      </AppHeaderProvider>,
    );
    expect(screen.queryByTestId('erp-header-actions')).toBeNull();
    view.unmount();

    state.pathname = '/erp/sales/orders';
    render(
      <AppHeaderProvider>
        <HeaderHostSlot />
        <ErpLayout>
          <p>Orders</p>
        </ErpLayout>
      </AppHeaderProvider>,
    );
    expect(screen.getByTestId('erp-header-actions')).toBeTruthy();
  });

  it('renders clean directory links instead of record modules on /erp/workspaces', () => {
    render(<ErpSidebarContent collapsed={false} />);
    expect(screen.getByRole('link', { name: 'Home' }).getAttribute('href')).toBe('/erp/workspace');
    expect(screen.getByRole('link', { name: 'Workspaces' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Product site' }).getAttribute('href')).toBe(
      '/erp/site',
    );
    expect(screen.getByRole('link', { name: 'Platform Admin' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Switch product/ })).toBeNull();
    expect(screen.queryByPlaceholderText('Filter screens…')).toBeNull();
    expect(screen.queryByRole('link', { name: 'Customers' })).toBeNull();
  });

  it('auto-collapses ErpSidebarHost on /erp/workspaces even when user preference is open', () => {
    setAppSidebarBehavior('open');
    state.captureSidebarProps = true;

    const first = render(<ErpSidebarHost />);
    expect(state.autoCollapsedSeen.some(Boolean)).toBe(true);
    first.unmount();

    state.autoCollapsedSeen = [];
    state.pathname = '/erp/sales/orders';
    window.history.replaceState({}, '', '/erp/sales/orders');
    render(<ErpSidebarHost />);
    expect(state.autoCollapsedSeen.every((v) => !v)).toBe(true);
  });
});
