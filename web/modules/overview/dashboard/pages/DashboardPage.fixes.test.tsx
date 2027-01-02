// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const state = vi.hoisted(() => ({
  enabledModules: new Set<string>(['pos', 'sales']),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key?.startsWith('dashboard:home:')
      ? {
          kpis: null,
          sales: null,
          topProducts: [],
        }
      : undefined,
    loading: false,
    error: null,
    errorStatus: null,
    lastError: null,
    reload: vi.fn(),
  }),
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'idle' }),
  useErpCompanyId: () => 'company-1',
  useErpBootstrap: () => ({ data: { enabledModules: state.enabledModules, permissions: null } }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));

vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div role="region" aria-label="Quick actions">
        {actions}
      </div>
      {children}
    </section>
  ),
}));

vi.mock('../hooks/useAdvisors', () => ({
  useAdvisors: () => ({
    data: undefined,
    loading: false,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
    checks: [],
    pending: false,
  }),
}));

vi.mock('../hooks/useDashboardDisplay', () => ({
  useDashboardDisplay: () => ({
    charts: false,
    setCharts: vi.fn(),
    comparisons: false,
    setComparisons: vi.fn(),
  }),
}));

vi.mock('../hooks/useDashboardLayout', async () => {
  const { DEFAULT_DASHBOARD_LAYOUT } = await import('../lib/dashboardLayout');
  return {
    useDashboardLayout: () => [DEFAULT_DASHBOARD_LAYOUT, vi.fn()] as const,
  };
});

import DashboardPage from './DashboardPage';

afterEach(() => {
  cleanup();
  state.enabledModules = new Set(['pos', 'sales']);
});

describe('DashboardPage quick actions gating', () => {
  it('hides Open till when pos is enabled without sales', () => {
    state.enabledModules = new Set(['pos']);
    render(
      <MemoryRouter initialEntries={['/erp/dashboard']}>
        <DashboardPage />
      </MemoryRouter>,
    );
    const region = screen.getByRole('region', { name: 'Quick actions' });
    expect(within(region).queryByRole('link', { name: 'Open till' })).toBeNull();
  });

  it('shows Open till when both pos and sales are enabled and user can create sales', () => {
    state.enabledModules = new Set(['pos', 'sales']);
    render(
      <MemoryRouter initialEntries={['/erp/dashboard']}>
        <DashboardPage />
      </MemoryRouter>,
    );
    const region = screen.getByRole('region', { name: 'Quick actions' });
    expect(within(region).getByRole('link', { name: 'Open till' })).toBeTruthy();
  });
});
