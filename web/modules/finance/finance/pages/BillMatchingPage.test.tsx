// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { BillMatch, BillMatching } from '../lib/billMatching';

const bill = (patch: Partial<BillMatch>): BillMatch => ({
  bill_id: 'b-edited',
  number: '',
  supplier_id: 'v-1',
  supplier_name: 'Nile Paper Co.',
  supplier_ref: 'INV-2041',
  status: 'draft',
  currency: 'USD',
  date: '2026-11-20',
  total: 1336,
  receipt_id: 'r-1',
  receipt_number: 'GRN-0001',
  purchase_order_id: 'po-1',
  purchase_order_number: 'PO-0001',
  days_waiting: 5,
  earlier_bills: 0,
  verdict: 'price_and_quantity',
  lines: [
    {
      product_id: 'prod-paper',
      description: 'Paper',
      ordered: 12,
      received: 10,
      billed: 12,
      ordered_price: 100,
      billed_price: 103,
      variance: 236,
      issues: ['over_billed', 'price_above'],
      exception: true,
    },
    {
      product_id: 'prod-ink',
      description: 'Ink',
      ordered: 5,
      received: 5,
      billed: 5,
      ordered_price: 20,
      billed_price: 20,
      variance: 0,
      issues: [],
      exception: false,
    },
  ],
  billed: 1336,
  expected: 1100,
  variance: 236,
  ...patch,
});

const matching: BillMatching = {
  as_of: '2026-12-02',
  tolerance: { price_percent: 0, quantity_percent: 0 },
  summary: { bills: 9, matched: 4, exceptions: 2, no_receipt: 3, awaiting_bill: 5 },
  truncated: false,
  bills: [
    bill({}),
    bill({
      bill_id: 'b-hand',
      number: 'BILL-0007',
      status: 'sent',
      receipt_id: '',
      receipt_number: '',
      purchase_order_number: '',
      days_waiting: 0,
      verdict: 'no_receipt',
      lines: [],
      billed: 250,
      expected: 0,
      variance: 0,
    }),
    bill({
      bill_id: 'b-exact',
      supplier_ref: '',
      receipt_number: 'GRN-0002',
      purchase_order_number: '',
      verdict: 'matched',
      lines: [],
      billed: 90,
      expected: 90,
      variance: 0,
    }),
  ],
};

const saveBlob = vi.hoisted(() => vi.fn<(file: Blob, name: string) => void>());
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
const state = vi.hoisted(() => ({
  canCreate: false,
  lastError: null as string | null,
  lastErrorStatus: undefined as number | undefined,
  data: null as unknown,
  error: null as string | null,
  keys: [] as string[],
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
  useErpCan: () => (permission: string) => permission === 'invoice:create' && state.canCreate,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions: ReactNode;
    readonly children: ReactNode;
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

import BillMatchingPage from './BillMatchingPage';

const show = () =>
  render(
    <MemoryRouter>
      <BillMatchingPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  saveBlob.mockReset();
  state.canCreate = false;
  state.lastError = null;
  state.lastErrorStatus = undefined;
  state.data = matching;
  state.error = null;
  state.keys = [];
});

afterEach(cleanup);

describe('BillMatchingPage', () => {
  it('filters by reference and verdict without changing summary counts and exports only visible bills', async () => {
    show();
    fireEvent.change(screen.getByLabelText('Search bills'), { target: { value: 'INV-2041' } });
    fireEvent.change(screen.getByLabelText('Matching result'), { target: { value: 'no_receipt' } });
    expect(screen.getByText('1 of 3 loaded')).toBeTruthy();
    expect(screen.getByText('Of 9 open supplier bills')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Download visible bills as CSV' }));
    const csv = await saveBlob.mock.calls[0]![0].text();
    expect(csv).toContain('BILL-0007');
    expect(csv).not.toContain('GRN-0001');
    expect(csv).toContain('USD,250.00,,,0,0');
    fireEvent.change(screen.getByLabelText('Matching result'), { target: { value: 'exceptions' } });
    expect(screen.getByText('Price and quantity differ')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Search bills'), { target: { value: 'GRN-0002' } });
    expect(screen.getByText('No matching bills')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('3 of 3 loaded')).toBeTruthy();
  });

  it('keeps small differences visible and hides creation and revoked data from viewers', () => {
    const first = bill({});
    state.data = {
      ...matching,
      bills: [bill({ lines: [{ ...first.lines[0]!, received: 10.0006, ordered_price: 100.004 }] })],
    };
    const { rerender } = show();
    expect(screen.queryByText('Read a bill')).toBeNull();
    fireEvent.click(screen.getByText('Price and quantity differ'));
    expect(screen.getByText('10.0006')).toBeTruthy();
    expect(screen.getByText('USD 100.0040')).toBeTruthy();
    state.lastError = 'Access denied';
    state.lastErrorStatus = 403;
    rerender(
      <MemoryRouter>
        <BillMatchingPage />
      </MemoryRouter>,
    );
    expect(screen.queryByText('10.0006')).toBeNull();
    expect(screen.getByText('Access denied')).toBeTruthy();
  });
  it('counts the open bills by how they match', () => {
    show();
    const summary = within(screen.getByLabelText('Matching summary'));
    expect(summary.getByText('Exceptions')).toBeTruthy();
    expect(summary.getByText('Of 9 open supplier bills')).toBeTruthy();
    // Each tile shows its own count: 2 exceptions, 3 without a receipt, 5 awaiting, 4 matching.
    const tile = (label: string) =>
      summary.getByText(label).closest('dt')?.nextElementSibling?.textContent ?? '';
    expect(tile('Exceptions')).toContain('2');
    expect(tile('No goods receipt')).toContain('3');
    expect(tile('Received, not invoiced')).toContain('5');
    expect(tile('Match')).toContain('4');
    expect(summary.getByText('Received, not invoiced')).toBeTruthy();
    expect(summary.getByText('No goods receipt')).toBeTruthy();
  });

  it('lists each bill with its receipt, verdict and difference', () => {
    show();
    const table = within(screen.getByLabelText('Open supplier bills, exceptions first'));
    expect(table.getAllByText('Nile Paper Co.')).toHaveLength(3);
    expect(table.getByText('GRN-0001')).toBeTruthy();
    expect(table.getByText('PO-0001')).toBeTruthy();
    expect(table.getByText('Price and quantity differ')).toBeTruthy();
    expect(table.getByText('No goods receipt')).toBeTruthy();
    expect(table.getByText('Matches')).toBeTruthy();
    expect(table.getByText('$1,336.00')).toBeTruthy();
    expect(table.getByText('$1,100.00')).toBeTruthy();
    expect(table.getByText(/\+\s*\$236\.00/)).toBeTruthy();
    expect(table.getAllByText('Draft for 5 days')).toHaveLength(2);
    // The supplier's reference names a draft that has no number yet.
    expect(table.getByText(/^INV-2041 · /)).toBeTruthy();
    expect(table.getByText(/^BILL-0007 · /)).toBeTruthy();
  });

  it('opens a bill to its lines and what to do about it', () => {
    show();
    fireEvent.click(screen.getByText('Price and quantity differ'));
    const lines = within(screen.getByLabelText('Bill lines against the receipt'));
    expect(lines.getByText('Paper')).toBeTruthy();
    expect(lines.getByText('Billed more than received')).toBeTruthy();
    expect(lines.getByText('Above the ordered price')).toBeTruthy();
    expect(lines.getByText('$103.00')).toBeTruthy();
    expect(lines.getByText('$100.00')).toBeTruthy();
    expect(
      screen.getByText(
        /Lines are billed more than received, above the ordered price\. In all it charges \$236\.00 more/,
      ),
    ).toBeTruthy();
    expect(screen.getByText('Open the bill').closest('a')?.getAttribute('href')).toContain(
      'record=b-edited',
    );
    expect(screen.getByText('Bill total with tax: $1,336.00.')).toBeTruthy();
  });

  it('asks again when a tolerance is chosen', () => {
    show();
    expect(state.keys.at(-1)).toBe('entity:Invoice:bill-matching:0:0');
    fireEvent.click(screen.getByText('Price ±2%'));
    expect(state.keys.at(-1)).toBe('entity:Invoice:bill-matching:2:0');
    fireEvent.click(screen.getByText('Up to 5% over'));
    expect(state.keys.at(-1)).toBe('entity:Invoice:bill-matching:2:5');
  });

  it('shows no figures to compare for a bill in another currency than its receipt', () => {
    state.data = {
      ...matching,
      bills: [
        bill({
          bill_id: 'b-eur',
          currency: 'EUR',
          verdict: 'currency',
          billed: 1336,
          expected: 1100,
          variance: 236,
        }),
      ],
    };
    show();
    const table = within(screen.getByLabelText('Open supplier bills, exceptions first'));
    // Billed is shown; what was received and the difference are not: they are in another currency.
    expect(table.queryByText(/1,100\.00/)).toBeNull();
    expect(table.queryByText(/236\.00/)).toBeNull();
    fireEvent.click(table.getByText('Nile Paper Co.'));
    const lines = within(screen.getByLabelText('Bill lines against the receipt'));
    expect(lines.queryByText('Above the ordered price')).toBeNull();
    expect(lines.queryByText(/100\.00/)).toBeNull();
  });

  it('says when another bill on the receipt was counted first', () => {
    state.data = { ...matching, bills: [bill({ earlier_bills: 1 })] };
    show();
    fireEvent.click(screen.getByText('Price and quantity differ'));
    expect(screen.getByText(/^Another bill on this receipt comes before this one/)).toBeTruthy();
  });

  it('says so when a refresh fails and keeps the figures from before', () => {
    state.error = 'offline';
    show();
    expect(screen.getByRole('alert').textContent).toContain('Could not refresh (offline)');
    expect(screen.getByLabelText('Matching summary')).toBeTruthy();
  });

  it('says when nothing is open, and when the list is cut', () => {
    state.data = {
      ...matching,
      bills: [],
      summary: { ...matching.summary, bills: 0, exceptions: 0 },
    };
    const { unmount } = show();
    expect(screen.getByText('No open supplier bills')).toBeTruthy();
    unmount();

    state.data = { ...matching, truncated: true };
    show();
    expect(screen.getByText(/Showing the bills that most need a look\./)).toBeTruthy();
  });

  it('shows a failure to load', () => {
    state.data = null;
    state.error = 'offline';
    show();
    expect(screen.getByText('Could not match the bills')).toBeTruthy();
    expect(screen.queryByLabelText('Matching summary')).toBeNull();
  });
});
