// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { VendorScorecard, VendorScorecards } from '../lib/vendorScorecards';

const card = (patch: Partial<VendorScorecard>): VendorScorecard => ({
  supplier_id: 'v-slip',
  name: 'Slipping Supply',
  code: 'V-SLP',
  status: 'active',
  orders: 1,
  spend: 2000,
  orders_due: 1,
  on_time_rate: 50,
  in_full_rate: 75,
  late_days: 7,
  lead_time_days: 33.3,
  overdue_orders: 1,
  overdue_quantity: 50,
  price_rate: 0,
  billed_lines: 1,
  quality_rate: 50,
  receipts: 2,
  score: 46.3,
  grade: 'D',
  thin: true,
  ...patch,
});

const scorecards: VendorScorecards = {
  as_of: '2026-12-02',
  from: '2026-06-05',
  days: 180,
  weights: { on_time: 40, in_full: 25, price: 20, quality: 15 },
  summary: {
    suppliers: 7,
    scored: 5,
    spend: 4900,
    grades: { A: 1, B: 0, C: 0, D: 3 },
    overdue_orders: 2,
  },
  truncated: false,
  suppliers: [
    card({}),
    card({
      supplier_id: 'v-rel',
      name: 'Reliable Mills',
      code: 'V-REL',
      orders: 2,
      orders_due: 2,
      on_time_rate: 100,
      in_full_rate: 100,
      late_days: null,
      lead_time_days: 18,
      overdue_orders: 0,
      overdue_quantity: 0,
      price_rate: 100,
      billed_lines: 2,
      quality_rate: 100,
      score: 100,
      grade: 'A',
    }),
    card({
      supplier_id: 'v-new',
      name: '',
      code: '',
      orders: 1,
      spend: 900,
      orders_due: 0,
      on_time_rate: null,
      in_full_rate: null,
      late_days: null,
      lead_time_days: null,
      overdue_orders: 0,
      overdue_quantity: 0,
      price_rate: null,
      billed_lines: 0,
      quality_rate: null,
      receipts: 0,
      score: null,
      grade: '',
      thin: false,
    }),
  ],
};

const state = vi.hoisted(() => ({
  data: null as unknown,
  error: null as string | null,
  lastError: null as string | null,
  lastErrorStatus: undefined as number | undefined,
  keys: [] as string[],
  maySeeSuppliers: true,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string) => {
    state.keys.push(key);
    return { ...state, loading: false, reload: vi.fn() };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
  useErpCan: () => (permission: string) => state.maySeeSuppliers || permission !== 'vendor:view',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import VendorScorecardsPage from './VendorScorecardsPage';

const show = () =>
  render(
    <MemoryRouter>
      <VendorScorecardsPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.data = scorecards;
  state.error = null;
  state.lastError = null;
  state.lastErrorStatus = undefined;
  state.keys = [];
  state.maySeeSuppliers = true;
});

afterEach(cleanup);

describe('VendorScorecardsPage', () => {
  it('combines search, grade and risk filters while retaining the report-wide summary', () => {
    show();
    fireEvent.change(screen.getByLabelText('Search suppliers'), { target: { value: 'V-SLP' } });
    fireEvent.change(screen.getByLabelText('Grade'), { target: { value: 'D' } });
    fireEvent.change(screen.getByLabelText('Supplier risk'), { target: { value: 'overdue' } });
    expect(screen.getByText('1 of 3 loaded')).toBeTruthy();
    expect(screen.getByText('Of 7 with an order or a receipt')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Grade'), { target: { value: 'A' } });
    expect(screen.getByText('No matching suppliers')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('3 of 3 loaded')).toBeTruthy();
  });

  it('compares two suppliers across filters and excludes absent measures from their weights', () => {
    state.data = {
      ...scorecards,
      suppliers: [
        card({ price_rate: null, quality_rate: null }),
        scorecards.suppliers[1],
        scorecards.suppliers[2],
      ],
    };
    show();
    fireEvent.click(screen.getByRole('checkbox', { name: /Compare Slipping Supply/ }));
    fireEvent.change(screen.getByLabelText('Search suppliers'), { target: { value: 'V-REL' } });
    fireEvent.click(screen.getByRole('checkbox', { name: /Compare Reliable Mills/ }));
    expect(screen.queryByText('Open the supplier')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Compare suppliers (2/2)' }));
    const comparison = within(screen.getByRole('table', { name: 'Supplier comparison' }));
    expect(comparison.getByText('50% · 61.5% weight')).toBeTruthy();
    expect(comparison.getByText('100% · 40% weight')).toBeTruthy();
    expect(comparison.getAllByText('—')).toHaveLength(2);
    expect(comparison.getByText('Compared bill lines')).toBeTruthy();
  });

  it('uses floored scores in comparison modal matching table and drawer', () => {
    state.data = {
      ...scorecards,
      suppliers: [card({ score: 59.6, grade: 'D' }), scorecards.suppliers[1]],
    };
    show();
    fireEvent.click(screen.getByRole('checkbox', { name: /Compare Slipping Supply/ }));
    fireEvent.click(screen.getByRole('checkbox', { name: /Compare Reliable Mills/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Compare suppliers (2/2)' }));
    const comparison = within(screen.getByRole('table', { name: 'Supplier comparison' }));
    expect(comparison.getByText('D · 59')).toBeTruthy();
    expect(comparison.queryByText('D · 59.6')).toBeNull();
  });

  it('drops supplier data after a revoked read', () => {
    state.lastError = 'Access denied';
    state.lastErrorStatus = 403;
    show();
    expect(screen.getByText('Could not score the suppliers')).toBeTruthy();
    expect(screen.queryByText('Slipping Supply')).toBeNull();
    expect(screen.queryByLabelText('Scorecard summary')).toBeNull();
  });
  it('sums the supplier base up', () => {
    show();
    const summary = within(screen.getByLabelText('Scorecard summary'));
    expect(summary.getByText('Suppliers scored')).toBeTruthy();
    expect(summary.getByText('Of 7 with an order or a receipt')).toBeTruthy();
    // Each tile shows its own count: 5 scored, 3 at grade D, 2 orders overdue.
    const tile = (label: string) =>
      summary.getByText(label).closest('dt')?.nextElementSibling?.textContent ?? '';
    expect(tile('Suppliers scored')).toContain('5');
    expect(tile('Grade D')).toContain('3');
    expect(tile('Orders overdue')).toContain('2');
    expect(summary.getByText('Grade D')).toBeTruthy();
    expect(summary.getByText('Orders overdue')).toBeTruthy();
    expect(summary.getByText('$4,900.00')).toBeTruthy();
  });

  it('lists each supplier with its grade and rates, a dash where nothing was measured', () => {
    show();
    const table = within(screen.getByLabelText('Suppliers, the lowest score first'));
    expect(table.getByText('Slipping Supply')).toBeTruthy();
    expect(table.getByText('D · 46')).toBeTruthy();
    expect(table.getByText('A · 100')).toBeTruthy();
    expect(table.getByText('Not scored')).toBeTruthy();
    expect(table.getByText('Unnamed supplier')).toBeTruthy();
    expect(table.getByText('75%')).toBeTruthy();
    expect(table.getByText('V-SLP · 1 order')).toBeTruthy();
    expect(table.getByText('V-REL · 2 orders')).toBeTruthy();
    // The unscored supplier has no rate in any of the four columns.
    expect(table.getAllByText('—')).toHaveLength(4);
    expect(table.getAllByText('Few orders due')).toHaveLength(2);
  });

  it('opens a supplier to what the score rests on', () => {
    show();
    fireEvent.click(screen.getByText('Slipping Supply'));
    expect(screen.getByText('1 order is past its promised day and still short.')).toBeTruthy();
    expect(screen.getByText('What came late came 7 days late on average.')).toBeTruthy();
    expect(screen.getByText('Still owed on overdue orders')).toBeTruthy();
    expect(screen.getByText('33.3 days')).toBeTruthy();
    expect(screen.getByText('Open the supplier').closest('a')?.getAttribute('href')).toContain(
      'purchasing/suppliers/v-slip',
    );
  });

  it('offers the supplier page only for a supplier that exists and to someone who may open it', () => {
    show();
    fireEvent.click(screen.getByText('Unnamed supplier'));
    expect(screen.queryByText('Open the supplier')).toBeNull();
    cleanup();

    state.maySeeSuppliers = false;
    show();
    fireEvent.click(screen.getByText('Slipping Supply'));
    expect(screen.queryByText('Open the supplier')).toBeNull();
  });

  it('says so when a refresh fails and keeps the figures from before', () => {
    state.error = 'offline';
    show();
    expect(screen.getByRole('alert').textContent).toContain('Could not refresh (offline)');
    expect(screen.getByLabelText('Scorecard summary')).toBeTruthy();
  });

  it('asks again when another window is chosen', () => {
    show();
    expect(state.keys.at(-1)).toBe('entity:PurchaseOrder:scorecards:180');
    fireEvent.click(screen.getByText('12 months'));
    expect(state.keys.at(-1)).toBe('entity:PurchaseOrder:scorecards:365');
  });

  it('says when there is nobody to score, when the list is cut, and when it failed', () => {
    state.data = { ...scorecards, suppliers: [] };
    const { unmount } = show();
    expect(screen.getByText('No supplier to score')).toBeTruthy();
    unmount();

    state.data = { ...scorecards, truncated: true };
    const cut = show();
    expect(screen.getByText(/Showing the suppliers that most need a look\./)).toBeTruthy();
    cut.unmount();

    state.data = null;
    state.error = 'offline';
    show();
    expect(screen.getByText('Could not score the suppliers')).toBeTruthy();
    expect(screen.queryByLabelText('Scorecard summary')).toBeNull();
  });
});
