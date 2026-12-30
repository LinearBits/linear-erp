// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { CashForecast } from '../lib/cashForecast';

const short: CashForecast = {
  as_of: '2026-09-02',
  assumptions: { weeks: 3, collection_slip_days: 0, overdue_collection_percent: 100 },
  opening_cash: 1000,
  weeks: [
    {
      start: '2026-08-31',
      end: '2026-09-06',
      opening: 1000,
      receipts: 500,
      payments: 2000,
      net: -1500,
      closing: -500,
      receipt_docs: 1,
      payment_docs: 1,
    },
    {
      start: '2026-09-07',
      end: '2026-09-13',
      opening: -500,
      receipts: 1200,
      payments: 0,
      net: 1200,
      closing: 700,
      receipt_docs: 1,
      payment_docs: 0,
    },
    {
      start: '2026-09-14',
      end: '2026-09-20',
      opening: 700,
      receipts: 0,
      payments: 0,
      net: 0,
      closing: 700,
      receipt_docs: 0,
      payment_docs: 0,
    },
  ],
  closing_cash: 700,
  lowest_cash: -500,
  lowest_week: '2026-08-31',
  shortfall_week: '2026-08-31',
  overdue_receivables: 800,
  overdue_counted: 400,
  overdue_payables: 0,
  later_receipts: 900,
  later_payments: 150,
  customer_credits: 90,
  supplier_credits: 0,
  largest: [
    {
      id: 'b1',
      number: 'BILL-1',
      party_id: 'v1',
      side: 'payment',
      due: '2026-09-03',
      expected: '2026-09-03',
      amount: 2000,
      overdue: false,
    },
    {
      id: 'i1',
      number: 'INV-1',
      party_id: 'c1',
      side: 'receipt',
      due: '2026-08-10',
      expected: '2026-09-02',
      amount: 400,
      overdue: true,
    },
  ],
};

const state = vi.hoisted(() => ({
  forecast: null as unknown,
  error: null as string | null,
  lastErrorStatus: null as number | null,
  saveBlob: vi.fn<(file: Blob, name: string) => void>(),
  keys: [] as (string | null)[],
}));

vi.mock('@erp-platform/api/attachments', () => ({ saveBlob: state.saveBlob }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    state.keys.push(key);
    return {
      data: state.forecast,
      loading: false,
      error: state.error,
      lastError: state.error,
      lastErrorStatus: state.lastErrorStatus,
      reload: vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'USD' }));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () =>
    new Map([
      ['v1', 'Delta Mills'],
      ['c1', 'Cairo Bakery'],
    ]),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    children,
    actions,
  }: {
    readonly title: string;
    readonly children: ReactNode;
    readonly actions: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import CashForecastPage from './CashForecastPage';

const show = () =>
  render(
    <MemoryRouter>
      <CashForecastPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.forecast = short;
  state.error = null;
  state.lastErrorStatus = null;
  state.saveBlob.mockReset();
  state.keys.length = 0;
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('CashForecastPage', () => {
  it('discards a previously visible forecast when access is revoked', () => {
    state.error = 'Forbidden';
    state.lastErrorStatus = 403;
    show();
    expect(screen.getByText('Could not load the cash forecast')).toBeTruthy();
    expect(screen.queryByRole('table')).toBeNull();
  });

  it('requests another horizon independently of the collection assumptions', () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: '26 weeks' }));
    expect(state.keys).toContain('entity:Invoice:cash-forecast:0:100:26');
  });

  it('filters expected amounts without changing the forecast totals', () => {
    show();
    fireEvent.change(screen.getByRole('combobox', { name: 'Expected cash' }), {
      target: { value: 'overdue' },
    });
    expect(screen.queryByText('BILL-1')).toBeNull();
    expect(screen.getByText('INV-1')).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search expected cash' }), {
      target: { value: 'delta' },
    });
    expect(screen.getByText('No matching documents')).toBeTruthy();
    expect(screen.getByText('$1,700.00 in, $2,000.00 out')).toBeTruthy();
  });

  it('exports weekly balances with the actual assumptions and document counts', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Download weekly cash forecast as CSV' }));
    const csv = await state.saveBlob.mock.calls[0]![0].text();
    expect(csv).toContain('2026-09-02');
    expect(csv).toContain('2026-08-31');
    expect(csv).toContain('2026-09-20');
    expect(csv).toContain('-500.00');
    expect(csv).toContain('Overdue share (%)');
    expect(csv).toContain('Receipt documents');
  });

  it('shows where cash stands, where it runs short and what is overdue', () => {
    show();
    expect(screen.getByText('Cash today')).toBeTruthy();
    expect(screen.getByText('Short of cash this week')).toBeTruthy();
    expect(screen.getByText('In 3 weeks')).toBeTruthy();
    expect(screen.getByText('$1,700.00 in, $2,000.00 out')).toBeTruthy();
    expect(screen.getByText('$400.00 of it counted on')).toBeTruthy();

    const weeks = screen.getByRole('table', { name: 'Cash week by week' });
    expect(within(weeks).getAllByRole('row')).toHaveLength(4);
    // The week that ends below zero is marked, not just negative.
    expect(within(weeks).getAllByText('-$500.00').length).toBeGreaterThan(0);
    expect(
      screen.getByText(
        /After these weeks: \$900\.00 still to come in and \$150\.00 still to pay\./,
      ),
    ).toBeTruthy();
    expect(screen.getByText(/Orders not yet billed, payroll and other costs/)).toBeTruthy();
  });

  it('says what credit is in no week', () => {
    show();
    expect(
      screen.getByText(/Not in any week: customers hold \$90\.00 of credit beyond what they owe\./),
    ).toBeTruthy();
  });

  it('lists the largest amounts with who they are with', () => {
    show();
    const largest = screen.getByRole('table', { name: 'Largest expected receipts and payments' });
    expect(within(largest).getByText('BILL-1')).toBeTruthy();
    expect(within(largest).getByText('Delta Mills')).toBeTruthy();
    expect(within(largest).getByText('Going out')).toBeTruthy();
    expect(within(largest).getByText('Cairo Bakery')).toBeTruthy();
    expect(within(largest).getByText('Overdue')).toBeTruthy();
  });

  it('re-reads the forecast when an assumption changes', () => {
    show();
    expect(state.keys).toContain('entity:Invoice:cash-forecast:0:100');
    fireEvent.click(screen.getByRole('button', { name: '2 weeks late' }));
    fireEvent.click(screen.getByRole('button', { name: '50% of overdue' }));
    expect(state.keys).toContain('entity:Invoice:cash-forecast:14:50');
  });

  it('reads calmly when cash holds and nothing is overdue', () => {
    state.forecast = {
      ...short,
      shortfall_week: '',
      lowest_cash: 700,
      lowest_week: '2026-09-07',
      overdue_receivables: 0,
      overdue_counted: 0,
      later_receipts: 0,
      later_payments: 0,
      largest: [],
    };
    show();
    expect(screen.getByText(/^Lowest in the week of/)).toBeTruthy();
    expect(screen.getByText('Nothing is past due')).toBeTruthy();
    expect(screen.getByText('Nothing is owed either way')).toBeTruthy();
    expect(screen.queryByText(/After these weeks/)).toBeNull();
  });

  it('does not claim nothing is owed when overdue receipts are excluded', () => {
    state.forecast = { ...short, overdue_counted: 0, largest: [] };
    show();
    expect(screen.getByText('No amounts expected in these weeks')).toBeTruthy();
  });

  it('offers a retry when the forecast cannot be read', () => {
    state.forecast = null;
    state.error = 'financial statements are not available to roles limited to their own records';
    show();
    expect(screen.getByText('Could not load the cash forecast')).toBeTruthy();
    expect(screen.queryByRole('table')).toBeNull();
  });
});
