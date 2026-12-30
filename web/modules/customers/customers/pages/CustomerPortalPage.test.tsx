/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs, withScreenPref } from '@erp/hooks/useErpPrefs';

const answers: Record<string, unknown> = {
  'portal:customer:id:': { id: 'c1', full_name: 'Ana Silva', email: 'ana@example.com' },
  'portal:orders:': {
    items: [
      { id: 'o1', order_number: 'SO-1', order_date: '2026-11-01', total: 50, status: 'confirmed' },
    ],
    total: 1,
  },
  'portal:invoices:': {
    items: [
      {
        id: 'i1',
        invoice_number: 'INV-1',
        invoice_date: '2026-11-02',
        total: 100,
        balance_due: 0,
        status: 'paid',
      },
      {
        id: 'i2',
        invoice_number: 'INV-2',
        invoice_date: '2026-11-10',
        total: 30,
        balance_due: 0,
        status: 'paid',
      },
    ],
    total: 2,
  },
};

const denied = vi.hoisted(() => new Set<string>());

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const name = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    return {
      data: name ? answers[name] : undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: name ? Date.now() : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn(), erpRequest: vi.fn() }));
vi.mock('@/platform/session/authContext', () => ({ useAuth: () => ({ profile: null }) }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ onChange }: { readonly onChange: (id: string) => void }) => (
    <button tabIndex={0} type="button" onClick={() => onChange('c2')}>
      Pick another customer
    </button>
  ),
}));
vi.mock('@erp/components/ErpRegistry', () => ({ useBackendModuleOn: () => () => false }));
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

import CustomerPortalPage from './CustomerPortalPage';

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.search}</output>;
}

function renderPortal(search: string) {
  render(
    <MemoryRouter initialEntries={[`/erp/customers/portal${search}`]}>
      <CustomerPortalPage />
      <Where />
    </MemoryRouter>,
  );
}

const invoiceNumbers = () =>
  within(screen.getByRole('table', { name: 'Invoices' }))
    .getAllByRole('link')
    .map((link) => link.textContent);

afterEach(() => {
  cleanup();
  denied.clear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('CustomerPortalPage', () => {
  it('filters invoices by reference and status, recalculates totals and opens the balance', () => {
    const original = answers['portal:invoices:'];
    answers['portal:invoices:'] = {
      items: [
        { id: 'i1', invoice_number: 'INV-1', total: 100, balance_due: 20, status: 'sent' },
        { id: 'i2', invoice_number: 'INV-2', total: 30, balance_due: 0, status: 'paid' },
        { id: 'i3', invoice_number: 'INV-3', total: 40, balance_due: 10, status: 'sent' },
      ],
      total: 3,
    };
    try {
      renderPortal('?id=c1&tab=invoices');
      fireEvent.change(screen.getByRole('combobox', { name: 'Invoices status' }), {
        target: { value: 'sent' },
      });
      const table = screen.getByRole('table', { name: 'Invoices' });
      expect(
        within(table).getByRole('rowheader', { name: 'Total of 2 invoices shown' }).closest('tr')
          ?.textContent,
      ).toContain('$140.00');
      fireEvent.change(screen.getByRole('searchbox', { name: 'Search invoices' }), {
        target: { value: 'inv-3' },
      });
      expect(invoiceNumbers()).toEqual(['INV-3']);
      fireEvent.click(screen.getByRole('button', { name: 'View unpaid invoices' }));
      expect(invoiceNumbers()).toEqual(['INV-1', 'INV-3']);
    } finally {
      answers['portal:invoices:'] = original;
    }
  });

  it('distinguishes a partial read from a fully paid account', () => {
    const original = answers['portal:invoices:'] as { items: unknown[]; total: number };
    answers['portal:invoices:'] = { ...original, total: 60 };
    try {
      renderPortal('?id=c1&tab=invoices');
      fireEvent.click(screen.getByRole('switch', { name: 'Unpaid only' }));
      expect(screen.getByText('No unpaid invoices in this list')).toBeTruthy();
      expect(screen.queryByText('Nothing left to pay')).toBeNull();
    } finally {
      answers['portal:invoices:'] = original;
    }
  });

  it('opens the tab the address names, with a totals row and when it was read', () => {
    renderPortal('?id=c1&tab=invoices');
    expect(screen.getByRole('region', { name: 'Customer page' })).toBeTruthy();
    const table = screen.getByRole('table', { name: 'Invoices' });
    const total = within(table).getByRole('rowheader', { name: 'Total' }).closest('tr');
    expect(total?.textContent).toContain('$130.00');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('offers the link and the settings to staff, not to a signed-in customer', () => {
    renderPortal('?id=c1');
    expect(screen.getByRole('heading', { name: 'The page your customers open' })).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'Their link' })).toBeTruthy();
    cleanup();
    denied.add('customers:edit');
    renderPortal('?id=c1');
    expect(screen.queryByRole('heading', { name: 'The page your customers open' })).toBeNull();
    expect(screen.queryByRole('heading', { name: 'Their link' })).toBeNull();
    expect(screen.getByRole('button', { name: /^Invoices/ })).toBeTruthy();
  });

  it('keeps the chosen tab in the address', () => {
    renderPortal('?id=c1');
    fireEvent.click(screen.getByRole('button', { name: /^Invoices/ }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '?id=c1&tab=invoices',
    );
    expect(screen.getByRole('table', { name: 'Invoices' })).toBeTruthy();
  });

  it('writes the chosen tab even when it is the remembered one', () => {
    updateErpPrefs((prefs) => withScreenPref(prefs, 'erp', 'portal-tab', 'orders'));
    renderPortal('?id=c1&tab=invoices');
    fireEvent.click(screen.getByRole('button', { name: /^Orders/ }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('?id=c1&tab=orders');
    expect(screen.getByRole('table', { name: 'Sales orders' })).toBeTruthy();
  });

  it('sorts the invoices read by a figure column', () => {
    renderPortal('?id=c1&tab=invoices');
    expect(invoiceNumbers()).toEqual(['INV-1', 'INV-2']);
    fireEvent.click(screen.getByRole('button', { name: /^Total/ }));
    expect(invoiceNumbers()).toEqual(['INV-2', 'INV-1']);
    fireEvent.click(screen.getByRole('button', { name: /^Total/ }));
    fireEvent.click(screen.getByRole('button', { name: /^Total/ }));
    expect(invoiceNumbers()).toEqual(['INV-1', 'INV-2']);
    expect(
      screen.getByRole('columnheader', { name: /^Total/ }).getAttribute('aria-sort'),
    ).toBeNull();
  });

  it('says nothing is left to pay and offers every invoice back', () => {
    renderPortal('?id=c1&tab=invoices');
    const unpaid = screen.getByRole('switch', { name: 'Unpaid only' });
    fireEvent.click(unpaid);
    expect(screen.getByText('Nothing left to pay')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all invoices' }));
    expect(invoiceNumbers()).toEqual(['INV-1', 'INV-2']);
    expect(document.activeElement).toBe(unpaid);
  });

  it('prints the unpaid filter with the invoices it narrows', () => {
    renderPortal('?id=c1&tab=invoices');
    const filters = screen.getByRole('group', { name: 'Invoices filters' });
    expect(filters.getAttribute('data-print')).toBe('params');
    expect(within(filters).getByRole('switch', { name: 'Unpaid only' })).toBeTruthy();
    expect(filters.closest('.erp-section__actions')).toBeNull();
  });

  it('keeps the open tab when another customer is picked', () => {
    renderPortal('?id=c1&tab=invoices');
    fireEvent.click(screen.getByText('Pick another customer'));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '?id=c2&tab=invoices',
    );
  });

  it('says the totals row covers only the invoices read when there are more', () => {
    const read = answers['portal:invoices:'] as { items: unknown[]; total: number };
    answers['portal:invoices:'] = { ...read, total: 60 };
    try {
      renderPortal('?id=c1&tab=invoices');
      const table = screen.getByRole('table', { name: 'Invoices' });
      const total = within(table).getByRole('rowheader', { name: 'Total of 2 invoices shown' });
      expect(total.closest('tr')?.textContent).toContain('$130.00');
    } finally {
      answers['portal:invoices:'] = read;
    }
  });
});
