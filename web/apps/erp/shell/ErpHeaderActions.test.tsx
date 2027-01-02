/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpHeaderActions } from './ErpHeaderActions';
import type { WaitingApprovals } from './waitingApprovals';

const state = vi.hoisted(() => ({
  pathname: '/erp/apps',
  guest: false,
  can: (_permission: string | undefined): boolean => true,
  waiting: [] as readonly WaitingApprovals[],
}));
const navigateToAppUrl = vi.hoisted(() => vi.fn());

vi.mock('@/lib/navigation/useAppLocation', () => ({ useAppPathname: () => state.pathname }));
vi.mock('@/lib/navigation/appRoute', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/navigation/appRoute')>()),
  navigateToAppUrl,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'ready', selection: { tenantId: 't1', companyId: 'c1' } }),
  useErpCan: () => state.can,
  useErpBootstrap: () => ({ data: { enabledModules: undefined } }),
}));
vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({
    isGuest: state.guest,
    canViewModule: () => true,
    canViewPage: () => true,
  }),
}));
vi.mock('./waitingApprovals', () => ({ useWaitingApprovals: () => state.waiting }));
vi.mock('./moduleMenu', async (importOriginal) => {
  const { BoxIcon } = await import('lucide-react');
  const entity = (id: string, noun: string, allowCreate = true) => ({
    id,
    title: `${noun}s`,
    noun,
    resource: id,
    allowCreate,
  });
  const module = (id: string, title: string, entities: ReturnType<typeof entity>[]) => ({
    id,
    title,
    category: 'Operations',
    icon: BoxIcon,
    entities,
  });
  return {
    ...(await importOriginal<typeof import('./moduleMenu')>()),
    ERP_MENU: [
      module('sales', 'Sales', [entity('orders', 'Order')]),
      module('catalog', 'Catalog', [entity('logs', 'Log', false), entity('products', 'Product')]),
    ],
  };
});

const openMenu = () => {
  fireEvent.click(screen.getByRole('button', { name: 'New' }));
  return within(screen.getByRole('menu', { name: 'Create a record' }))
    .getAllByRole('menuitem')
    .map((row) => row.textContent);
};

beforeEach(() => {
  state.pathname = '/erp/apps';
  state.guest = false;
  state.can = () => true;
  state.waiting = [];
  navigateToAppUrl.mockClear();
});
afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('ErpHeaderActions', () => {
  it('says how much waits for the viewer and opens the till requests first', () => {
    const { rerender } = render(<ErpHeaderActions />);
    expect(screen.queryByRole('button', { name: /waiting/ })).toBeNull();
    state.waiting = [
      { id: 'till', count: 2, href: '/erp/pos/approvals', label: '2 till requests' },
      { id: 'leave', count: 1, href: '/erp/hr/approvals', label: '1 leave request' },
    ];
    rerender(<ErpHeaderActions />);
    const button = screen.getByRole('button', { name: '3 waiting' });
    expect(button.title).toBe('Waiting for you: 2 till requests, 1 leave request');
    fireEvent.click(button);
    expect(navigateToAppUrl).toHaveBeenCalledWith('/erp/pos/approvals');
  });

  it('lists the records the viewer may create, the open module first', () => {
    state.pathname = '/erp/sales/orders';
    render(<ErpHeaderActions />);
    expect(openMenu()).toEqual(['New orderSales', 'New productCatalog']);
  });

  it('opens the create form of the chosen record', () => {
    render(<ErpHeaderActions />);
    openMenu();
    fireEvent.click(screen.getByRole('menuitem', { name: /New product/ }));
    expect(navigateToAppUrl).toHaveBeenCalledWith('/erp/catalog/products?new=1');
    expect(screen.queryByRole('menu')).toBeNull();
  });

  it('puts creation and pending approvals in one compact action menu without shortcuts', () => {
    state.waiting = [
      { id: 'leave', count: 1, href: '/erp/hr/approvals', label: '1 leave request' },
    ];
    render(<ErpHeaderActions compact />);
    const trigger = screen.getByRole('button', { name: 'Workspace actions' });
    expect(screen.getAllByRole('button')).toHaveLength(1);
    fireEvent.click(trigger);
    const menu = within(screen.getByRole('menu', { name: 'Workspace actions' }));
    expect(menu.getByRole('menuitem', { name: /New product/ })).toBeTruthy();
    expect(menu.queryByRole('menuitem', { name: 'Keyboard shortcuts' })).toBeNull();
    fireEvent.click(menu.getByRole('menuitem', { name: '1 leave request' }));
    expect(navigateToAppUrl).toHaveBeenCalledWith('/erp/hr/approvals');
    expect(screen.queryByRole('menu')).toBeNull();
  });

  it('puts everyday records first outside their module', () => {
    render(<ErpHeaderActions />);
    expect(openMenu()).toEqual(['New productCatalog', 'New orderSales']);
  });

  it('leaves out records the viewer may not create', () => {
    state.can = (permission) => permission !== 'products:create';
    render(<ErpHeaderActions />);
    expect(openMenu()).toEqual(['New orderSales']);
  });

  it('only offers history for the active tenant and permitted screens', () => {
    state.can = (permission) => permission !== 'products:view';
    updateErpPrefs((prefs) => ({
      ...prefs,
      recents: {
        t1: [
          { moduleId: 'catalog', path: '/catalog/products', label: 'Hidden products' },
          { moduleId: 'sales', path: '/sales/orders', label: 'Orders' },
        ],
        t2: [{ moduleId: 'sales', path: '/sales/orders', label: 'Other tenant' }],
      },
    }));
    render(<ErpHeaderActions />);
    const trigger = screen.getByRole('button', { name: 'Recent screens' });
    fireEvent.click(trigger);
    const menu = screen.getByRole('menu', { name: 'Recent screens' });
    expect(within(menu).getAllByRole('menuitem')).toHaveLength(1);
    const orders = within(menu).getByRole('menuitem', { name: /Orders/ });
    expect(orders.getAttribute('href')).toBe('/erp/sales/orders');
    expect(fireEvent.click(orders, { metaKey: true })).toBe(true);
    expect(navigateToAppUrl).not.toHaveBeenCalled();
    fireEvent.keyDown(menu, { key: 'Escape' });
    expect(document.activeElement).toBe(trigger);
  });

  it('opens the calculator on desktop and returns focus on Escape', () => {
    render(<ErpHeaderActions />);
    const trigger = screen.getByRole('button', { name: 'Quick calculator' });
    fireEvent.click(trigger);
    const calculator = screen.getByRole('dialog', { name: 'Quick calculator' });
    expect(document.activeElement).toBe(within(calculator).getByLabelText('Amount'));
    fireEvent.keyDown(calculator, { key: 'Escape' });
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('lets a phone user return from empty history and open the calculator in the same menu', () => {
    render(<ErpHeaderActions compact />);
    const trigger = screen.getByRole('button', { name: 'Workspace actions' });
    fireEvent.click(trigger);
    fireEvent.click(screen.getByRole('menuitem', { name: 'Recent screens' }));
    expect(screen.getByRole('status').textContent).toMatch(/this workspace/);
    fireEvent.click(screen.getByRole('menuitem', { name: 'Back to workspace actions' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Quick calculator' }));
    const calculator = screen.getByRole('dialog', { name: 'Quick calculator' });
    fireEvent.click(within(calculator).getByRole('button', { name: 'Close' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(document.activeElement).toBe(trigger);
    fireEvent.click(trigger);
    expect(screen.getByRole('menu', { name: 'Workspace actions' })).toBeTruthy();
  });

  it('shows no New button or shortcuts button to guests', () => {
    state.guest = true;
    render(<ErpHeaderActions />);
    expect(screen.queryByRole('button', { name: 'New' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Recent screens' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Quick calculator' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Keyboard shortcuts' })).toBeNull();
  });
});
