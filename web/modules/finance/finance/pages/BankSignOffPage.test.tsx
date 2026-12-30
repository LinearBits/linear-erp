// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { BankSignOffPreview } from '../lib/bankSignOff';

const mocks = vi.hoisted(() => ({
  preview: undefined as unknown,
  previewError: null as string | null,
  keys: new Set<string>(),
  denied: new Set<string>(),
  call: vi.fn(async (_fn: string, _args: Record<string, unknown>): Promise<unknown> => ({})),
  accounts: [
    {
      id: 'bank',
      account_code: '1010',
      account_name: 'Bank',
      account_type: 'asset',
      account_subtype: 'cash',
    },
    {
      id: 'visa',
      account_code: '2050',
      account_name: 'Company Visa',
      account_type: 'liability',
      account_subtype: 'credit_card',
    },
  ],
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null) => {
    if (key) mocks.keys.add(key);
    const signOff = key?.startsWith('fn:getBankSignOff:');
    return {
      data: signOff
        ? mocks.preview
        : key === 'entity:Account:finance-all'
          ? { items: mocks.accounts, truncated: false }
          : undefined,
      error: signOff ? mocks.previewError : null,
      loading: false,
      reload: () => undefined,
    };
  },
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: () => undefined }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpCompany: () => undefined,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: (props: { readonly actions?: ReactNode; readonly children: ReactNode }) => (
    <section>
      {props.actions}
      {props.children}
    </section>
  ),
}));

import BankSignOffPage from './BankSignOffPage';

const preview = (more: Partial<BankSignOffPreview> = {}): BankSignOffPreview => ({
  account_id: 'bank',
  period_start: '2026-03-01',
  statement_date: '2026-03-31',
  opening_balance: 0,
  statement_total: 280,
  statement_lines: 3,
  unmatched_lines: 0,
  book_balance: 635,
  outstanding_total: -145,
  outstanding: [
    {
      ledger_id: 'late',
      journal_id: 'j2',
      journal_number: 'JE-2',
      date: '2026-04-01',
      description: 'Receipt',
      reference: '',
      amount: -145,
      later: true,
    },
  ],
  earlier: [
    {
      ledger_id: 'cheque',
      account_id: 'bank',
      journal_id: 'j1',
      journal_number: 'JE-1',
      date: '2026-02-25',
      description: 'Check 14',
      reference: '',
      amount: -60,
    },
  ],
  ...more,
});

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function open(query = 'account=bank&date=2026-03-31') {
  render(
    <MemoryRouter initialEntries={[`/sign?${query}`]}>
      <Routes>
        <Route path="/sign" element={<BankSignOffPage />} />
        <Route path="*" element={<Where />} />
      </Routes>
    </MemoryRouter>,
  );
}
const type = (label: RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const signOff = () => screen.getByRole('button', { name: /^Sign off/ }) as HTMLButtonElement;

beforeEach(() => {
  mocks.preview = preview();
  mocks.previewError = null;
  mocks.keys.clear();
  mocks.denied.clear();
  mocks.call.mockReset().mockResolvedValue({ id: 'so-1' });
});
afterEach(cleanup);

describe('Sign off a statement', () => {
  it('filters outstanding lines independently from the statement totals', () => {
    open();
    type(/^Opening balance/, '560');
    type(/^Closing balance/, '840');
    fireEvent.click(screen.getByText('Check 14'));
    fireEvent.change(screen.getByLabelText('Booking timing'), { target: { value: 'later' } });
    const table = screen.getByRole('table', { name: 'Ledger lines not on the statement yet' });
    expect(table.textContent).toContain('Receipt');
    expect(table.textContent).not.toContain('Check 14');
    expect(signOff().disabled).toBe(false);
    type(/^Find outstanding lines/, 'none');
    expect(screen.getByText('No matching ledger lines')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear line filters' }));
    expect(table.textContent).toContain('Check 14');
  });

  it('clears balances on statement changes and refuses impossible date ranges', () => {
    open();
    type(/^Opening balance/, '560');
    type(/^Closing balance/, '840');
    type(/^Last day of the statement/, '2026-03-28');
    expect(screen.getByLabelText(/^Closing balance/)).toHaveProperty('value', '');
    type(/^First day/, '2026-03-30');
    expect(screen.getByText(/Choose valid statement dates/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Sign off/ })).toBeNull();
    expect(mocks.keys).not.toContain('fn:getBankSignOff:bank:2026-03-30:2026-03-28');
  });

  it('walks a first statement to its sign-off', async () => {
    open();
    expect(mocks.keys).toContain('fn:getBankSignOff:bank:2026-03-01:2026-03-31');
    expect(signOff().disabled).toBe(true);
    type(/^Opening balance/, '560');
    type(/^Closing balance/, '840');
    expect(screen.getByText(/is not explained\. Tick the older lines/).textContent).toContain(
      '-$60.00',
    );
    expect(signOff().disabled).toBe(true);
    fireEvent.click(screen.getByRole('checkbox', { name: /Check 14/ }));
    expect(
      screen.getByRole('table', { name: 'Ledger lines not on the statement yet' }).textContent,
    ).toContain('Receipt (booked after the statement)');
    expect(signOff().disabled).toBe(false);
    fireEvent.click(signOff());
    await waitFor(() =>
      expect(screen.getByLabelText('Location').textContent).toBe(
        '/erp/finance/bank-sign-offs?record=so-1',
      ),
    );
    expect(mocks.call).toHaveBeenCalledWith('completeBankSignOff', {
      account_id: 'bank',
      statement_date: '2026-03-31',
      closing_balance: 840,
      period_start: '2026-03-01',
      opening_balance: 560,
      earlier_ledger_ids: ['cheque'],
    });
  });

  it('sends the person to the lines still to match and shows what does not add up', () => {
    mocks.preview = preview({ unmatched_lines: 2 });
    open();
    type(/^Opening balance/, '560');
    type(/^Closing balance/, '841');
    const link = screen.getByRole('link', { name: 'Match or post them' });
    expect(link.getAttribute('href')).toBe(
      '/erp/finance/bank-reconciliation?account=bank&from=2026-03-01&to=2026-03-31&lines=unmatched',
    );
    expect(screen.getByText(/come to \$840\.00\. A line is missing/)).toBeTruthy();
    type(/^Closing balance/, 'much');
    expect(screen.getByText('Enter the balance as a number.')).toBeTruthy();
  });

  it('carries a later statement on from the last one and keeps the page on a refusal', async () => {
    mocks.preview = preview({
      opening_balance: 560,
      book_balance: 695,
      earlier: [],
      previous: { id: 'p1', statement_date: '2026-02-28T00:00:00Z', closing_balance: 560 },
    });
    mocks.call.mockRejectedValueOnce(new Error('Someone matched a line.'));
    open();
    expect(screen.queryByLabelText(/^Opening balance/)).toBeNull();
    type(/^Closing balance/, '840');
    fireEvent.click(signOff());
    expect(await screen.findByText('Someone matched a line.')).toBeTruthy();
    expect(mocks.call.mock.calls[0]?.[1]).toEqual({
      account_id: 'bank',
      statement_date: '2026-03-31',
      closing_balance: 840,
    });
  });

  it('asks for a card statement as what is owed', () => {
    mocks.preview = preview({
      account_id: 'visa',
      statement_total: -50,
      book_balance: -180,
      outstanding_total: -30,
      outstanding: [],
      earlier: [],
    });
    open('account=visa&date=2026-03-31');
    type(/^Owed on the first day/, '100');
    type(/^Owed on the last day/, '150');
    expect(screen.getByText('Owed in the books').nextElementSibling?.textContent).toBe('$180.00');
    fireEvent.click(signOff());
    expect(mocks.call.mock.calls[0]?.[1]).toMatchObject({
      closing_balance: -150,
      opening_balance: -100,
    });
  });

  it('shows why a statement cannot be read, and hides signing off from a viewer', () => {
    mocks.preview = undefined;
    mocks.previewError = 'This account is signed off up to 2026-03-31.';
    open();
    expect(screen.getByText(/signed off up to 2026-03-31/)).toBeTruthy();
    cleanup();
    mocks.preview = preview();
    mocks.previewError = null;
    mocks.denied.add('journalentry:create');
    open();
    expect(screen.queryByRole('button', { name: /^Sign off/ })).toBeNull();
  });
});
