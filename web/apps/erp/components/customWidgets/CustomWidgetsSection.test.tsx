/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { WidgetInstanceRecord } from '@erp/kit/customWidgets';

const resolved = vi.hoisted(() => ({
  data: undefined as readonly WidgetInstanceRecord[] | undefined,
  error: null as string | null,
  keys: [] as (string | null)[],
  canView: true,
  canConfigure: false,
}));
const batch = vi.hoisted(() => ({
  data: undefined as Readonly<Record<string, unknown>> | undefined,
  error: null as string | null,
}));

const OPEN_INVOICES: WidgetInstanceRecord = {
  id: 'w-invoices',
  dashboard_key: 'main',
  widget_type_key: 'kpi-metric',
  title: 'Open invoices',
  config: { entity: 'Invoice', agg: 'count' },
  sort_order: 1,
  is_visible_default: true,
  source: 'custom',
};

const LINKS: WidgetInstanceRecord = {
  id: 'w-links',
  dashboard_key: 'main',
  widget_type_key: 'quick-links',
  title: 'Team links',
  config: {},
  sort_order: 0,
  is_visible_default: true,
  source: 'custom',
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    resolved.keys.push(key);
    const isResolved = key?.startsWith('dashboard:custom:resolved:') ?? false;
    const read = isResolved ? resolved : key?.startsWith('dashboard:custom:data:') ? batch : null;
    return {
      data: read?.data,
      loading: false,
      error: read?.error ?? null,
      errorStatus: null,
      updatedAt: read?.data ? Date.now() - 60_000 : null,
      reload: vi.fn(),
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'ready', selection: { tenantId: 't-1', companyId: 'c-1' } }),
  useErpCompanyId: () => 'c-1',
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (perm: string | undefined) =>
    perm === 'dashboard:view' ? resolved.canView : resolved.canConfigure,
}));

import { CustomWidgetsSection } from './CustomWidgetsSection';

afterEach(() => {
  cleanup();
  resolved.data = undefined;
  resolved.error = null;
  resolved.keys.length = 0;
  resolved.canView = true;
  resolved.canConfigure = false;
  batch.data = undefined;
  batch.error = null;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderSection(dashboardKey?: string) {
  return render(
    <MemoryRouter>
      <CustomWidgetsSection
        {...(dashboardKey ? { dashboardKey } : {})}
        period="30d"
        currency="USD"
      />
    </MemoryRouter>,
  );
}

describe('CustomWidgetsSection', () => {
  it('keeps the widgets on screen and reports a failed refresh quietly', () => {
    resolved.data = [LINKS];
    resolved.error = 'Network down';
    renderSection();
    expect(screen.getByRole('heading', { name: 'Team links' })).toBeTruthy();
    const failure = screen.getByText('Could not load the latest custom widgets. Network down');
    const row = failure.closest('p');
    expect(row?.getAttribute('role')).toBe('status');
    expect(within(row!).getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('raises a first read that failed as the section’s failure card', () => {
    resolved.error = 'Network down';
    renderSection();
    const alert = screen.getByRole('alert');
    expect(within(alert).getByText('Could not load custom widgets')).toBeTruthy();
    expect(within(alert).getByText('Network down')).toBeTruthy();
  });

  it('keeps the figures on screen and reports a failed figures refresh quietly', () => {
    resolved.data = [OPEN_INVOICES];
    batch.data = { [OPEN_INVOICES.id]: { data: 7 } };
    batch.error = 'Gateway timeout';
    renderSection();
    expect(screen.getByRole('heading', { name: 'Open invoices' })).toBeTruthy();
    const failure = screen.getByText('Could not load the latest widget figures. Gateway timeout');
    const row = failure.closest('p');
    expect(row?.getAttribute('role')).toBe('status');
    expect(within(row!).getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(document.activeElement).toBe(document.body);
  });

  it('scopes resolved widgets and the designer link to the active surface', () => {
    resolved.canConfigure = true;
    resolved.data = [{ ...LINKS, dashboard_key: 'sales' }];
    renderSection('sales');
    expect(resolved.keys).toContain('dashboard:custom:resolved:t-1:c-1:sales');
    expect(screen.getByRole('link', { name: 'Designer' }).getAttribute('href')).toBe(
      '/erp/dashboard/designer?dashboard=sales',
    );
  });

  it('skips querying and renders nothing when the caller lacks dashboard:view', () => {
    resolved.canView = false;
    resolved.error = 'Insufficient permissions for resolveDashboardForUser';
    const { container } = renderSection('pos');
    expect(container.innerHTML).toBe('');
    expect(resolved.keys.every((k) => k === null)).toBe(true);
  });
});
