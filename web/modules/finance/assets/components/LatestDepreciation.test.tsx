/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { EntityPage } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { LatestDepreciation } from './LatestDepreciation';

function resetPrefs() {
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
}

beforeEach(() => {
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  resetPrefs();
});

afterEach(() => {
  cleanup();
  resetPrefs();
  resetAccountCloudStorageForTests();
  resetAccountSessionForTests();
});

const base: ErpResource<EntityPage> = {
  data: undefined,
  error: null,
  errorStatus: null,
  loading: false,
  reload: vi.fn(),
};

function renderLatest(latest: ErpResource<EntityPage>) {
  render(
    <MemoryRouter>
      <LatestDepreciation
        latest={latest}
        assetById={new Map([['a1', { id: 'a1', name: 'Van' }]])}
        money={(value) => value.toFixed(2)}
      />
    </MemoryRouter>,
  );
}

describe('LatestDepreciation', () => {
  it('links each posted month to its entry', () => {
    renderLatest({
      ...base,
      data: {
        items: [{ id: 'e1', asset_id: 'a1', period_label: '2026-03', amount: 100 }],
        total: 1,
        page: 1,
        size: 6,
        hasMore: false,
      },
    });
    const region = screen.getByRole('region', { name: 'Latest depreciation' });
    const link = within(region).getByRole('link', { name: /Van/ });
    expect(link.getAttribute('href')).toContain('record=e1');
    expect(within(link).getByText('100.00')).toBeTruthy();
  });

  it('shows a period typed as free text as it was entered', () => {
    renderLatest({
      ...base,
      data: {
        items: [{ id: 'e1', asset_id: 'a1', period_label: 'Q1 2026', amount: 100 }],
        total: 1,
        page: 1,
        size: 6,
        hasMore: false,
      },
    });
    const link = within(screen.getByRole('region', { name: 'Latest depreciation' })).getByRole(
      'link',
      { name: /Van/ },
    );
    expect(within(link).getByText('Q1 2026')).toBeTruthy();
  });

  it('offers a retry when the entries fail to load', () => {
    const reload = vi.fn();
    renderLatest({ ...base, error: 'Network down', reload });
    const alert = screen.getByRole('alert');
    expect(within(alert).getByText('Could not load the entries')).toBeTruthy();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledTimes(1);
  });
});
