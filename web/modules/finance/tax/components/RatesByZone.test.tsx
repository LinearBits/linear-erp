/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { readRules, readZones, taxCoverage } from '../lib/taxCoverage';
import { RatesByZone } from './RatesByZone';

function Address() {
  const location = useLocation();
  return <output data-testid="address">{location.search}</output>;
}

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

const coverage = taxCoverage(
  readZones([
    { id: 'eg', name: 'Egypt', country_code: 'eg', is_default: true },
    { id: 'ae', name: 'Dubai' },
  ]),
  readRules([
    { id: 'vat', name: 'VAT', rate: 14, tax_zone_id: 'eg' },
    { id: 'old', name: 'Old levy', rate: 2, tax_zone_id: 'eg', is_active: false },
    { id: 'ae-old', name: 'Retired VAT', rate: 5, tax_zone_id: 'ae', is_active: false },
  ]),
);

describe('RatesByZone', () => {
  it('hides inactive rates when the viewer turns them off', () => {
    render(
      <MemoryRouter>
        <RatesByZone zones={coverage.zones} loading={false} />
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: /Old levy/ })).toBeTruthy();

    fireEvent.click(screen.getByRole('switch', { name: 'Inactive rates' }));

    expect(screen.queryByRole('link', { name: /Old levy/ })).toBeNull();
    expect(screen.getByRole('link', { name: /VAT · 14%/ })).toBeTruthy();
    expect(screen.getByText('No active rates')).toBeTruthy();
  });

  it('offers no switch when every rate is active', () => {
    const active = taxCoverage(
      readZones([{ id: 'eg', name: 'Egypt', is_default: true }]),
      readRules([{ id: 'vat', name: 'VAT', rate: 14, tax_zone_id: 'eg' }]),
    );
    render(
      <MemoryRouter>
        <RatesByZone zones={active.zones} loading={false} />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('switch')).toBeNull();
  });

  it('finds a zone by name and clears the search', () => {
    render(
      <MemoryRouter>
        <RatesByZone zones={coverage.zones} loading={false} />
      </MemoryRouter>,
    );
    const search = screen.getByRole('searchbox', { name: 'Find a zone or rate' });

    fireEvent.change(search, { target: { value: 'dubai' } });
    expect(screen.queryByRole('link', { name: 'Egypt' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Dubai' })).toBeTruthy();

    fireEvent.change(search, { target: { value: 'nowhere' } });
    expect(screen.getByText('No zone matches')).toBeTruthy();
    expect(
      screen.getByText('Nothing in a zone’s name, place, or rates contains “nowhere”.'),
    ).toBeTruthy();
    const clear = screen.getByRole('button', { name: 'Clear search' });
    clear.focus();
    fireEvent.click(clear);
    expect(screen.getByRole('link', { name: 'Egypt' })).toBeTruthy();
    expect(document.activeElement).toBe(search);
  });

  it('filters as the search is typed and keeps it in the address once typing rests', async () => {
    render(
      <MemoryRouter initialEntries={['/erp/tax?from=links']}>
        <RatesByZone zones={coverage.zones} loading={false} />
        <Address />
      </MemoryRouter>,
    );
    const search = screen.getByRole('searchbox', { name: 'Find a zone or rate' });

    fireEvent.change(search, { target: { value: 'dub' } });

    expect((search as HTMLInputElement).value).toBe('dub');
    expect(screen.queryByRole('link', { name: 'Egypt' })).toBeNull();
    await vi.waitFor(() =>
      expect(new URLSearchParams(screen.getByTestId('address').textContent ?? '').get('q')).toBe(
        'dub',
      ),
    );
    expect(new URLSearchParams(screen.getByTestId('address').textContent ?? '').get('from')).toBe(
      'links',
    );
  });

  it('prints the zone switches and the count shown with the table', () => {
    render(
      <MemoryRouter>
        <RatesByZone zones={coverage.zones} loading={false} />
      </MemoryRouter>,
    );
    expect(screen.getByRole('group', { name: 'Zone filters' }).getAttribute('data-print')).toBe(
      'params',
    );
  });

  it('hides the per-category rates when the viewer turns them off', () => {
    const withCategory = taxCoverage(
      readZones([{ id: 'eg', name: 'Egypt', is_default: true }]),
      readRules([
        { id: 'vat', name: 'VAT', rate: 14, tax_zone_id: 'eg' },
        { id: 'tob', name: 'Tobacco', rate: 50, tax_zone_id: 'eg', product_category: 'tobacco' },
      ]),
    );
    render(
      <MemoryRouter>
        <RatesByZone zones={withCategory.zones} loading={false} />
      </MemoryRouter>,
    );
    expect(screen.getByText('tobacco: 64%')).toBeTruthy();

    fireEvent.click(screen.getByRole('switch', { name: 'Category rates' }));

    expect(screen.queryByText('tobacco: 64%')).toBeNull();
  });

  it('offers a new zone when there is none, and loading rows while the zones are read', () => {
    const { rerender } = render(
      <MemoryRouter>
        <RatesByZone zones={[]} loading />
      </MemoryRouter>,
    );
    expect(screen.getByRole('status', { name: 'Loading the zones' })).toBeTruthy();
    expect(screen.queryByText('No tax zones yet')).toBeNull();

    rerender(
      <MemoryRouter>
        <RatesByZone zones={[]} loading={false} createTo="/erp/tax/zones?new=1" />
      </MemoryRouter>,
    );
    expect(screen.getByText('No tax zones yet')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'New zone' }).getAttribute('href')).toBe(
      '/erp/tax/zones?new=1',
    );
  });

  it('reads the search from the address and says how many zones it shows', () => {
    render(
      <MemoryRouter initialEntries={['/erp/tax?q=dubai']}>
        <RatesByZone zones={coverage.zones} loading={false} />
      </MemoryRouter>,
    );
    expect(
      (screen.getByRole('searchbox', { name: 'Find a zone or rate' }) as HTMLInputElement).value,
    ).toBe('dubai');
    expect(screen.getByText('Showing 1 of 2 zones')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Egypt' })).toBeNull();
  });

  it('prints the search that filtered the zones with the toolbar’s parameters', () => {
    const { unmount } = render(
      <MemoryRouter initialEntries={['/erp/tax?q=dubai']}>
        <RatesByZone zones={coverage.zones} loading={false} />
      </MemoryRouter>,
    );
    const toolbar = screen.getByRole('group', { name: 'Zone filters' });
    const box = within(toolbar).getByRole('searchbox', { name: 'Find a zone or rate' })
      .parentElement as HTMLElement;
    expect(toolbar.getAttribute('data-print')).toBe('params');
    expect(box.hasAttribute('data-print')).toBe(false);
    expect(box.getAttribute('data-print-text')).toBe('Search: “dubai”');
    unmount();

    render(
      <MemoryRouter>
        <RatesByZone zones={coverage.zones} loading={false} />
      </MemoryRouter>,
    );
    const empty = screen.getByRole('searchbox', { name: 'Find a zone or rate' })
      .parentElement as HTMLElement;
    expect(empty.getAttribute('data-print')).toBe('hide');
    expect(empty.hasAttribute('data-print-text')).toBe(false);
  });
});
