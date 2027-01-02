// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => {
  const answers: Record<string, unknown> = {};
  const resource = (key: string | null) => {
    const name =
      key === null
        ? undefined
        : Object.keys(answers)
            .filter((prefix) => key.startsWith(prefix))
            .sort((a, b) => b.length - a.length)[0];
    return {
      data: name ? answers[name] : undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: () => undefined,
      updatedAt: name ? Date.now() : null,
    };
  };
  return {
    answers,
    resource,
    create: vi.fn(async (_entity: string, record: Record<string, unknown>) => record),
    call: vi.fn(async () => ({})),
    toast: vi.fn(),
  };
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null) => mocks.resource(key),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  listEntities: async () => ({ items: [], total: 0, hasMore: false }),
  getEntity: async () => ({}),
  createEntity: mocks.create,
  updateEntity: async () => ({}),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCompany: () => ({ id: 'co-1', name: 'Linear', currency: 'USD' }),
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
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
  ErpPanel: ({ children }: { readonly children: ReactNode }) => <div>{children}</div>,
}));

import GenerateTaxReturnPage from './GenerateTaxReturnPage';
import JournalEntryPage from './JournalEntryPage';
import RecordPaymentPage from './RecordPaymentPage';
import { recordPaymentPath } from '../lib/links';

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderAt(node: ReactNode, url = '/erp/finance/page') {
  mocks.answers['entity:Account:finance-all'] = {
    items: [
      { id: 'a1', account_code: '1000', account_name: 'Cash', account_type: 'asset' },
      { id: 'a2', account_code: '4000', account_name: 'Sales', account_type: 'revenue' },
    ],
    truncated: false,
  };
  render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path="*" element={node} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
}

const location = () => screen.getByRole('status', { name: 'Location' }).textContent ?? '';

afterEach(() => {
  cleanup();
  for (const key of Object.keys(mocks.answers)) delete mocks.answers[key];
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('Journal entry', () => {
  it('writes a new journal with its lines and balance check', () => {
    renderAt(<JournalEntryPage />);
    expect(screen.getByRole('table', { name: 'Journal lines' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Post journal' })).toBeTruthy();
  });

  it('asks before leaving a journal with unsaved edits', () => {
    renderAt(<JournalEntryPage />);
    fireEvent.click(screen.getByRole('link', { name: 'All journals' }));
    expect(location()).toBe('/erp/finance/journals');
    cleanup();
    renderAt(<JournalEntryPage />);
    fireEvent.change(screen.getByLabelText('Description'), { target: { value: 'Accrual' } });
    fireEvent.click(screen.getByRole('link', { name: 'All journals' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    expect(location()).toBe('/erp/finance/page');
  });

  it('asks before cancelling a saved draft, with a way to keep it', () => {
    mocks.answers['entity:JournalEntry:record:j1'] = {
      id: 'j1',
      status: 'draft',
      journal_number: 'JE-9',
      journal_date: '2026-11-20',
      updated_at: '2026-11-20T10:00:00Z',
      entries: [],
    };
    renderAt(<JournalEntryPage />, '/erp/finance/page?id=j1');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel draft' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Cancel journal JE-9?' });
    expect(within(dialog).getByRole('button', { name: 'Cancel draft' })).toBeTruthy();
    expect(within(dialog).queryByRole('button', { name: 'Cancel' })).toBeNull();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Keep draft' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(location()).toBe('/erp/finance/page?id=j1');
  });

  it('keeps what is typed while the reload after a save is on its way', async () => {
    const saved = {
      id: 'j1',
      status: 'draft',
      journal_number: 'JE-9',
      journal_date: '2026-11-20',
      description: 'Rent',
      updated_at: '2026-11-20T10:00:00Z',
      entries: [
        { account_id: 'a1', debit: 100.5, credit: 0 },
        { account_id: 'a2', debit: 0, credit: 100.5 },
      ],
    };
    const key = 'entity:JournalEntry:record:j1';
    mocks.answers[key] = saved;
    renderAt(<JournalEntryPage />, '/erp/finance/page?id=j1');
    const description = () => screen.getByLabelText('Description') as HTMLInputElement;
    const reference = () => screen.getByLabelText('Reference') as HTMLInputElement;
    expect(description().value).toBe('Rent');
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    await screen.findByRole('button', { name: 'Save draft' });

    fireEvent.change(description(), { target: { value: 'Rent, November' } });
    mocks.answers[key] = { ...saved, updated_at: '2026-11-20T10:05:00Z' };
    fireEvent.change(reference(), { target: { value: 'R-1' } });
    expect(description().value).toBe('Rent, November');
    expect(reference().value).toBe('R-1');

    mocks.answers[key] = {
      ...saved,
      description: 'Rent, by Sam',
      updated_at: '2026-11-20T10:09:00Z',
    };
    fireEvent.change(reference(), { target: { value: 'R-2' } });
    expect(description().value).toBe('Rent, by Sam');
    expect(reference().value).toBe('');
  });
});

describe('Deposit on an order', () => {
  const ORDER = {
    sales_order_id: 'so-1',
    number: 'SO-1',
    status: 'confirmed',
    customer_id: 'c',
    customer_name: 'Acme',
    currency: 'USD',
    total: 100,
    invoiced: 0,
    paid: 0,
    held: 0,
    awaiting_refund: 0,
    left_to_pay: 100,
    asked: 30,
    asked_left: 30,
    can_take: true,
    deposits: [],
  };

  it('takes money for the order a bank line paid', async () => {
    mocks.answers['sales:deposits:order:so-1'] = ORDER;
    renderAt(
      <RecordPaymentPage />,
      '/erp/finance/page?mode=deposit&order=so-1&account=a1&reference=TRX-5',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Record deposit' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith(
        'takeOrderDeposit',
        expect.objectContaining({
          sales_order_id: 'so-1',
          amount: 30,
          reference: 'TRX-5',
          payment_account_id: 'a1',
        }),
      ),
    );
    await waitFor(() => expect(location()).toContain('/erp/finance/payments'));
  });

  it('says why an order takes none', () => {
    mocks.answers['sales:deposits:order:so-1'] = {
      ...ORDER,
      can_take: false,
      take_refusal: 'This sales order is cancelled.',
    };
    renderAt(<RecordPaymentPage />, '/erp/finance/page?mode=deposit&order=so-1');
    expect(screen.getByText('This sales order is cancelled.')).toBeTruthy();
    expect(
      (screen.getByRole('button', { name: 'Record deposit' }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });

  it('locks Cancel and mode tabs while a deposit submission is in flight', async () => {
    let settle!: (value: unknown) => void;
    mocks.answers['sales:deposits:order:so-1'] = ORDER;
    mocks.call.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          settle = resolve;
        }),
    );
    renderAt(<RecordPaymentPage />, '/erp/finance/page?mode=deposit&order=so-1&account=a1');
    fireEvent.click(screen.getByRole('button', { name: 'Record deposit' }));
    const cancel = screen.getByRole('button', { name: 'Cancel' }) as HTMLButtonElement;
    expect(cancel.disabled).toBe(true);
    fireEvent.click(cancel);
    expect(location()).toBe('/erp/finance/page?mode=deposit&order=so-1&account=a1');
    fireEvent.click(screen.getByRole('tab', { name: /Record payment/i }));
    expect(location()).toContain('mode=deposit');
    settle({});
    await waitFor(() => expect(location()).toContain('/erp/finance/payments'));
  });
});

describe('Record payment', () => {
  it.each(['receivable', 'payable'] as const)(
    'pays the document amount in KWD from the %s worklist',
    async (side) => {
      mocks.answers['entity:Invoice:payment:kwd-doc'] = { currency: 'KWD', balance_due: 10.125 };
      const path = recordPaymentPath(side, {
        id: 'kwd-doc',
        party_id: 'party',
        amount: 12.15,
        foreign_amount: 10.125,
        currency: 'KWD',
      });
      renderAt(<RecordPaymentPage />, path);
      const amount = screen.getByRole('spinbutton', { name: /Amount \(KWD\)/ }) as HTMLInputElement;
      expect(amount.value).toBe('10.125');
      fireEvent.submit(amount.form as HTMLFormElement);
      await waitFor(() =>
        expect(mocks.create).toHaveBeenCalledWith(
          'Payment',
          expect.objectContaining({
            amount: 10.125,
            currency: 'KWD',
            reference_type: 'invoice',
            reference_id: 'kwd-doc',
            payment_type: side === 'receivable' ? 'receipt' : 'disbursement',
          }),
          expect.any(String),
        ),
      );
    },
  );

  it('sends the tax deducted from a supplier and says what goes out', async () => {
    const type = { id: 'w1', code: 'S', name: 'Services', rate: 3, minimum_amount: 0 };
    mocks.answers['fn:getPaymentWithholding:types:disbursement'] = { types: [type] };
    mocks.answers['fn:getPaymentWithholding:disbursement::s1:USD:auto:1140'] = {
      types: [type],
      withholding_type_id: 'w1',
      withholding_base: 1000,
      withholding_amount: 30,
      net_amount: 1110,
      below_minimum: false,
    };
    renderAt(
      <RecordPaymentPage />,
      '/erp/finance/record-payment?kind=disbursement&party=s1&amount=1140',
    );
    expect((screen.getByLabelText('Tax deducted') as HTMLInputElement).value).toBe('30');
    expect(screen.getByText(/1,110.00 goes out, after the tax/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Tax deducted'), { target: { value: '1140' } });
    const form = (screen.getByLabelText(/^Amount \(/) as HTMLInputElement).form as HTMLFormElement;
    fireEvent.submit(form);
    expect(screen.getByText('The tax must be less than the payment.')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Tax deducted'), { target: { value: '31' } });
    fireEvent.submit(form);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith(
        'Payment',
        expect.objectContaining({
          amount: 1140,
          withholding_type_id: 'w1',
          withholding_base: 1000,
          withholding_amount: 31,
        }),
        expect.any(String),
      ),
    );
  });

  it('says a supplier payment its approval chain kept pending went for approval', async () => {
    renderAt(<RecordPaymentPage />, '/erp/finance/record-payment?kind=disbursement&party=s1');
    const amount = screen.getByLabelText(/^Amount/) as HTMLInputElement;
    fireEvent.change(amount, { target: { value: '5000' } });
    mocks.create.mockImplementationOnce(async (_entity, record) => ({
      ...record,
      status: 'pending',
    }));
    fireEvent.submit(amount.form as HTMLFormElement);
    await waitFor(() =>
      expect(mocks.toast).toHaveBeenCalledWith('Payment sent for approval', 'success'),
    );
    expect(mocks.create).toHaveBeenCalledWith(
      'Payment',
      expect.objectContaining({ status: 'completed', supplier_id: 's1' }),
      expect.any(String),
    );
  });

  it("lists only the party's open invoices by number and fills in what is open", () => {
    const item = { kind: 'invoice', type: 'sales', date: '2026-12-01', currency: 'USD' };
    mocks.answers['fn:getOpenItems:receivable'] = {
      items: [
        {
          ...item,
          id: 'i1',
          number: 'INV-1',
          party_id: 'c',
          party_name: 'Sara',
          due_date: '2026-12-31',
          amount: 40,
          foreign_amount: 40,
        },
        {
          ...item,
          id: 'i2',
          number: 'INV-2',
          party_id: 'other',
          party_name: 'Omar',
          due_date: '2026-12-31',
          amount: 70,
          foreign_amount: 70,
        },
        {
          ...item,
          kind: 'payment',
          id: 'p1',
          number: 'PAY-1',
          party_id: 'c',
          party_name: 'Sara',
          due_date: '2026-12-01',
          amount: -5,
          foreign_amount: -5,
        },
      ],
    };
    renderAt(<RecordPaymentPage />, '/erp/finance/record-payment?party=c');
    const select = screen.getByRole('combobox', { name: /Invoice it pays/ }) as HTMLSelectElement;
    expect([...select.options].map((o) => o.text)).toEqual([
      'Choose an open invoice (optional)',
      'INV-1 · $40.00 open · due Dec 31, 2026',
    ]);
    fireEvent.change(select, { target: { value: 'i1' } });
    expect((screen.getByLabelText(/^Amount/) as HTMLInputElement).value).toBe('40');
    delete mocks.answers['fn:getOpenItems:receivable'];
  });

  it('sends a payment retried after a failure under the same key, and refuses nothing paid', async () => {
    mocks.create.mockClear();
    mocks.answers['entity:Invoice:payment:inv'] = { currency: 'USD', balance_due: 25 };
    renderAt(<RecordPaymentPage />, '/erp/finance/record-payment?invoice=inv&party=c');
    const amount = screen.getByLabelText(/^Amount/) as HTMLInputElement;
    const form = amount.form as HTMLFormElement;
    fireEvent.change(amount, { target: { value: '0' } });
    fireEvent.submit(form);
    expect(screen.getByText('Enter an amount greater than zero.')).toBeTruthy();
    expect(mocks.create).not.toHaveBeenCalled();

    fireEvent.change(amount, { target: { value: '25' } });
    mocks.create.mockRejectedValueOnce(new Error('Network error'));
    fireEvent.submit(form);
    await waitFor(() => expect(screen.getByText('Network error')).toBeTruthy());
    fireEvent.submit(form);
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(2));
    const [first, second] = mocks.create.mock.calls.map((call) => call[2]);
    expect(typeof first).toBe('string');
    expect(second).toBe(first);
  });

  it('sends the same payment again after a reload that lost the answer', async () => {
    mocks.answers['entity:Invoice:payment:inv'] = { currency: 'USD', balance_due: 25 };
    const pay = async (error?: Error) => {
      renderAt(<RecordPaymentPage />, '/erp/finance/record-payment?invoice=inv&party=c&amount=25');
      const before = mocks.create.mock.calls.length;
      if (error) mocks.create.mockRejectedValueOnce(error);
      fireEvent.submit((screen.getByLabelText(/^Amount/) as HTMLInputElement).form!);
      await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(before + 1));
      if (error) await waitFor(() => expect(screen.getByText(error.message)).toBeTruthy());
      else await waitFor(() => expect(location()).toContain('/payments'));
      cleanup();
      return mocks.create.mock.calls[before]![1] as Record<string, unknown>;
    };
    const lost = await pay(new Error('Network error'));
    const resent = await pay();
    expect(lost['idempotency_key']).toEqual(expect.any(String));
    expect(resent).toEqual(lost);
    const next = await pay();
    expect(next['idempotency_key']).not.toBe(lost['idempotency_key']);
  });

  it('retries an allocation under the same key', async () => {
    mocks.answers['entity:Invoice:payment:i'] = { currency: 'USD', balance_due: 40 };
    renderAt(
      <RecordPaymentPage />,
      '/erp/finance/record-payment?mode=allocate&invoice=i&payment=p',
    );
    const amount = screen.getByLabelText(/^Amount/) as HTMLInputElement;
    fireEvent.change(amount, { target: { value: '40' } });
    mocks.call.mockRejectedValueOnce(new Error('Network error'));
    const callsBefore = mocks.call.mock.calls.length;
    fireEvent.submit(amount.form as HTMLFormElement);
    await waitFor(() => expect(screen.getByText('Network error')).toBeTruthy());
    fireEvent.submit(amount.form as HTMLFormElement);
    await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(callsBefore + 2));
    const keys = mocks.call.mock.calls
      .slice(callsBefore)
      .map((call) => (call[1] as Record<string, unknown>)['idempotency_key']);
    expect(keys[0]).toEqual(expect.any(String));
    expect(keys[1]).toBe(keys[0]);
  });

  it('displays the selected invoice currency when entering from collections without an amount', () => {
    mocks.answers['entity:Invoice:payment:foreign-doc'] = { currency: 'EUR' };
    renderAt(<RecordPaymentPage />, '/erp/finance/record-payment?invoice=foreign-doc&party=c');
    expect(
      (screen.getByRole('spinbutton', { name: /Amount \(EUR\)/ }) as HTMLInputElement).value,
    ).toBe('');
  });

  it.each(['allocate', 'credit-note'])(
    'refuses a nonpositive %s allocation without applying the entire balance',
    async (mode) => {
      mocks.answers['entity:Invoice:payment:i'] = { currency: 'USD', balance_due: 40 };
      renderAt(
        <RecordPaymentPage />,
        `/erp/finance/record-payment?mode=${mode}&invoice=i&payment=p&creditNote=cn`,
      );
      const amount = screen.getByLabelText(/^Amount/) as HTMLInputElement;
      const callsBefore = mocks.call.mock.calls.length;
      for (const value of ['-1', '0']) {
        fireEvent.change(amount, { target: { value } });
        fireEvent.submit(amount.form as HTMLFormElement);
        expect(screen.getByText(/Enter a positive amount/)).toBeTruthy();
        expect(mocks.call).toHaveBeenCalledTimes(callsBefore);
      }
      fireEvent.change(amount, { target: { value: '' } });
      fireEvent.submit(amount.form as HTMLFormElement);
      await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(callsBefore + 1));
    },
  );

  it('puts a missing party on the party field and focuses it', () => {
    renderAt(<RecordPaymentPage />, '/erp/finance/page?amount=50');
    const submit = screen
      .getAllByRole('button', { name: 'Record payment' })
      .find((b) => b.getAttribute('type') === 'submit');
    fireEvent.click(submit as HTMLElement);
    expect(screen.getByText(/Choose the customer who paid/)).toBeTruthy();
    const invalid = document.querySelector('[aria-invalid="true"]');
    expect(invalid).not.toBeNull();
    expect(document.activeElement).toBe(invalid);
    fireEvent.change(screen.getByLabelText(/^Amount/), { target: { value: '60' } });
    expect(screen.getByText(/Choose the customer who paid/)).toBeTruthy();
  });

  it('keeps the operation in the URL', () => {
    renderAt(<RecordPaymentPage />);
    fireEvent.click(screen.getByRole('tab', { name: /Apply credit note/i }));
    expect(location()).toContain('mode=credit-note');
    const submits = screen
      .getAllByRole('button', { name: 'Apply credit note' })
      .filter((b) => b.getAttribute('type') === 'submit');
    expect(submits).toHaveLength(1);
  });

  it('leaves an untouched form at once, and asks once something was typed', () => {
    renderAt(<RecordPaymentPage />, '/erp/finance/page?amount=50');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(location()).toBe('/erp/finance/payments');
    cleanup();
    renderAt(<RecordPaymentPage />, '/erp/finance/page?amount=50');
    fireEvent.change(screen.getByLabelText(/^Amount/), { target: { value: '75' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    expect(location()).toBe('/erp/finance/page?amount=50');
  });
});

describe('Generate tax return', () => {
  it('previews the inclusive period and clears an optional deadline', () => {
    renderAt(<GenerateTaxReturnPage />, '/erp/finance/page?start=2024-02-01&end=2024-02-29');
    expect(screen.getByText('29 days')).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/^Pay by/), { target: { value: '2024-03-31' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear due date' }));
    expect(screen.getByLabelText(/^Pay by/)).toHaveProperty('value', '');
    fireEvent.click(screen.getByRole('button', { name: 'Last quarter' }));
    expect(screen.getByLabelText(/^From/)).toHaveProperty(
      'value',
      expect.stringMatching(/^\d{4}-(01|04|07|10)-01$/),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Last month' }));
    expect(screen.getByText(/^(28|29|30|31) days$/)).toBeTruthy();
  });

  it('submits a draft only once while the first request is pending', async () => {
    mocks.call.mockClear();
    renderAt(<GenerateTaxReturnPage />, '/erp/finance/page?start=2026-10-01&end=2026-10-31');
    const form = screen.getByLabelText(/^From/).closest('form')!;
    fireEvent.submit(form);
    fireEvent.submit(form);
    await waitFor(() => expect(location()).toContain('tax-returns'));
    expect(mocks.call).toHaveBeenCalledTimes(1);
  });

  it('puts a backwards period on the end date', () => {
    renderAt(<GenerateTaxReturnPage />, '/erp/finance/page?start=2026-10-01&end=2026-10-31');
    fireEvent.change(screen.getByLabelText(/^To/), { target: { value: '2026-09-01' } });
    fireEvent.click(screen.getByRole('button', { name: 'Generate return' }));
    expect(screen.getByText('The period starts after it ends.')).toBeTruthy();
    expect(screen.getByLabelText(/^To/).getAttribute('aria-invalid')).toBe('true');
    fireEvent.change(screen.getByLabelText(/^To/), { target: { value: '2026-10-31' } });
    expect(screen.queryByText('The period starts after it ends.')).toBeNull();
    expect(screen.getByLabelText(/^To/).getAttribute('aria-invalid')).toBeNull();
  });
});
