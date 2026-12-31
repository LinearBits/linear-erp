/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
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
  useErpCan: () => state.can,
  useErpBootstrap: () => ({ data: undefined }),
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
afterEach(cleanup);

describe('ErpHeaderActions', () => {
  it('says how much waits for the viewer and opens the till requests first', () => {
    const { rerender } = render(<ErpHeaderActions onOpenShortcuts={vi.fn()} />);
    expect(screen.queryByRole('button', { name: /waiting/ })).toBeNull();
    state.waiting = [
      { id: 'till', count: 2, href: '/erp/pos/approvals', label: '2 till requests' },
      { id: 'leave', count: 1, href: '/erp/hr/approvals', label: '1 leave request' },
    ];
    rerender(<ErpHeaderActions onOpenShortcuts={vi.fn()} />);
    const button = screen.getByRole('button', { name: '3 waiting' });
    expect(button.title).toBe('Waiting for you: 2 till requests, 1 leave request');
    fireEvent.click(button);
    expect(navigateToAppUrl).toHaveBeenCalledWith('/erp/pos/approvals');
  });

  it('lists the records the viewer may create, the open module first', () => {
    state.pathname = '/erp/sales/orders';
    render(<ErpHeaderActions onOpenShortcuts={vi.fn()} />);
    expect(openMenu()).toEqual(['New orderSales', 'New productCatalog']);
  });

  it('opens the create form of the chosen record', () => {
    render(<ErpHeaderActions onOpenShortcuts={vi.fn()} />);
    openMenu();
    fireEvent.click(screen.getByRole('menuitem', { name: /New product/ }));
    expect(navigateToAppUrl).toHaveBeenCalledWith('/erp/catalog/products?new=1');
    expect(screen.queryByRole('menu')).toBeNull();
  });

  it('puts creation, pending approvals and shortcuts in one compact action menu', () => {
    state.waiting = [
      { id: 'leave', count: 1, href: '/erp/hr/approvals', label: '1 leave request' },
    ];
    const onOpenShortcuts = vi.fn();
    render(<ErpHeaderActions compact onOpenShortcuts={onOpenShortcuts} />);
    const trigger = screen.getByRole('button', { name: 'Workspace actions' });
    expect(screen.getAllByRole('button')).toHaveLength(1);
    fireEvent.click(trigger);
    const menu = within(screen.getByRole('menu', { name: 'Workspace actions' }));
    expect(menu.getByRole('menuitem', { name: /New product/ })).toBeTruthy();
    fireEvent.click(menu.getByRole('menuitem', { name: '1 leave request' }));
    expect(navigateToAppUrl).toHaveBeenCalledWith('/erp/hr/approvals');
    fireEvent.click(trigger);
    const shortcuts = screen.getByRole('menuitem', { name: 'Keyboard shortcuts' });
    fireEvent.keyDown(shortcuts, { key: 'End' });
    expect(document.activeElement).toBe(shortcuts);
    fireEvent.click(shortcuts);
    expect(onOpenShortcuts).toHaveBeenCalledOnce();
    expect(screen.queryByRole('menu')).toBeNull();
  });

  it('puts everyday records first outside their module', () => {
    render(<ErpHeaderActions onOpenShortcuts={vi.fn()} />);
    expect(openMenu()).toEqual(['New productCatalog', 'New orderSales']);
  });

  it('leaves out records the viewer may not create', () => {
    state.can = (permission) => permission !== 'products:create';
    render(<ErpHeaderActions onOpenShortcuts={vi.fn()} />);
    expect(openMenu()).toEqual(['New orderSales']);
  });

  it('shows no New button to guests, and still opens the shortcuts', () => {
    state.guest = true;
    const onOpenShortcuts = vi.fn();
    render(<ErpHeaderActions onOpenShortcuts={onOpenShortcuts} />);
    expect(screen.queryByRole('button', { name: 'New' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Keyboard shortcuts' }));
    expect(onOpenShortcuts).toHaveBeenCalledOnce();
  });
});
