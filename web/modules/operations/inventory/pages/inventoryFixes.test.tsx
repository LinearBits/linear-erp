// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key?.includes('inventoryHubStats')) {
      return {
        data: {
          total_products: 14,
          low_stock_count: 2,
          out_of_stock_count: 1,
          total_value: 250,
          valuation_currency: 'USD',
        },
        error: null,
        loading: false,
        reload: vi.fn(),
        updatedAt: Date.now(),
      };
    }
    if (key?.includes('Warehouse')) {
      return {
        data: { items: [{ id: 'w1', name: 'Main store' }], truncated: false },
        error: null,
        loading: false,
        reload: vi.fn(),
        updatedAt: Date.now(),
      };
    }
    return {
      data: { items: [], count: 0, item_count: 0, product_count: 0 },
      error: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: Date.now(),
    };
  },
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
  listEntities: vi.fn(async () => ({ items: [], total: 0 })),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRoleView', () => ({
  useOwnBranches: () => ({ branches: null, restricted: false }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>
      <h1>{title}</h1>
      {children}
    </section>
  ),
}));
vi.mock('@erp/components/customWidgets/CustomWidgetsSection', () => ({
  CustomWidgetsSection: () => null,
}));
vi.mock('@erp/components/charts/MlInsightsPanel', () => ({
  MlInsightsPanel: () => null,
}));

import InventoryDashboardPage from './InventoryDashboardPage';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('InventoryDashboardPage', () => {
  it('describes total_products as In the catalog even when filtered by warehouse', () => {
    render(
      <MemoryRouter initialEntries={['/erp/inventory?warehouse=w1']}>
        <Routes>
          <Route path="/erp/inventory" element={<InventoryDashboardPage />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByText('In the catalog')).toBeTruthy();
    expect(screen.queryByText('Stocked here')).toBeNull();
  });
});
