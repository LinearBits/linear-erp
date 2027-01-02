/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { canAccessPermission } from '@linearbits/sdk';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => ({
  listEntities: vi.fn(),
  reads: new Map<string, (signal: AbortSignal) => Promise<unknown>>(),
  truncated: false,
  reloadZones: vi.fn(),
  reloadRules: vi.fn(),
  zonesError: null as string | null,
  rulesStaleError: null as string | null,
  zones: [] as Record<string, unknown>[],
  additionalRates: [] as Record<string, unknown>[],
  can: null as ((permission: string | undefined) => boolean) | null,
}));

const page = (items: readonly Record<string, unknown>[]) => ({
  items,
  total: items.length,
  page: 1,
  size: 200,
  hasMore: false,
});

const READ_AT = Date.now() - 2 * 60_000;

vi.mock('@erp-platform/api/client', () => ({ listEntities: mocks.listEntities }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null, read: (signal: AbortSignal) => Promise<unknown>) => {
    if (key) mocks.reads.set(key, read);
    const base = { error: null, errorStatus: null, loading: false, updatedAt: null };
    if (key === 'entity:TaxZone:tax-hub') {
      return mocks.zonesError
        ? { ...base, data: undefined, error: mocks.zonesError, reload: mocks.reloadZones }
        : {
            ...base,
            updatedAt: READ_AT,
            data: { ...page(mocks.zones), truncated: mocks.truncated },
            reload: mocks.reloadZones,
          };
    }
    if (key === 'entity:TaxRule:tax-hub') {
      return {
        ...base,
        error: mocks.rulesStaleError,
        updatedAt: READ_AT,
        reload: mocks.reloadRules,
        data: {
          ...page([
            { id: 'vat', name: 'VAT', rate: 14, tax_zone_id: 'eg', is_active: true },
            { id: 'ae-vat', name: 'UAE VAT', rate: 5, tax_zone_id: 'ae', is_active: true },
            ...mocks.additionalRates,
          ]),
          truncated: mocks.truncated,
        },
      };
    }
    return { ...base, data: undefined, reload: vi.fn() };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => mocks.can ?? (() => true),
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

import TaxHubPage from './TaxHubPage';

function renderPage(entry = '/erp/tax') {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <TaxHubPage />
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
  mocks.zonesError = null;
  mocks.listEntities.mockReset();
  mocks.reads.clear();
  mocks.truncated = false;
  mocks.rulesStaleError = null;
  mocks.can = null;
  mocks.additionalRates = [];
  mocks.zones = [
    { id: 'eg', name: 'Egypt', country_code: 'EG', is_default: true },
    { id: 'ae', name: 'Dubai', country_code: 'AE' },
  ];
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  resetPrefs();
  resetAccountCloudStorageForTests();
  resetAccountSessionForTests();
});

describe('TaxHubPage', () => {
  it('filters zones without active rates while retaining valid zero rates', () => {
    mocks.zones.push({ id: 'none', name: 'Unconfigured' });
    mocks.zones.push({ id: 'zero', name: 'Zero rated' });
    mocks.additionalRates.push({
      id: 'zero-vat',
      name: 'Exempt',
      rate: 0,
      tax_zone_id: 'zero',
      is_active: true,
    });
    renderPage('/erp/tax?coverage=empty');
    expect(screen.getByRole('link', { name: 'Unconfigured' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Zero rated' })).toBeNull();
    expect(screen.getByText('1 empty')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Egypt' })).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Zone coverage' }), {
      target: { value: 'category' },
    });
    expect(screen.getByText('No zone matches')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByRole('link', { name: 'Egypt' })).toBeTruthy();
  });

  it('compares another zone from the list and resets the calculator inputs', () => {
    renderPage();
    fireEvent.change(screen.getByLabelText('Net amount'), { target: { value: '280' } });
    fireEvent.click(screen.getByRole('button', { name: 'Compare tax in Dubai' }));
    expect(screen.getByLabelText<HTMLSelectElement>('Compare with').value).toBe('ae');
    expect(screen.getByLabelText<HTMLInputElement>('Net amount').value).toBe('280');
    expect(screen.getByText('Tax at 14%')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reset calculator' }));
    expect(screen.getByLabelText<HTMLSelectElement>('Compare with').value).toBe('');
    expect(screen.getByLabelText<HTMLInputElement>('Net amount').value).toBe('100');
  });

  it('reads every server page before quoting a rate beyond the original result window', async () => {
    renderPage();
    const rules = Array.from({ length: 501 }, (_, index) => ({ id: `rate-${index}` }));
    mocks.listEntities
      .mockResolvedValueOnce({ ...page(rules.slice(0, 200)), total: 501 })
      .mockResolvedValueOnce({ ...page(rules.slice(200, 400)), total: 501 })
      .mockResolvedValueOnce({ ...page(rules.slice(400)), total: 501 });
    const signal = new AbortController().signal;
    const result = await mocks.reads.get('entity:TaxRule:tax-hub')?.(signal);
    expect(result).toEqual({ items: rules, total: 501, truncated: false });
    expect(mocks.listEntities).toHaveBeenLastCalledWith(
      'TaxRule',
      expect.objectContaining({ page: 3, size: 200, signal }),
    );
  });

  it('withholds the calculator and offers authorized source lists on a partial setup', () => {
    mocks.truncated = true;
    mocks.can = (permission) => permission === 'taxrule:view';
    renderPage();
    expect(screen.getByText('The tax setup is incomplete')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'All rates' }).getAttribute('href')).toBe(
      '/erp/tax/rates',
    );
    expect(screen.queryByRole('link', { name: 'All zones' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Quote tax in Egypt' })).toBeNull();
    expect(screen.queryByText('Tax on an amount')).toBeNull();
  });

  it('reads the rates with the taxrule permission a manager or accountant holds', () => {
    // The backend's resource is `taxrule` (tax plugin, authcore roles); a
    // `taxrules` check found no row and hid every rate behind a false warning.
    const granted = { taxrule: { view: true }, taxzones: { view: true } };
    mocks.can = (permission) => canAccessPermission(granted, permission);
    renderPage();
    expect(screen.queryByRole('region', { name: /Needs fixing/ })).toBeNull();
    expect(screen.queryByRole('link', { name: 'New rate' })).toBeNull();
  });

  it('shows every zone with its rates and the tax a sale pays', () => {
    renderPage();
    expect(screen.getByRole('link', { name: 'Egypt' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Dubai' })).toBeTruthy();
    expect(screen.queryByRole('region', { name: /Needs fixing/ })).toBeNull();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    const create = screen.getByRole('link', { name: 'New rate' });
    expect(create.getAttribute('href')).toBe('/erp/tax/rates?new=1');
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    expect(screen.getByRole('link', { name: 'New zone' }).hasAttribute('aria-keyshortcuts')).toBe(
      false,
    );
  });

  it('quotes another zone from its row and reopens the calculator with the same inputs', () => {
    renderPage();
    fireEvent.change(screen.getByLabelText('Net amount'), { target: { value: '280' } });
    fireEvent.change(screen.getByLabelText('Tax category'), { target: { value: 'Service' } });
    fireEvent.click(screen.getByRole('button', { name: 'Hide Tax on an amount' }));
    const quote = screen.getByRole('button', { name: 'Quote tax in Dubai' });
    fireEvent.click(quote);
    expect(quote.getAttribute('aria-pressed')).toBe('true');
    expect(document.activeElement).toBe(screen.getByLabelText('Net amount'));
    expect(screen.getByLabelText<HTMLInputElement>('Net amount').value).toBe('280');
    expect(screen.getByLabelText<HTMLInputElement>('Tax category').value).toBe('Service');
    expect(screen.getByLabelText<HTMLSelectElement>('Zone').value).toBe('ae');
    expect(screen.getByText('Tax at 5%')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Quote tax in Egypt' }));
    expect(screen.getByText('Tax at 14%')).toBeTruthy();
    expect(quote.getAttribute('aria-pressed')).toBe('false');
  });

  it('limits shortcuts to authorized routes and still allows quoting a visible rate', () => {
    // Backend `tax_zones` strictly requires `taxzones:view`; when absent, the hub skips fetching
    // TaxZone rows and derives quoteable zone groups from visible TaxRule records instead.
    mocks.can = (permission) => permission === 'taxrule:view';
    renderPage();
    expect(mocks.reads.has('entity:TaxZone:tax-hub')).toBe(false);
    expect(screen.queryByRole('link', { name: 'Egypt' })).toBeNull();
    expect(screen.queryByRole('link', { name: /Generate a tax return/ })).toBeNull();
    expect(screen.queryByRole('link', { name: /Tax compliance/ })).toBeNull();
    expect(screen.queryByRole('region', { name: /Needs fixing/ })).toBeNull();
    expect(screen.getByRole('button', { name: 'Quote tax in eg' })).toBeTruthy();
  });

  it('lists what needs fixing when no zone is the default', () => {
    mocks.zones = [{ id: 'eg', name: 'Egypt' }];
    renderPage();
    expect(screen.getByText(/No zone is the default/)).toBeTruthy();
  });

  it('opens with the search from the address and clears it back to every zone', () => {
    renderPage('/erp/tax?q=nowhere');
    const search = screen.getByRole('searchbox', { name: 'Find a zone or rate' });
    expect((search as HTMLInputElement).value).toBe('nowhere');
    expect(screen.getByText('No zone matches')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));

    expect(screen.getByRole('link', { name: 'Egypt' })).toBeTruthy();
    expect(document.activeElement).toBe(search);
  });

  it('keeps the setup on screen when a refresh fails, says so quietly, and retries that read', () => {
    mocks.rulesStaleError = 'Server unavailable';
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getByText(/Could not load the latest tax setup\./)
      .closest('[role="status"]') as HTMLElement;
    expect(notice.textContent).toContain('Server unavailable');
    expect(screen.getByRole('link', { name: 'Egypt' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Quote tax in Egypt' })).toBeNull();
    expect(screen.queryByLabelText('Net amount')).toBeNull();

    fireEvent.click(within(notice).getByRole('button', { name: 'Try again' }));

    expect(mocks.reloadRules).toHaveBeenCalledOnce();
    expect(mocks.reloadZones).not.toHaveBeenCalled();
  });

  it('shows a setup that could not be read as the page card, with a retry for both reads', () => {
    mocks.zonesError = 'Server unavailable';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the tax setup');
    expect(alert.textContent).toContain('Server unavailable');
    expect(screen.queryByText(/^Updated/)).toBeNull();

    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));

    expect(mocks.reloadZones).toHaveBeenCalledOnce();
    expect(mocks.reloadRules).toHaveBeenCalledOnce();
  });
});
