/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => ({
  failing: new Set<string>(),
  stale: new Set<string>(),
  reloads: new Map<string, () => void>(),
  readAt: Date.parse('2026-12-02T09:00:00Z'),
}));

const answers: Record<string, unknown> = {
  'entity:Customer:hub-counts:': { all: 140, fresh: 3, vip: 4, blocked: 1 },
  'entity:Customer:hub-new:': {
    items: [
      { id: 'c1', full_name: 'Ana Silva', email: 'ana@example.com', created_at: '2026-12-01' },
    ],
    total: 3,
  },
  'entity:CustomerSegment:hub': { items: [], total: 0 },
  'entity:CustomerGroup:hub': {
    items: [{ id: 'g1', name: 'Wholesale', discount_percentage: 10 }],
    total: 1,
  },
  'customers:hub:top:': { invoices: [], sales: [], capped: false, partial: false },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const name = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    const failed = name !== undefined && mocks.failing.has(name);
    const read = name !== undefined && (!failed || mocks.stale.has(name));
    const reload = vi.fn();
    if (name) mocks.reloads.set(name, reload);
    return {
      data: name && read ? answers[name] : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      reload,
      updatedAt: name && read ? mocks.readAt : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn(), getEntity: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('@erp/components/ErpRegistry', () => ({ useBackendModuleOn: () => () => true }));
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
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import CustomersHubPage from './CustomersHubPage';

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderHub() {
  render(
    <MemoryRouter initialEntries={['/erp/customers']}>
      <CustomersHubPage />
      <Where />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  mocks.failing.clear();
  mocks.stale.clear();
  mocks.reloads.clear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('CustomersHubPage', () => {
  it('pages through new customers, resets the page for search and finds missing contacts', () => {
    const key = 'entity:Customer:hub-new:';
    const original = answers[key];
    answers[key] = {
      items: [{ id: 'c1', full_name: 'Ana Silva', email: 'ana@example.com' }],
      total: 12,
    };
    try {
      renderHub();
      fireEvent.click(screen.getByRole('button', { name: 'Older customers' }));
      expect(screen.getByText('Page 2 of 2')).toBeTruthy();
      fireEvent.change(screen.getByLabelText('Search new customers'), { target: { value: 'Ana' } });
      expect(screen.getByText('Page 1 of 2')).toBeTruthy();
      fireEvent.click(screen.getByRole('switch', { name: 'Missing contact details on this page' }));
      expect(screen.getByText('No missing contacts on this page')).toBeTruthy();
      fireEvent.click(screen.getByRole('button', { name: 'Clear new customer filters' }));
      expect(screen.getByText('Ana Silva')).toBeTruthy();
      expect(screen.getByRole('link', { name: 'Wholesale' }).getAttribute('href')).toBe(
        '/erp/sales/customer-groups?record=g1',
      );
    } finally {
      answers[key] = original;
    }
  });

  it('shows the figures, the newest customers, and when they were read', () => {
    renderHub();
    expect(screen.getByRole('region', { name: 'Customers' })).toBeTruthy();
    const list = screen.getByRole('list', { name: 'New customers this month' });
    const row = list.querySelector('a');
    expect(row?.getAttribute('href')).toBe('/erp/customers/profile?id=c1');
    expect(row?.querySelector('time')?.getAttribute('dateTime')).toBe('2026-12-01');
    expect(screen.getByText('Showing 1 of 3 new customers')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('creates a customer from the primary action or the n key', () => {
    renderHub();
    const create = screen.getByRole('link', { name: 'New customer' });
    expect(create.getAttribute('href')).toBe('/erp/customers/directory?new=1');
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '/erp/customers/directory?new=1',
    );
  });

  it('waits for the top customers ranking before saying when the hub was read', () => {
    mocks.failing.add('customers:hub:top:');
    renderHub();
    expect(screen.getByText('Could not load top customers.')).toBeTruthy();
    expect(screen.queryByText(/^Updated/)).toBeNull();
  });

  it('raises the failure in place of the figures without taking focus when the counts do not load', () => {
    mocks.failing.add('entity:Customer:hub-counts:');
    renderHub();
    const alert = screen
      .getAllByRole('alert')
      .find((node) => node.textContent?.includes('Could not load customer counts.'));
    expect(alert?.textContent).toContain('Offline');
    expect(alert?.contains(document.activeElement)).toBe(false);
    expect(screen.queryByText('140')).toBeNull();
    fireEvent.click(within(alert as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(mocks.reloads.get('entity:Customer:hub-counts:')).toHaveBeenCalled();
  });

  it('keeps the figures beside a quiet notice when a refresh of the counts fails', () => {
    mocks.failing.add('entity:Customer:hub-counts:');
    mocks.stale.add('entity:Customer:hub-counts:');
    renderHub();
    const notice = screen.getByText('Could not load customer counts. Offline').closest('p');
    expect(notice?.getAttribute('role')).toBe('status');
    expect(document.activeElement).not.toBe(notice);
    expect(screen.getByText('140')).toBeTruthy();
    fireEvent.click(within(notice as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(mocks.reloads.get('entity:Customer:hub-counts:')).toHaveBeenCalled();
  });

  it('keeps the page working when one section does not load', () => {
    mocks.failing.add('entity:Customer:hub-new:');
    renderHub();
    const alert = screen
      .getAllByRole('alert')
      .find((node) => node.textContent?.includes('Could not load new customers.'));
    expect(alert).toBeTruthy();
    expect(screen.getByRole('list', { name: 'Customer groups' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reloads.get('entity:Customer:hub-new:')).toHaveBeenCalled();
  });
});
