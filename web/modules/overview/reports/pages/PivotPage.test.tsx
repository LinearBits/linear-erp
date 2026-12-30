// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const state = vi.hoisted(() => ({ failing: false }));
const saved = vi.hoisted(() => ({ change: vi.fn() }));

const sales = [
  { id: 's1', payment_method: 'card', status: 'completed', total: 40, tax: 0 },
  { id: 's2', payment_method: 'card', status: 'completed', total: 60, tax: 0 },
  { id: 's3', payment_method: 'cash', status: 'voided', total: 25 },
];

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => ({
    data:
      !state.failing && key?.startsWith('reports:pivot:sales')
        ? { items: sales, total: sales.length, truncated: false }
        : undefined,
    loading: false,
    error: state.failing ? 'The server is unavailable' : null,
    errorStatus: state.failing ? 503 : null,
    updatedAt: null,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { enabledModules: new Set<string>(), permissions: null } }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('../hooks/useSavedPivots', () => ({ useSavedPivots: () => [[], saved.change] }));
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
      {actions}
      {children}
    </section>
  ),
}));

import PivotPage from './PivotPage';

afterEach(() => {
  cleanup();
  state.failing = false;
  saved.change.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output aria-label="Query">{useLocation().search}</output>;
}

function Back() {
  const navigate = useNavigate();
  return (
    <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
      Go back
    </button>
  );
}

function renderAt(search: string) {
  return render(
    <MemoryRouter initialEntries={[`/erp/reports/pivot${search}`]}>
      <PivotPage />
      <Search />
      <Back />
    </MemoryRouter>,
  );
}

const spoken = () => document.querySelector('[data-announcer="polite"]')?.textContent ?? '';

describe('PivotPage', () => {
  it('inspects a populated zero-value group using the requested measure', async () => {
    renderAt('?entity=sales&rows=payment_method&cols=status&measure=sum:tax');
    fireEvent.click(screen.getByRole('button', { name: /Inspect Card × Completed/ }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByRole('columnheader', { name: 'Tax' })).toBeTruthy();
    expect(within(sheet).queryByText('Sale value')).toBeNull();
    expect(within(sheet).getByText(/2 records shown/)).toBeTruthy();
    expect(within(sheet).getAllByText('$0.00')).toHaveLength(2);
    fireEvent.change(within(sheet).getByLabelText('Filter drill-down records'), {
      target: { value: 's2' },
    });
    expect(within(sheet).getByText(/1 record shown/)).toBeTruthy();
    expect(within(sheet).queryByText('s1')).toBeNull();
  });

  it('groups the records and names the period the figures cover', () => {
    renderAt('?entity=sales&rows=payment_method&measure=sum:total');
    const grid = screen.getByRole('table', { name: /Total sale value by Payment method/ });
    expect(within(grid).getByRole('rowheader', { name: 'Card' })).toBeTruthy();
    expect(screen.getByText('By payment method · Last 90 days')).toBeTruthy();
    expect(screen.getByRole('group', { name: 'Pivot view' }).getAttribute('data-print')).toBe(
      'params',
    );
  });

  it('leaves voided sales out of the totals and says so, unless grouped by status', () => {
    renderAt('?entity=sales&rows=payment_method&measure=sum:total');
    const grid = screen.getByRole('table', { name: /Total sale value by Payment method/ });
    expect(within(grid).queryByRole('rowheader', { name: 'Cash' })).toBeNull();
    expect(within(grid).getAllByText('$100.00').length).toBeGreaterThan(0);
    expect(screen.getByText(/^Completed sales only.* 1 is not counted\.$/)).toBeTruthy();
    cleanup();
    renderAt('?entity=sales&rows=status&measure=sum:total');
    const byStatus = screen.getByRole('table', { name: /Total sale value by Status/ });
    expect(within(byStatus).getByRole('rowheader', { name: 'Voided' })).toBeTruthy();
    expect(screen.queryByText(/^Completed sales only/)).toBeNull();
  });

  it('switches to the chart as a step the back button undoes', () => {
    renderAt('?entity=sales&rows=payment_method');
    fireEvent.click(screen.getByRole('button', { name: 'Chart' }));
    expect(screen.getByLabelText('Query').textContent).toContain('view=chart');
    fireEvent.click(screen.getByRole('button', { name: 'Go back' }));
    expect(screen.getByLabelText('Query').textContent).not.toContain('view=chart');
  });

  it('offers a retry when the records could not load', () => {
    state.failing = true;
    renderAt('?entity=sales');
    expect(screen.getByRole('alert').textContent).toContain('The records could not load');
  });

  it('says when a pivot was saved', async () => {
    renderAt('?entity=sales&rows=payment_method');
    fireEvent.click(screen.getByRole('button', { name: 'Save current pivot' }));
    fireEvent.change(screen.getByLabelText('Save this pivot as'), {
      target: { value: 'Takings by method' },
    });
    const form = screen.getByLabelText('Save this pivot as').closest('form');
    fireEvent.click(within(form!).getByRole('button', { name: 'Save' }));
    expect(saved.change).toHaveBeenCalledOnce();
    await waitFor(() => expect(spoken()).toBe('Saved “Takings by method”.'));
  });

  it('opens a template from the report library, and Back returns to the one before', () => {
    renderAt('?entity=sales&rows=status');
    expect(screen.getByRole('link', { name: /^Payroll cost by month/ })).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Search report library'), {
      target: { value: 'discount' },
    });
    expect(screen.queryByRole('link', { name: /^Payroll cost by month/ })).toBeNull();
    const link = screen.getByRole('link', { name: /^Discounts by cashier/ });
    fireEvent.click(link);
    expect(screen.getByLabelText('Query').textContent).toBe(
      '?entity=sales&rows=cashier_name&measure=sum%3Adiscount&period=30d',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Go back' }));
    expect(screen.getByLabelText('Query').textContent).toBe('?entity=sales&rows=status');
  });
});
