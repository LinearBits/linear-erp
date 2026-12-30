/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => ({
  reloadAssets: vi.fn(),
  reloadSchedules: vi.fn(),
  assetsError: null as string | null,
  schedulesStaleError: null as string | null,
  schedulesTotal: null as number | null,
  activeTotal: 0,
  entriesTruncated: false,
  denied: new Set<string>(),
  failed: new Map<string, number>(),
}));

const page = (items: readonly Record<string, unknown>[]) => ({
  items,
  total: items.length,
  page: 1,
  size: 200,
  hasMore: false,
});

const READ_AT = Date.now() - 2 * 60_000;

/** A first page of `items` out of `total` (all of them when null). */
const withTotal = (total: number | null, items: readonly Record<string, unknown>[]) => ({
  ...page(items),
  total: total ?? items.length,
  hasMore: total !== null && total > items.length,
});

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const base = { error: null, errorStatus: null, loading: false, reload: vi.fn() };
    if (key === null) return { ...base, data: undefined, updatedAt: null };
    const failedStatus = mocks.failed.get(key);
    if (failedStatus !== undefined) {
      return {
        ...base,
        data: undefined,
        error: 'Request failed',
        errorStatus: failedStatus,
        updatedAt: null,
      };
    }
    if (key === 'entity:FixedAsset:assets-hub') {
      return mocks.assetsError
        ? { ...base, data: undefined, error: mocks.assetsError, reload: mocks.reloadAssets }
        : {
            ...base,
            updatedAt: READ_AT,
            data: {
              truncated: false,
              items: [
                {
                  id: 'a1',
                  asset_code: 'V-1',
                  name: 'Van',
                  category: 'vehicles',
                  status: 'active',
                  purchase_cost: 1200,
                  current_value: 1000,
                },
                {
                  id: 'a2',
                  asset_code: 'L-1',
                  name: 'Laptop',
                  category: 'computers',
                  status: 'active',
                  purchase_cost: 300,
                  current_value: 300,
                },
              ],
            },
          };
    }
    if (key === 'entity:DepreciationSchedule:assets-hub-active') {
      return { ...base, updatedAt: READ_AT, data: { ...page([]), total: mocks.activeTotal } };
    }
    if (key === 'entity:DepreciationSchedule:assets-hub') {
      return {
        ...base,
        error: mocks.schedulesStaleError,
        reload: mocks.reloadSchedules,
        updatedAt: READ_AT,
        data: withTotal(mocks.schedulesTotal, [
          {
            id: 's1',
            name: 'Van schedule',
            asset_id: 'a1',
            method: 'straight_line',
            useful_life_months: 12,
            salvage_value: 0,
            start_date: '2026-01-01',
            status: 'active',
          },
          {
            id: 's2',
            name: 'Laptop schedule',
            asset_id: 'a2',
            method: 'straight_line',
            useful_life_months: 3,
            salvage_value: 0,
            start_date: '2026-01-01',
            status: 'active',
          },
        ]),
      };
    }
    if (key === 'entity:DepreciationEntry:assets-latest') {
      return {
        ...base,
        updatedAt: READ_AT,
        data: page([
          {
            id: 'e1',
            asset_id: 'a1',
            schedule_id: 's1',
            entry_date: '2026-02-28',
            period_label: '2026-02',
            amount: 100,
          },
        ]),
      };
    }
    if (key.startsWith('entity:DepreciationEntry:asset:') && mocks.entriesTruncated) {
      return { ...base, updatedAt: READ_AT, data: { items: [], total: 1001, truncated: true } };
    }
    return { ...base, updatedAt: READ_AT, data: page([]) };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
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
    <main aria-label={title}>
      <div>{actions}</div>
      {children}
    </main>
  ),
}));

import AssetsHubPage from './AssetsHubPage';

function Address() {
  const location = useLocation();
  return <output data-testid="address">{location.search}</output>;
}

function renderPage(entry = '/erp/assets') {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <AssetsHubPage />
      <Address />
    </MemoryRouter>,
  );
}

function resetPrefs() {
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
}

beforeEach(() => {
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  resetPrefs();
  mocks.assetsError = null;
  mocks.schedulesStaleError = null;
  mocks.schedulesTotal = null;
  mocks.activeTotal = 0;
  mocks.entriesTruncated = false;
  mocks.denied = new Set();
  mocks.failed = new Map();
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  resetPrefs();
  resetAccountCloudStorageForTests();
  resetAccountSessionForTests();
});

describe('AssetsHubPage', () => {
  it('does not project charges from a partial entry history', () => {
    mocks.entriesTruncated = true;
    renderPage();
    expect(screen.getByRole('alert').textContent).toContain('exceed the overview limit');
    expect(screen.queryByLabelText('Schedule figures')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Month by month' })).toBeNull();
  });

  it('shows the register by type, the run, and when the figures were read', () => {
    renderPage();
    expect(screen.getByRole('rowheader', { name: 'Vehicles' })).toBeTruthy();
    expect(screen.getByRole('rowheader', { name: 'All types' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Run depreciation' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    const create = screen.getByRole('link', { name: 'New asset' });
    expect(create.getAttribute('href')).toBe('/erp/assets/register?new=1');
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
  });

  it('counts every active schedule the run posts, past the schedules read', () => {
    mocks.schedulesTotal = 260;
    mocks.activeTotal = 250;
    renderPage();
    expect(screen.getByText(/250 active schedules/)).toBeTruthy();
  });

  it('projects the schedule named in the address and keeps the rest of it on a new pick', () => {
    renderPage('/erp/assets?schedule=s2&from=links');
    const picker = screen.getByRole('combobox', {
      name: 'Schedule to project',
    }) as HTMLSelectElement;
    expect(picker.value).toBe('s2');
    const figures = screen.getByLabelText('Schedule figures');
    expect(within(figures).getByText('L-1 Laptop')).toBeTruthy();

    fireEvent.change(picker, { target: { value: 's1' } });

    const address = new URLSearchParams(screen.getByTestId('address').textContent ?? '');
    expect(address.get('schedule')).toBe('s1');
    expect(address.get('from')).toBe('links');
    expect(within(figures).getByText('V-1 Van')).toBeTruthy();
  });

  it('dates the figures by the reads the viewer may make', () => {
    mocks.denied = new Set(['depreciationentries:view']);
    renderPage();
    expect(screen.getByRole('button', { name: 'Run depreciation' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('dates the figures without a read the server refused, but not without one still failing', () => {
    mocks.failed = new Map([['entity:DepreciationEntry:assets-latest', 403]]);
    renderPage();
    expect(screen.getByText('Could not load the entries')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    cleanup();

    mocks.failed = new Map([['entity:DepreciationEntry:assets-latest', 503]]);
    renderPage();
    expect(screen.getByText('Could not load the entries')).toBeTruthy();
    expect(screen.queryByText(/^Updated/)).toBeNull();
  });

  it('does not date a page whose register the server refused', () => {
    mocks.failed = new Map([['entity:FixedAsset:assets-hub', 403]]);
    renderPage();
    expect(screen.getByRole('alert').textContent).toContain('Could not load the asset register');
    expect(screen.queryByText(/^Updated/)).toBeNull();
  });

  it('keeps the last figures on a refresh that failed and says so quietly, with a retry', () => {
    mocks.schedulesStaleError = 'Server unavailable';
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getByText(/Could not load the latest figures\./)
      .closest('[role="status"]');
    expect(notice?.textContent).toContain('Server unavailable');
    expect(screen.getByRole('rowheader', { name: 'Vehicles' })).toBeTruthy();

    fireEvent.click(within(notice as HTMLElement).getByRole('button', { name: 'Try again' }));

    expect(mocks.reloadSchedules).toHaveBeenCalledOnce();
    expect(mocks.reloadAssets).not.toHaveBeenCalled();
  });

  it('shows a register that could not be read as the page card, with a retry', () => {
    mocks.assetsError = 'Server unavailable';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the asset register');
    expect(alert.textContent).toContain('Server unavailable');
    expect(screen.queryByRole('rowheader', { name: 'Vehicles' })).toBeNull();

    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));

    expect(mocks.reloadAssets).toHaveBeenCalledOnce();
  });
});
