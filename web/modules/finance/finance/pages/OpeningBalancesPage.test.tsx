// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { OpeningBalances } from '../lib/openingBalances';

const mocks = vi.hoisted(() => ({
  call: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  invalidate: vi.fn(),
  set: { current: null as unknown },
  refused: new Set<string>(),
}));

const ACCOUNTS = [
  {
    id: 'bank',
    account_code: '1010',
    account_name: 'Bank Account',
    account_type: 'asset',
    is_active: true,
  },
  {
    id: 'equity',
    account_code: '3000',
    account_name: 'Owner’s Equity',
    account_type: 'equity',
    is_active: true,
  },
];
const accountList = {
  data: { items: ACCOUNTS, truncated: false },
  error: null,
  loading: false,
  reload: vi.fn(),
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: mocks.invalidate,
  useErpResource: (key: string | null) =>
    key?.startsWith('fn:getOpeningBalances')
      ? { data: mocks.set.current, error: null, loading: false, reload: vi.fn(), updatedAt: 1 }
      : key?.startsWith('entity:Account')
        ? accountList
        : { data: undefined, error: null, loading: false, reload: vi.fn() },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
  useErpSession: () => ({ status: 'ready', selection: { companyId: 'co-1' } }),
  useErpCan: () => (permission: string) => !mocks.refused.has(permission),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      {actions}
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    label: string;
    value: string;
    onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

import OpeningBalancesPage from './OpeningBalancesPage';

const CONTROL = { entered: null, documents: 0, difference: 0 };
const NONE: OpeningBalances = {
  id: '',
  status: 'none',
  cutover_date: '',
  revision: 0,
  lines: [],
  documents: [],
  currency: 'USD',
};
const checked = (patch: Partial<OpeningBalances>, check: object = {}): OpeningBalances => ({
  ...NONE,
  id: 'set-1',
  status: 'draft',
  cutover_date: '2025-12-31',
  revision: 1,
  check: {
    ready: true,
    problems: [],
    notes: [],
    debit: 5000,
    credit: 5000,
    difference: 0,
    receivable: CONTROL,
    payable: CONTROL,
    ...check,
  },
  ...patch,
});

const show = (set: OpeningBalances) => {
  mocks.set.current = set;
  return render(
    <MemoryRouter>
      <OpeningBalancesPage />
    </MemoryRouter>,
  );
};
const upload = (label: string, text: string) => {
  const file = new File([text], 'old-books.csv', { type: 'text/csv' });
  const input = screen
    .getAllByLabelText(label)
    .find((el): el is HTMLInputElement => el instanceof HTMLInputElement);
  if (!input) throw new Error(`no file input ${label}`);
  fireEvent.change(input, { target: { files: [file] } });
};

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-01-14T12:00:00Z') });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.useRealTimers();
  mocks.refused.clear();
});

describe('OpeningBalancesPage', () => {
  it('starts at the end of last month, reads both files, and sends the draft to be checked', async () => {
    show(NONE);
    expect((screen.getByLabelText(/^Cutover date/) as HTMLInputElement).value).toBe('2025-12-31');

    upload(
      'Read the trial balance from a CSV',
      'Account,Debit,Credit\nBank account,5000,\nVan,,5000\n',
    );
    expect(await screen.findByText(/Read 2 rows from old-books.csv/)).toBeTruthy();
    expect((screen.getByLabelText('Line 1 account') as HTMLSelectElement).value).toBe('bank');
    expect(screen.getByText('Choose an account for Van…')).toBeTruthy();
    upload(
      'Read unpaid customer invoices from a CSV',
      'Customer,Number,Date,Amount due\nAcme,A-1,2025-11-30,120\n',
    );
    expect(await screen.findByDisplayValue('A-1')).toBeTruthy();

    mocks.call.mockResolvedValueOnce(
      checked(
        {
          lines: [
            { account_id: 'bank', label: 'Bank account', debit: 5000, credit: 0 },
            { label: 'Van', debit: 0, credit: 5000 },
          ],
          documents: [
            {
              side: 'receivable',
              kind: 'invoice',
              party_id: 'c1',
              party_name: 'Acme Ltd',
              label: 'Acme',
              number: 'A-1',
              date: '2025-11-30',
              amount: 120,
            },
          ],
        },
        {
          ready: false,
          problems: [{ section: 'lines', row: 1, message: 'No account here is called "Van".' }],
        },
      ),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Save and check' }));
    expect(await screen.findByText('No account here is called "Van".')).toBeTruthy();
    expect(mocks.call).toHaveBeenCalledWith(
      'saveOpeningBalances',
      expect.objectContaining({
        cutover_date: '2025-12-31',
        revision: 0,
        lines: [
          { account_id: 'bank', label: 'Bank account', debit: 5000, credit: 0 },
          { account_id: '', label: 'Van', debit: 0, credit: 5000 },
        ],
      }),
    );
    expect(screen.getByText('Acme Ltd')).toBeTruthy();
    expect(screen.getByText('1 to correct')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Post' })).toHaveProperty('disabled', true);

    // Correcting the row clears its mark; the draft is checked again on saving.
    fireEvent.change(screen.getByLabelText('Line 2 account'), { target: { value: 'equity' } });
    expect(screen.queryByText('No account here is called "Van".')).toBeNull();
    expect(screen.getByText('Save to check again')).toBeTruthy();
  });

  it('says what is wrong with a file and keeps the rows there', async () => {
    show(checked({ lines: [{ account_id: 'bank', debit: 5, credit: 0 }] }));
    upload('Read the trial balance from a CSV', 'Account,Note\nBank,1\n');
    expect(await screen.findByText(/old-books.csv: No amount column/)).toBeTruthy();
    upload('Read the trial balance from a CSV', 'Account,Balance\nBank account,9\n');
    const dialog = within(await screen.findByRole('alertdialog'));
    expect((screen.getByLabelText('Line 1 debit') as HTMLInputElement).value).toBe('5');
    fireEvent.click(dialog.getByRole('button', { name: 'Replace' }));
    await waitFor(() =>
      expect((screen.getByLabelText('Line 1 debit') as HTMLInputElement).value).toBe('9'),
    );
  });

  it('undoes a CSV replacement and offers cutover presets', async () => {
    show(checked({ lines: [{ account_id: 'bank', debit: 5, credit: 0 }] }));
    upload('Read the trial balance from a CSV', 'Account,Balance\nBank account,9\n');
    fireEvent.click(await screen.findByRole('button', { name: 'Replace' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Undo import' }));
    expect(screen.getByLabelText('Line 1 debit')).toHaveProperty('value', '5');
    fireEvent.click(screen.getByRole('button', { name: 'End of last year' }));
    expect(screen.getByLabelText(/^Cutover date/)).toHaveProperty('value', '2025-12-31');
  });

  it('keeps an edited draft on a conflicting refresh and requires explicit replacement', () => {
    const view = show(checked({ lines: [{ account_id: 'bank', debit: 5, credit: 0 }] }));
    fireEvent.change(screen.getByLabelText('Line 1 debit'), { target: { value: '7' } });
    mocks.set.current = checked({
      revision: 2,
      lines: [{ account_id: 'bank', debit: 9, credit: 0 }],
    });
    view.rerender(
      <MemoryRouter>
        <OpeningBalancesPage />
      </MemoryRouter>,
    );
    expect(screen.getByLabelText('Line 1 debit')).toHaveProperty('value', '7');
    expect(screen.getByRole('button', { name: 'Save and check' })).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('button', { name: 'Review latest version' }));
    fireEvent.click(screen.getByRole('button', { name: 'Load latest' }));
    expect(screen.getByLabelText('Line 1 debit')).toHaveProperty('value', '9');
  });

  it('posts a difference only when it is confirmed', async () => {
    show(
      checked(
        { lines: [{ account_id: 'bank', debit: 5000, credit: 0 }] },
        { credit: 4000, difference: 1000 },
      ),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Post' }));
    const dialog = within(screen.getByRole('alertdialog'));
    expect(dialog.getByText(/differ by \$1,000\.00/)).toBeTruthy();
    mocks.call.mockResolvedValueOnce(
      checked({ status: 'posted', check: undefined, journal_id: 'j1' }),
    );
    fireEvent.click(dialog.getByRole('button', { name: 'Post with the difference' }));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Take back' })).toBeTruthy());
    expect(mocks.call).toHaveBeenCalledWith('postOpeningBalances', {
      id: 'set-1',
      revision: 1,
      accept_difference: true,
    });
    expect(mocks.invalidate).toHaveBeenCalledWith('entity:Invoice:');
  });

  it('takes posted balances back with a reason, and shows why when it is refused', async () => {
    show(checked({ status: 'posted', check: undefined, posted_at: '2026-01-10T09:00:00Z' }));
    fireEvent.click(screen.getByRole('button', { name: 'Take back' }));
    const sheet = within(screen.getByRole('dialog'));
    const send = sheet.getByRole('button', { name: 'Take back' });
    expect(send).toHaveProperty('disabled', true);
    fireEvent.change(sheet.getByLabelText(/^Reason/), { target: { value: 'Wrong day' } });
    mocks.call.mockRejectedValueOnce(new Error('A payment or credit is applied to A-1.'));
    fireEvent.click(send);
    expect(await sheet.findByText('A payment or credit is applied to A-1.')).toBeTruthy();
    mocks.call.mockResolvedValueOnce(checked({ revision: 1 }));
    fireEvent.click(send);
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(mocks.call).toHaveBeenLastCalledWith('reverseOpeningBalances', {
      id: 'set-1',
      reason: 'Wrong day',
    });
  });

  it('is read only for someone who may only look', () => {
    mocks.refused.add('journalentry:create');
    mocks.refused.add('journalentry:edit');
    show(NONE);
    expect(screen.getByText('No opening balances yet')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Save and check' })).toBeNull();
  });

  it('clears a stale exchange rate when an unpaid document returns to the base currency', () => {
    show(
      checked({
        documents: [
          {
            side: 'receivable',
            kind: 'invoice',
            party_id: 'c1',
            party_name: 'Acme Ltd',
            number: 'A-1',
            date: '2025-11-30',
            currency: 'EUR',
            rate: 1.15,
            amount: 100,
          },
        ],
      }),
    );
    const currencyInput = screen.getByLabelText('Invoice 1 currency') as HTMLInputElement;
    const rateInput = screen.getByLabelText('Invoice 1 exchange rate') as HTMLInputElement;
    fireEvent.change(rateInput, { target: { value: 'not-a-rate' } });
    fireEvent.change(currencyInput, { target: { value: 'USD' } });
    expect(rateInput.disabled).toBe(true);
    expect(rateInput.value).toBe('');
    fireEvent.change(currencyInput, { target: { value: 'GBP' } });
    expect(rateInput.disabled).toBe(false);
    expect(rateInput.value).toBe('');
  });
});
