/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import {
  BoxesIcon,
  CoinsIcon,
  LayoutDashboardIcon,
  ShoppingCartIcon,
  UsersIcon,
} from 'lucide-react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { formatMoney } from '@erp/kit/format';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

const mocks = vi.hoisted(() => ({
  can: (() => true) as (perm: string | undefined) => boolean,
  enabledModules: new Set<string>(['dashboard', 'sales', 'inventory', 'accounting', 'customers']),
  currency: 'USD',
  callErpFunction: vi.fn(),
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({
    data: { enabledModules: mocks.enabledModules },
    loading: false,
    error: null,
    errorStatus: null,
    reload: () => undefined,
  }),
  useErpCan: () => mocks.can,
  useErpCurrency: () => mocks.currency,
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (...args: unknown[]) => mocks.callErpFunction(...args),
}));

import ErpHomeBusinessPulse from './ErpHomeBusinessPulse';

const MODULES: PlatformModule[] = [
  {
    id: 'dashboard',
    title: 'Dashboard',
    category: 'Overview',
    icon: LayoutDashboardIcon,
  } as unknown as PlatformModule,
  {
    id: 'sales',
    title: 'Sales',
    category: 'Sales',
    icon: ShoppingCartIcon,
    entities: [{ id: 'orders', label: 'Orders', title: 'Orders', fields: [] }],
  } as unknown as PlatformModule,
  {
    id: 'inventory',
    title: 'Inventory',
    category: 'Operations',
    icon: BoxesIcon,
  } as unknown as PlatformModule,
  {
    id: 'finance',
    title: 'Finance',
    category: 'Finance',
    icon: CoinsIcon,
  } as unknown as PlatformModule,
  {
    id: 'customers',
    title: 'Customers',
    category: 'Customers',
    icon: UsersIcon,
  } as unknown as PlatformModule,
];

describe('ErpHomeBusinessPulse', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    invalidateErpResources();
    resetErpSessionForTests();
    connectErpWorkspace({ tenantId: 'acme', companyId: 'us' }, 'user-1');
    mocks.can = () => true;
    mocks.enabledModules = new Set(['dashboard', 'sales', 'inventory', 'accounting', 'customers']);
    mocks.currency = 'USD';
  });

  afterEach(() => {
    cleanup();
    resetErpSessionForTests();
  });

  it('loads and displays live ERP revenue, open orders, low stock, and receivables metrics', async () => {
    mocks.callErpFunction.mockImplementation(async (name: string) => {
      if (name === 'getDashboardData') {
        return {
          availability: { customers: true, open_orders: true, low_stock: true },
          metrics: { total_customers: 48, pending_orders: 7, low_stock_count: 3 },
        };
      }
      if (name === 'getKPIMetrics') {
        return { revenue: 12450, orders_count: 42, average_order: 296.43 };
      }
      if (name === 'getFinanceMetrics') {
        return {
          unpaidAmount: 3100,
          overdueAmount: 750,
          collectionRate: 84,
          currency: 'USD',
        };
      }
      return null;
    });

    render(
      <MemoryRouter>
        <ErpHomeBusinessPulse accessibleModules={MODULES} />
      </MemoryRouter>,
    );

    expect(await screen.findByText(formatMoney(12450, 'USD'))).toBeTruthy();
    expect(screen.getByText('Business pulse')).toBeTruthy();
    expect(screen.getByText('30-day revenue')).toBeTruthy();
    expect(screen.getByText('Open orders')).toBeTruthy();
    expect(screen.getByText('7')).toBeTruthy();
    expect(screen.getByText('Low stock items')).toBeTruthy();
    expect(screen.getByText('3')).toBeTruthy();
    expect(screen.getByText('Receivables')).toBeTruthy();
    expect(screen.getByText(formatMoney(3100, 'USD'))).toBeTruthy();
    expect(screen.getByText(`${formatMoney(750, 'USD')} overdue`)).toBeTruthy();

    expect(screen.getByRole('link', { name: /30-day revenue/i }).getAttribute('href')).toBe(
      '/erp/sales',
    );
    expect(screen.getByRole('link', { name: /Open orders/i }).getAttribute('href')).toBe(
      '/erp/sales/orders',
    );
    expect(screen.getByRole('link', { name: /Low stock items/i }).getAttribute('href')).toBe(
      '/erp/inventory',
    );
    expect(screen.getByRole('link', { name: /Receivables/i }).getAttribute('href')).toBe(
      '/erp/finance',
    );
  });

  it('hides cleanly without issuing requests when reports:view is denied', () => {
    mocks.can = (perm) => perm !== 'reports:view';
    const { container } = render(
      <MemoryRouter>
        <ErpHomeBusinessPulse accessibleModules={MODULES} />
      </MemoryRouter>,
    );
    expect(container.innerHTML).toBe('');
    expect(mocks.callErpFunction).not.toHaveBeenCalled();
  });

  it('skips getKPIMetrics when sales:view is denied', async () => {
    mocks.can = (perm) => perm !== 'sales:view';
    mocks.callErpFunction.mockImplementation(async (name: string) => {
      if (name === 'getDashboardData') {
        return {
          availability: { customers: true, open_orders: false, low_stock: true },
          metrics: { total_customers: 4, low_stock_count: 2 },
        };
      }
      if (name === 'getFinanceMetrics') {
        return { unpaidAmount: 100, overdueAmount: 0, collectionRate: 90, currency: 'USD' };
      }
      return null;
    });
    render(
      <MemoryRouter>
        <ErpHomeBusinessPulse accessibleModules={MODULES} />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Business pulse')).toBeTruthy();
    const called = mocks.callErpFunction.mock.calls.map((c) => c[0]);
    expect(called).toContain('getDashboardData');
    expect(called).not.toContain('getKPIMetrics');
  });
});
