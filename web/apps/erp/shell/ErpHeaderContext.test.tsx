/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpHeaderContext, ErpMobileCompanyPicker } from './ErpHeaderContext';

const state = vi.hoisted(() => ({
  pathname: '/erp/workspace',
  mobile: false,
  status: 'ready' as 'ready' | 'unselected',
  tenantId: 't-1',
  companyId: 'c-1',
  companies: [
    { id: 'c-1', name: 'Noor Shop' },
    { id: 'c-2', name: 'Totsy Joy' },
  ],
  workspaces: [
    {
      tenantId: 't-1',
      tenantName: 'LinearBits',
      defaultCompanyId: 'c-1',
      companies: [{ id: 'c-1', name: 'Noor Shop' }],
    },
    {
      tenantId: 't-2',
      tenantName: 'Acme Corp',
      defaultCompanyId: 'c-9',
      companies: [{ id: 'c-9', name: 'Acme US' }],
    },
  ],
}));

const openWorkspace = vi.hoisted(() => vi.fn());
const navigateToAppUrl = vi.hoisted(() => vi.fn());

vi.mock('@/lib/navigation/useAppLocation', () => ({ useAppPathname: () => state.pathname }));
vi.mock('@/lib/utils/useMediaQuery', () => ({ useIsMobile: () => state.mobile }));
vi.mock('@/lib/navigation/appRoute', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/navigation/appRoute')>()),
  navigateToAppUrl,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpSession: () =>
    state.status === 'ready'
      ? { status: 'ready', selection: { tenantId: state.tenantId, companyId: state.companyId } }
      : { status: 'unselected' },
  useErpBootstrap: () => ({
    data: { companyId: state.companyId, companies: state.companies },
  }),
  useErpCompany: () => state.companies.find((c) => c.id === state.companyId),
}));
vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({
    isGuest: false,
    canViewModule: () => true,
    canViewPage: () => true,
  }),
}));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpWorkspaces: () => ({
    data: { workspaces: state.workspaces },
    open: openWorkspace,
  }),
  useErpCurrentWorkspace: () => state.workspaces.find((w) => w.tenantId === state.tenantId),
}));

beforeEach(() => {
  state.pathname = '/erp/workspace';
  state.mobile = false;
  state.status = 'ready';
  state.tenantId = 't-1';
  state.companyId = 'c-1';
  state.companies = [
    { id: 'c-1', name: 'Noor Shop' },
    { id: 'c-2', name: 'Totsy Joy' },
  ];
  openWorkspace.mockClear();
  navigateToAppUrl.mockClear();
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  window.localStorage.clear();
});

describe('ErpHeaderContext', () => {
  it('renders calm Linear ERP / Workspaces breadcrumb without pickers on the directory route', () => {
    render(<ErpHeaderContext isWorkspacesDirectory />);
    const nav = screen.getByRole('navigation', { name: 'Breadcrumb' });
    expect(nav.textContent).toContain('Linear ERP');
    expect(within(nav).getByText('Workspaces').getAttribute('aria-current')).toBe('page');
    expect(screen.queryByRole('button', { name: /Switch workspace/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /Switch company/ })).toBeNull();
  });

  it('marks Apps as the current breadcrumb on the launcher', () => {
    state.pathname = '/erp/apps';
    render(<ErpHeaderContext isWorkspacesDirectory={false} />);
    const nav = screen.getByRole('navigation', { name: 'Workspace breadcrumb' });
    const apps = within(nav).getByRole('link', { name: 'Apps' });
    expect(apps.getAttribute('href')).toBe('/erp/apps');
    expect(apps.getAttribute('aria-current')).toBe('page');
  });

  it('switches workspace and company from slash-separated breadcrumb pickers', () => {
    render(<ErpHeaderContext isWorkspacesDirectory={false} />);

    fireEvent.click(screen.getByRole('button', { name: /Workspace: LinearBits/ }));
    const wsMenu = within(screen.getByRole('menu', { name: 'Switch workspace' }));
    expect(
      wsMenu.getByRole('menuitemradio', { name: /LinearBits/ }).getAttribute('aria-checked'),
    ).toBe('true');
    fireEvent.click(wsMenu.getByRole('menuitemradio', { name: /Acme Corp/ }));
    expect(openWorkspace).toHaveBeenCalledWith({ tenantId: 't-2', companyId: 'c-9' });
    expect(navigateToAppUrl).toHaveBeenCalledWith('/erp/workspace');

    fireEvent.click(screen.getByRole('button', { name: /Company: Noor Shop/ }));
    const coMenu = within(screen.getByRole('menu', { name: 'Switch company' }));
    expect(
      coMenu.getByRole('menuitemradio', { name: /Noor Shop/ }).getAttribute('aria-checked'),
    ).toBe('true');
    fireEvent.click(coMenu.getByRole('menuitemradio', { name: /Totsy Joy/ }));
    expect(openWorkspace).toHaveBeenCalledWith({ tenantId: 't-1', companyId: 'c-2' });
  });

  it('omits the company picker when only one company exists', () => {
    state.companies = [{ id: 'c-1', name: 'Noor Shop' }];
    render(<ErpHeaderContext isWorkspacesDirectory={false} />);
    expect(screen.getByRole('button', { name: /Workspace: LinearBits/ })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Switch company/ })).toBeNull();
  });

  it('collapses desktop breadcrumb pickers on mobile and switches company via drawer select', () => {
    state.mobile = true;
    const onSelected = vi.fn();
    render(
      <>
        <ErpHeaderContext isWorkspacesDirectory={false} />
        <ErpMobileCompanyPicker onSelected={onSelected} />
      </>,
    );
    expect(screen.getByRole('button', { name: /Workspace: LinearBits/ })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Switch company/ })).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Company' }), {
      target: { value: 'c-2' },
    });
    expect(openWorkspace).toHaveBeenCalledWith({ tenantId: 't-1', companyId: 'c-2' });
    expect(onSelected).toHaveBeenCalledOnce();
  });

  it('shows the active screen as the terminal breadcrumb crumb and toggles pinning', () => {
    state.pathname = '/erp/sales/orders';
    render(<ErpHeaderContext isWorkspacesDirectory={false} />);
    const nav = screen.getByRole('navigation', { name: 'Workspace breadcrumb' });
    expect(within(nav).getByRole('link', { name: 'Sales' })).toBeTruthy();
    expect(within(nav).getByText('Sales orders').closest('[aria-current="page"]')).toBeTruthy();
    const pin = within(nav).getByRole('button', { name: 'Pin Sales orders to sidebar' });
    expect(pin.getAttribute('aria-pressed')).toBe('false');
    fireEvent.click(pin);
    expect(
      within(nav)
        .getByRole('button', { name: 'Unpin Sales orders from sidebar' })
        .getAttribute('aria-pressed'),
    ).toBe('true');
    // Unpin back so subsequent tests start clean.
    fireEvent.click(within(nav).getByRole('button', { name: 'Unpin Sales orders from sidebar' }));
  });
});
