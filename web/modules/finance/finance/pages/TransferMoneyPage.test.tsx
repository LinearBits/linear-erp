// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  invoice: undefined as Record<string, unknown> | undefined,
  refused: new Set<string>(),
  accounts: [
    {
      id: 'bank',
      account_code: '1010',
      account_name: 'Bank',
      account_type: 'asset',
      account_subtype: 'cash',
    },
    {
      id: 'safe',
      account_code: '1060',
      account_name: 'Safe',
      account_type: 'asset',
      account_subtype: 'cash_in_transit',
    },
    {
      id: 'euro',
      account_code: '1011',
      account_name: 'Euro bank',
      account_type: 'asset',
      account_subtype: 'cash',
      currency: 'EUR',
    },
    {
      id: 'visa',
      account_code: '2050',
      account_name: 'Company Visa',
      account_type: 'liability',
      account_subtype: 'credit_card',
    },
    {
      id: 'rent',
      account_code: '6000',
      account_name: 'Rent',
      account_type: 'expense',
      account_subtype: 'rent',
    },
  ],
  call: vi.fn(async (_fn: string, _args: Record<string, unknown>): Promise<unknown> => ({})),
  create: vi.fn(async (_entity: string, record: Record<string, unknown>) => record),
  toast: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null) => ({
    data:
      key === 'entity:Account:finance-all'
        ? { items: mocks.accounts, truncated: false }
        : key?.startsWith('entity:Invoice:payment:')
          ? mocks.invoice
          : undefined,
    error: null,
    loading: false,
    reload: () => undefined,
  }),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  createEntity: mocks.create,
  getEntity: async () => ({}),
  listEntities: async () => ({ items: [], total: 0, hasMore: false }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.refused.has(permission),
  useErpCurrency: () => 'USD',
  useErpCompany: () => ({ timezone: 'UTC' }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
  ErpPanel: ({ children }: { readonly children: ReactNode }) => <div>{children}</div>,
}));

import RecordPaymentPage from './RecordPaymentPage';
import TransferMoneyPage from './TransferMoneyPage';

function Where() {
  const { pathname, search } = useLocation();
  return <output aria-label="Location">{`${pathname}${search}`}</output>;
}
const location = () => screen.getByRole('status', { name: 'Location' }).textContent ?? '';

function renderAt(node: ReactNode, query = '') {
  render(
    <MemoryRouter initialEntries={[`/erp/finance/page${query}`]}>
      <Routes>
        <Route path="*" element={node} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
}
const type = (label: RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const options = (label: RegExp) =>
  [...(screen.getByLabelText(label) as HTMLSelectElement).options].map((o) => o.textContent);

beforeEach(() => vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-22T09:00:00Z') }));
afterEach(() => {
  cleanup();
  mocks.invoice = undefined;
  mocks.refused.clear();
  vi.clearAllMocks();
  vi.useRealTimers();
});

describe('Transfer money', () => {
  it('calculates the arrival and restores the original reconciliation values', () => {
    renderAt(<TransferMoneyPage />, '?from=bank&to=euro&amount=100&reference=R9');
    type(/^Fee/, '2');
    type(/^Exchange rate/, '0.9');
    expect(screen.getByRole('button', { name: 'Record transfer' })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Apply rate' }));
    expect(screen.getByLabelText(/^Amount that arrived/)).toHaveProperty('value', '90.00');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Amount includes the fee' }));
    expect(screen.getByLabelText(/^Total debit/)).toHaveProperty('value', '102');
    expect(screen.getByText(/1 USD = 0.9 EUR/)).toBeTruthy();
    type(/^Reference/, 'R10');
    fireEvent.click(screen.getByRole('button', { name: 'Reset transfer' }));
    expect(screen.getByLabelText(/^Amount moved/)).toHaveProperty('value', '100');
    expect(screen.getByLabelText(/^Reference/)).toHaveProperty('value', 'R9');
    expect(screen.getByLabelText(/^Fee/)).toHaveProperty('value', '');
  });

  it('recalculates only derived arrivals when the principal changes', () => {
    renderAt(<TransferMoneyPage />, '?from=bank&to=euro&amount=100');
    type(/^Exchange rate/, '0.9');
    fireEvent.click(screen.getByRole('button', { name: 'Apply rate' }));
    type(/^Amount moved/, '200');
    expect(screen.getByLabelText(/^Amount that arrived/)).toHaveProperty('value', '180.00');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Amount includes the fee' }));
    type(/^Fee/, '10');
    expect(screen.getByLabelText(/^Amount that arrived/)).toHaveProperty('value', '171.00');
    type(/^Amount that arrived/, '170');
    type(/^Total debit/, '210');
    expect(screen.getByLabelText(/^Amount that arrived/)).toHaveProperty('value', '170');
  });

  it('shows the fee-exclusive exchange rate and clears old amounts when reversing currencies', () => {
    renderAt(<TransferMoneyPage />, '?from=bank&to=euro&amount=100');
    type(/^Fee/, '2');
    type(/^Amount that arrived/, '90');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Amount includes the fee' }));
    expect(screen.getByText('$102.00')).toBeTruthy();
    expect(screen.getByText(/1 USD = 0.9 EUR/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Swap accounts' }));
    expect(screen.getByLabelText(/^Money leaves/)).toHaveProperty('value', 'euro');
    expect(screen.getByLabelText(/^Money goes into/)).toHaveProperty('value', 'bank');
    expect(screen.getByLabelText(/^Total debit \(EUR\)/)).toHaveProperty('value', '');
    expect(screen.getByLabelText(/^Amount that arrived \(USD\)/)).toHaveProperty('value', '');
    expect(screen.getByLabelText(/^Fee/)).toHaveProperty('value', '');
  });

  it('rejects an ineligible account supplied by a link', () => {
    renderAt(<TransferMoneyPage />, '?from=rent&to=safe&amount=100');
    fireEvent.click(screen.getByRole('button', { name: 'Record transfer' }));
    expect(screen.getByText('Choose an available account.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
  });
  it('records the transfer with its fee and goes to the transfers list', async () => {
    renderAt(<TransferMoneyPage />);
    expect(options(/^Money leaves/)).toEqual([
      'Choose an account',
      '1010 Bank',
      '1060 Safe',
      '1011 Euro bank',
      '2050 Company Visa',
    ]);
    type(/^Money leaves/, 'safe');
    type(/^Money goes into/, 'bank');
    type(/^Amount moved \(USD\)/, '500');
    type(/^Fee/, '2.50');
    expect(screen.getByText('$502.50')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Record transfer' }));
    await waitFor(() => expect(location()).toBe('/erp/finance/transfers'));
    expect(mocks.call).toHaveBeenCalledWith('transferFunds', {
      from_account_id: 'safe',
      to_account_id: 'bank',
      amount: 500,
      currency: 'USD',
      received_currency: 'USD',
      fee_amount: 2.5,
      date: '2026-12-22',
      idempotency_key: expect.any(String),
    });
    expect(mocks.toast).toHaveBeenCalledWith('Transfer recorded', 'success');
  });

  it('asks what arrived in the other currency', () => {
    renderAt(<TransferMoneyPage />);
    expect(screen.queryByLabelText(/^Amount that arrived/)).toBeNull();
    type(/^Money leaves/, 'bank');
    type(/^Money goes into/, 'euro');
    type(/^Amount moved/, '100');
    fireEvent.click(screen.getByRole('button', { name: 'Record transfer' }));
    expect(mocks.call).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/^Amount that arrived \(EUR\)/).getAttribute('aria-invalid')).toBe(
      'true',
    );
  });

  it('retries a refused transfer with the same key and keeps what was typed', async () => {
    renderAt(<TransferMoneyPage />, '?from=bank&to=visa&amount=75&date=2026-12-19&reference=R9');
    mocks.call.mockRejectedValueOnce(new Error('The period is closed.'));
    const send = () => fireEvent.click(screen.getByRole('button', { name: 'Record transfer' }));
    send();
    expect((await screen.findByRole('alert')).textContent).toBe('The period is closed.');
    send();
    await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(2));
    const [first, second] = mocks.call.mock.calls.map((c) => c[1]);
    expect(second).toEqual(first);
    expect(first).toMatchObject({ amount: 75, date: '2026-12-19', reference: 'R9' });
  });

  it('returns to the reconciliation it was opened from', async () => {
    const back = encodeURIComponent('account=bank&from=2026-12-01&to=2026-12-31');
    renderAt(<TransferMoneyPage />, `?from=bank&to=safe&amount=10&reconcile=${back}`);
    fireEvent.click(screen.getByRole('button', { name: 'Record transfer' }));
    await waitFor(() =>
      expect(location()).toBe(
        '/erp/finance/bank-reconciliation?account=bank&from=2026-12-01&to=2026-12-31',
      ),
    );
  });
});

describe('Record payment', () => {
  it('fills whole and half balances in document currency without rounding away minor units', () => {
    mocks.invoice = { currency: 'KWD', balance_due: 27.125, invoice_number: 'INV-12' };
    renderAt(<RecordPaymentPage />, '?invoice=i1&amount=10');
    expect(screen.getByText(/Remaining after payment.*17\.125/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Use half' }));
    expect(screen.getByLabelText(/^Amount \(KWD\)/)).toHaveProperty('value', '13.563');
    fireEvent.click(screen.getByRole('button', { name: 'Use full balance' }));
    expect(screen.getByLabelText(/^Amount \(KWD\)/)).toHaveProperty('value', '27.125');
    expect(screen.getByText(/Remaining after payment.*0\.000/)).toBeTruthy();
  });

  it('requires a real date, corrects the time explicitly and rejects sub-cent amounts', () => {
    renderAt(<RecordPaymentPage />, '?party=c1&date=2026-02-30&amount=0.001');
    const submit = () =>
      fireEvent.submit(screen.getByLabelText(/^Amount/).closest('form') as HTMLFormElement);
    submit();
    expect(screen.getByText('Choose the payment date and time.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Use current time' }));
    submit();
    expect(screen.getByText(/Enter a positive amount/)).toBeTruthy();
    expect(mocks.create).not.toHaveBeenCalled();
  });

  it('hides unauthorized allocation options and blocks direct requests', () => {
    mocks.refused.add('payment:edit');
    mocks.refused.add('invoice:edit');
    renderAt(<RecordPaymentPage />, '?mode=allocate&payment=p1&invoice=i1');
    expect(screen.queryByText('Allocate existing payment')).toBeNull();
    expect(screen.getByRole('button', { name: 'Allocate payment' })).toHaveProperty(
      'disabled',
      true,
    );
    expect(screen.getByText('You need permission for this payment operation.')).toBeTruthy();
  });

  it('keeps blank allocation amounts out of the request', async () => {
    mocks.refused.add('invoice:view');
    renderAt(<RecordPaymentPage />, '?mode=allocate&payment=p1&invoice=i1');
    fireEvent.submit(screen.getByLabelText(/^Amount/).closest('form') as HTMLFormElement);
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('allocatePayment', {
        payment_id: 'p1',
        invoice_id: 'i1',
        idempotency_key: expect.any(String),
      }),
    );
  });
  it('names the account the money comes out of and the check number', async () => {
    renderAt(<RecordPaymentPage />, '?kind=disbursement&party=s1&amount=40');
    expect(options(/^Paid from/)).toEqual([
      'The usual account for this method',
      '1010 Bank',
      '1060 Safe',
      '1011 Euro bank',
      '2050 Company Visa',
    ]);
    type(/^Paid from/, 'euro');
    type(/^Check or transfer number/, ' CHQ-88 ');
    fireEvent.submit(screen.getByLabelText(/^Amount/).closest('form') as HTMLFormElement);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith(
        'Payment',
        expect.objectContaining({ payment_account_id: 'euro', reference_number: 'CHQ-88' }),
        expect.any(String),
      ),
    );
  });

  it('leaves the account out when none is chosen, and offers no company card for money in', async () => {
    renderAt(<RecordPaymentPage />, '?party=c1&amount=40');
    expect(options(/^Paid into/)).not.toContain('2050 Company Visa');
    fireEvent.submit(screen.getByLabelText(/^Amount/).closest('form') as HTMLFormElement);
    await waitFor(() => expect(mocks.create).toHaveBeenCalled());
    expect(mocks.create.mock.calls[0]?.[1]).not.toHaveProperty('payment_account_id');
    expect(mocks.create.mock.calls[0]?.[1]).not.toHaveProperty('reference_number');
  });

  it('fills the form in from a bank statement line', () => {
    renderAt(
      <RecordPaymentPage />,
      '?kind=receipt&account=bank&method=bank_transfer&amount=12.5&date=2026-12-15&reference=TT1',
    );
    const value = (label: RegExp) => (screen.getByLabelText(label) as HTMLInputElement).value;
    expect(value(/^Paid into/)).toBe('bank');
    expect(value(/^Method/)).toBe('bank_transfer');
    expect(value(/^Date/)).toBe('2026-12-15T12:00');
    expect(value(/^Check or transfer number/)).toBe('TT1');
  });
});
