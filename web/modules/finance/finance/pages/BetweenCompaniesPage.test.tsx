// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  answers: {} as Record<string, unknown>,
  denied: new Set<string>(),
  failures: new Map<string, number>(),
  call: vi.fn(async (_fn: string, _args: Record<string, unknown>): Promise<unknown> => ({})),
  toast: vi.fn(),
  invalidated: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: mocks.invalidated,
  useErpResource: (key: string | null) => ({
    data: key === null ? undefined : mocks.answers[key.split(':').slice(0, 2).join(':')],
    error:
      key && mocks.failures.has(key.split(':').slice(0, 2).join(':')) ? 'Could not refresh' : null,
    errorStatus: key ? mocks.failures.get(key.split(':').slice(0, 2).join(':')) : null,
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
  getEntity: async () => ({}),
  listEntities: async () => ({ items: [], total: 0, hasMore: false }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpCompany: () => ({ timezone: 'UTC' }),
  useErpSession: () => ({ status: 'ready', selection: { tenantId: 't1', companyId: 'c1' } }),
  useErpBootstrap: () => ({ data: { enabledModules: new Set(['customers', 'vendors']) } }),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import BetweenCompaniesPage from './BetweenCompaniesPage';

const company = (more: object = {}) => ({
  known: true,
  company_id: 'c2',
  name: 'North Co',
  currency: 'EUR',
  customer_id: 'cus',
  customer_name: 'North as customer',
  supplier_id: '',
  supplier_name: '',
  customer_there: false,
  supplier_there: true,
  can_pay: true,
  owed_to_us: [{ currency: 'USD', amount: 120 }],
  owed_by_us: [{ currency: 'EUR', amount: 40 }],
  ...more,
});
const paper = (id: string, more: object = {}) => ({
  id,
  number: `N-${id}`,
  type: 'sales',
  status: 'sent',
  date: '2026-12-01',
  currency: 'USD',
  total: 100,
  ...more,
});

const show = () =>
  render(
    <MemoryRouter>
      <BetweenCompaniesPage />
    </MemoryRouter>,
  );
const type = (label: RegExp | string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-22T09:00:00Z') });
  mocks.answers = {
    'fn:getSisterCompanies': { companies: [company()] },
    'fn:getSisterDocuments': { rows: [], more: false, unreadable: 0 },
    'fn:getSisterPayments': { items: [], more: false },
    'fn:getSisterPaymentChoices': {
      currency: 'EUR',
      bills: [
        {
          id: 'b1',
          number: 'B-1',
          supplier: 'Power',
          due_on: '2026-12-30',
          currency: 'EUR',
          balance: 75,
        },
      ],
      expenses: [{ id: 'rent', code: '6100', name: 'Rent' }],
      money_accounts: [{ id: 'nbank', code: '1010', name: 'North bank' }],
      owed_by_us: [{ currency: 'EUR', amount: 40 }],
    },
    'entity:Account': {
      items: [
        {
          id: 'bank',
          account_code: '1010',
          account_name: 'Bank',
          account_type: 'asset',
          account_subtype: 'cash',
        },
      ],
      truncated: false,
    },
  };
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.denied.clear();
  mocks.failures.clear();
  vi.useRealTimers();
});

describe('Between companies', () => {
  it('hides a refused company snapshot and prevents drafting on stale invoices', () => {
    mocks.failures.set('fn:getSisterCompanies', 403);
    mocks.failures.set('fn:getSisterDocuments', 503);
    mocks.answers['fn:getSisterDocuments'] = {
      rows: [
        {
          state: 'no_bill',
          direction: 'out',
          company_id: 'c2',
          name: 'South Co',
          invoice: paper('1'),
          bill: null,
        },
      ],
      more: false,
      unreadable: 0,
    };
    show();
    expect(screen.queryByText('North as customer')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Record a payment for North Co' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Draft the bill of N-1' })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('prevents recording against stale payment choices', () => {
    mocks.failures.set('fn:getSisterPaymentChoices', 503);
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Record a payment for North Co' }));
    expect(screen.getByRole('button', { name: 'Record payment' })).toHaveProperty('disabled', true);
  });

  it('checks source and destination accounts again after a refresh', () => {
    const view = show();
    fireEvent.click(screen.getByRole('button', { name: 'Record a payment for North Co' }));
    fireEvent.click(
      within(screen.getByRole('radiogroup', { name: 'What you did' })).getByRole('radio', {
        name: 'Paid them back',
      }),
    );
    type(/^Arrives in/, 'nbank');
    type(/^Money leaves/, 'bank');
    const refresh = () =>
      view.rerender(
        <MemoryRouter>
          <BetweenCompaniesPage />
        </MemoryRouter>,
      );
    const send = () => fireEvent.click(screen.getByRole('button', { name: 'Record payment' }));
    mocks.failures.set('entity:Account', 403);
    refresh();
    expect(screen.getByRole('button', { name: 'Record payment' })).toHaveProperty('disabled', true);
    mocks.failures.delete('entity:Account');
    const accounts = mocks.answers['entity:Account'];
    mocks.answers['entity:Account'] = { items: [] };
    refresh();
    send();
    expect(screen.getByText('Choose an available source account.')).toBeTruthy();
    mocks.answers['entity:Account'] = accounts;
    mocks.answers['fn:getSisterPaymentChoices'] = {
      ...(mocks.answers['fn:getSisterPaymentChoices'] as object),
      money_accounts: [],
    };
    refresh();
    send();
    expect(screen.getByText('Choose the account the money arrives in.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('narrows invoice issues by company, reference and discrepancy type', () => {
    const row = {
      state: 'no_bill',
      direction: 'in',
      company_id: 'c2',
      name: 'North Co',
      invoice: paper('1'),
      bill: null,
    };
    mocks.answers['fn:getSisterDocuments'] = {
      rows: [
        row,
        {
          ...row,
          state: 'differs',
          name: 'South Co',
          invoice: paper('2'),
          bill: paper('3', { type: 'purchase' }),
        },
      ],
      more: false,
      unreadable: 0,
    };
    show();
    type('Search invoice differences', 'n-3');
    expect(screen.queryByRole('link', { name: 'N-1' })).toBeNull();
    expect(screen.getByRole('link', { name: 'N-3' })).toBeTruthy();
    type('Invoice issue', 'no_bill');
    expect(screen.getByText('No matching invoices in this list.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear invoice filters' }));
    expect(screen.getByRole('link', { name: 'N-1' })).toBeTruthy();
    type('Search invoice differences', 'South Co');
    expect(screen.queryByRole('link', { name: 'N-1' })).toBeNull();
    expect(screen.getByRole('link', { name: 'N-2' })).toBeTruthy();
  });

  it('does not claim all invoices agree when some could not be compared', () => {
    mocks.answers['fn:getSisterDocuments'] = { rows: [], more: false, unreadable: 1 };
    show();
    expect(screen.getByText('No differences found in the invoices compared.')).toBeTruthy();
    expect(screen.queryByText(/Every invoice between your companies/)).toBeNull();
  });

  it('says which customer and supplier another company is', async () => {
    show();
    expect(screen.getByText('They owe you $120.00. You owe them €40.00')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull();
    type('North Co as a supplier', 'ven');
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('setSisterCompany', {
        company_id: 'c2',
        customer_id: 'cus',
        supplier_id: 'ven',
      }),
    );
    await waitFor(() => expect(mocks.toast).toHaveBeenCalledWith('North Co saved', 'success'));
  });

  it('names nothing of a company the viewer has no role in', () => {
    mocks.answers['fn:getSisterCompanies'] = {
      companies: [
        company({ known: false, name: undefined, company_id: undefined, can_pay: false }),
      ],
    };
    show();
    const item = screen.getByRole('listitem');
    expect(item.textContent).toBe(
      'North as customer is another company of your workspace that you have no role in.',
    );
    expect(within(item).queryByRole('button')).toBeNull();
  });

  it('drafts the missing bill, from either side', async () => {
    mocks.answers['fn:getSisterDocuments'] = {
      rows: [
        {
          state: 'no_bill',
          direction: 'out',
          company_id: 'c2',
          name: 'North Co',
          invoice: paper('1'),
          bill: null,
        },
        {
          state: 'no_bill',
          direction: 'in',
          company_id: 'c2',
          name: 'North Co',
          invoice: paper('2'),
          bill: null,
        },
        {
          state: 'differs',
          direction: 'in',
          company_id: 'c2',
          name: 'North Co',
          invoice: paper('3'),
          bill: paper('4', { type: 'purchase', total: 90 }),
        },
      ],
      more: false,
      unreadable: 1,
    };
    mocks.call.mockImplementation(async () => ({
      company_id: 'c2',
      name: 'North Co',
      bill: paper('9', { type: 'purchase' }),
      already_there: false,
      differs: false,
    }));
    show();
    const table = screen.getByRole('table', { name: 'Invoices that do not match' });
    expect(within(table).getByRole('link', { name: 'N-3' }).getAttribute('href')).toBe(
      '/erp/sales/invoices?record=3&tenant=t1&company=c2',
    );
    expect(within(table).getByRole('link', { name: 'N-4' }).getAttribute('href')).toBe(
      '/erp/finance/bills?record=4',
    );
    expect(within(table).getAllByRole('button')).toHaveLength(2);
    fireEvent.click(within(table).getByRole('button', { name: 'Draft the bill of N-1' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('draftSisterBill', { invoice_id: '1' }),
    );
    await waitFor(() =>
      expect(mocks.toast).toHaveBeenCalledWith(
        'Drafted in North Co. Someone there issues it.',
        'success',
      ),
    );
    fireEvent.click(within(table).getByRole('button', { name: 'Draft the bill of N-2' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('draftSisterBill', {
        invoice_id: '2',
        company_id: 'c2',
      }),
    );
  });

  it('records a bill paid for the other company, once', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Record a payment for North Co' }));
    const send = () => fireEvent.click(screen.getByRole('button', { name: 'Record payment' }));
    send();
    expect(mocks.call).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/^Their bill/).getAttribute('aria-invalid')).toBe('true');
    type(/^Their bill/, 'b1');
    type(/^Money leaves/, 'bank');
    type(/^Amount \(EUR\)/, '80');
    send();
    expect(screen.getByText('That is more than is open on the bill.')).toBeTruthy();
    type(/^Amount \(EUR\)/, '75');
    mocks.call.mockRejectedValueOnce(new Error('The period is closed.'));
    send();
    expect((await screen.findByRole('alert')).textContent).toBe('The period is closed.');
    send();
    await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(2));
    const [first, second] = mocks.call.mock.calls.map((c) => c[1]);
    expect(second).toEqual(first);
    expect(first).toEqual({
      company_id: 'c2',
      kind: 'bill',
      account_id: 'bank',
      amount: 75,
      currency: 'EUR',
      date: '2026-12-22',
      bill_id: 'b1',
      idempotency_key: expect.any(String),
    });
  });

  it('offers to pay back what is owed and no more', () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Record a payment for North Co' }));
    fireEvent.click(
      within(screen.getByRole('radiogroup', { name: 'What you did' })).getByRole('radio', {
        name: 'Paid them back',
      }),
    );
    expect((screen.getByLabelText(/^Amount \(EUR\)/) as HTMLInputElement).value).toBe('40');
    type(/^Arrives in/, 'nbank');
    type(/^Money leaves/, 'bank');
    type(/^Amount \(EUR\)/, '41');
    fireEvent.click(screen.getByRole('button', { name: 'Record payment' }));
    expect(screen.getByText('That is more than you owe them.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('restores the open balance in the selected currency and rejects impossible dates', () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Record a payment for North Co' }));
    type(/^Their bill/, 'b1');
    type(/^Money leaves/, 'bank');
    type(/^Amount \(EUR\)/, '10');
    fireEvent.click(screen.getByRole('button', { name: 'Use full balance €75.00' }));
    expect(screen.getByLabelText(/^Amount \(EUR\)/)).toHaveProperty('value', '75');
    type(/^Date/, '2026-02-30');
    fireEvent.click(screen.getByRole('button', { name: 'Record payment' }));
    expect(screen.getByText('Enter the day the money was paid.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    fireEvent.click(
      within(screen.getByRole('radiogroup', { name: 'What you did' })).getByRole('radio', {
        name: 'Paid them back',
      }),
    );
    type(/^Amount \(EUR\)/, '12');
    fireEvent.click(screen.getByRole('button', { name: 'Use full balance €40.00' }));
    expect(screen.getByLabelText(/^Amount \(EUR\)/)).toHaveProperty('value', '40');
  });

  it('filters payments without revealing a hidden company and keeps a path back from an empty page', () => {
    const payment = {
      id: 'p1',
      number: 'ICP-1',
      paid: true,
      kind: 'advance',
      status: 'posted',
      date: '2026-12-02',
      amount: 50,
      currency: 'USD',
      journal_id: 'j1',
      account: 'Bank',
      known: true,
      name: 'North Co',
      reference: 'TR-11',
      can_void: true,
    };
    mocks.answers['fn:getSisterPayments'] = {
      items: [
        payment,
        {
          ...payment,
          id: 'p2',
          number: 'ICP-2',
          known: false,
          name: 'Hidden Co',
          paid: false,
          reference: 'TR-22',
        },
      ],
      more: true,
    };
    const page = show();
    type('Payment direction or status', 'received');
    expect(screen.queryByRole('link', { name: 'ICP-1' })).toBeNull();
    expect(screen.getByRole('link', { name: 'ICP-2' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Take ICP-2 back' })).toBeNull();
    type('Search payments on this page', 'Hidden Co');
    expect(screen.getByText('No matching payments on this page.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear payment filters' }));
    type('Search payments on this page', 'TR-11');
    expect(screen.getByRole('link', { name: 'ICP-1' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Older' }));
    mocks.answers['fn:getSisterPayments'] = { items: [], more: false };
    page.rerender(
      <MemoryRouter>
        <BetweenCompaniesPage />
      </MemoryRouter>,
    );
    expect(screen.getByText('No older payments.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Newer' }));
    expect(screen.getByText('Nothing was paid between the companies yet.')).toBeTruthy();
  });

  it('takes a payment back for a reason', async () => {
    const payment = {
      id: 'p1',
      number: 'ICP-1',
      paid: true,
      kind: 'advance',
      status: 'posted',
      date: '2026-12-02',
      amount: 50,
      currency: 'USD',
      journal_id: 'j1',
      account: 'Bank',
      known: true,
      name: 'North Co',
      can_void: true,
    };
    mocks.answers['fn:getSisterPayments'] = {
      items: [
        payment,
        {
          ...payment,
          id: 'p2',
          number: 'ICP-2',
          paid: false,
          known: false,
          name: undefined,
          can_void: false,
        },
      ],
      more: false,
    };
    show();
    const table = screen.getByRole('table', { name: 'Payments between companies' });
    expect(within(table).getByText('Sent money to North Co')).toBeTruthy();
    expect(within(table).getByText('Another company sent you money')).toBeTruthy();
    fireEvent.click(within(table).getByRole('button', { name: 'Take ICP-1 back' }));
    const confirm = screen.getByRole('button', { name: 'Take it back' }) as HTMLButtonElement;
    expect(confirm.disabled).toBe(true);
    type(/^Reason/, ' wrong company ');
    fireEvent.click(confirm);
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('voidSisterPayment', {
        payment_id: 'p1',
        reason: 'wrong company',
      }),
    );
  });

  it('hides what the viewer may not see or do', () => {
    for (const p of ['invoice:view', 'journalentry:create', 'account:edit']) mocks.denied.add(p);
    show();
    expect(screen.queryByText('Invoices that do not match')).toBeNull();
    expect(screen.queryByRole('button', { name: /^Record a payment/ })).toBeNull();
    expect(screen.queryByLabelText('North Co as a customer')).toBeNull();
    expect(screen.getByText('North as customer')).toBeTruthy();
  });
});
