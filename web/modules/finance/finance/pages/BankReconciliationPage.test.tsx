// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { BankLedgerLine, BankReconciliation, BankStatementLine } from '../lib/bankStatement';

const mocks = vi.hoisted(() => ({
  answers: {} as Record<string, unknown>,
  keys: new Set<string>(),
  review: vi.fn<(request: Record<string, unknown>) => BankReconciliation | undefined>(),
  denied: new Set<string>(),
  call: vi.fn(async (_fn: string, _args: Record<string, unknown>): Promise<unknown> => ({})),
  create: vi.fn(async (_entity: string, _row: Record<string, unknown>): Promise<unknown> => ({})),
  toast: vi.fn(),
  refresh: vi.fn(),
  saveBlob: vi.fn<(file: Blob, name: string) => void>(),
}));

vi.mock('@erp-platform/api/attachments', () => ({ saveBlob: mocks.saveBlob }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: mocks.refresh,
  useErpResource: (key: string | null) => {
    if (key) mocks.keys.add(key);
    const name = Object.keys(mocks.answers).find((prefix) => key?.startsWith(prefix));
    return {
      data:
        name === 'fn:getBankReconciliation:' && key
          ? (mocks.review(JSON.parse(key.slice(name.length))) ?? mocks.answers[name])
          : name
            ? mocks.answers[name]
            : undefined,
      error: null,
      loading: false,
      updatedAt: null,
      reload: () => undefined,
    };
  },
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  createEntity: mocks.create,
}));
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

import BankReconciliationPage from './BankReconciliationPage';

const account = (id: string, code: string, name: string, type: string, subtype: string) => ({
  id,
  account_code: code,
  account_name: name,
  account_type: type,
  account_subtype: subtype,
  is_active: true,
});
const statement = (id: string, amount: number, more: Partial<BankStatementLine> = {}) => ({
  id,
  account_id: 'bank',
  statement_date: '2026-11-04T00:00:00Z',
  description: `Line ${id}`,
  reference: '',
  amount,
  ...more,
});
const ledger = (id: string, amount: number, more: Partial<BankLedgerLine> = {}) => ({
  ledger_id: id,
  account_id: 'bank',
  journal_id: `j-${id}`,
  journal_number: `JE-${id}`,
  date: '2026-11-03T00:00:00Z',
  description: `Receipt ${id}`,
  reference: '',
  amount,
  ...more,
});

function reconciliation(data: Partial<BankReconciliation>) {
  mocks.answers['fn:getBankReconciliation:'] = {
    account_id: 'bank',
    from: '2026-11-01',
    to: '2026-11-30',
    statement_lines: [],
    ledger_lines: [],
    earlier_lines: [],
    suggestions: [],
    book_balance: 0,
    statement_total: 0,
    unmatched_statement: 0,
    unmatched_ledger: 0,
    ...data,
  };
}

function open(url = '/?account=bank&from=2026-11-01&to=2026-11-30') {
  render(
    <MemoryRouter initialEntries={[url]}>
      <BankReconciliationPage />
    </MemoryRouter>,
  );
}
const sheet = () => within(screen.getByRole('dialog'));

beforeEach(() => {
  mocks.answers = {
    'entity:Account:finance-all': {
      items: [
        account('bank', '1010', 'Bank', 'asset', 'cash'),
        account('safe', '1060', 'Safe', 'asset', 'cash_in_transit'),
        account('ar', '1100', 'Receivables', 'asset', 'accounts_receivable'),
        account('visa', '2050', 'Company Visa', 'liability', 'credit_card'),
        account('interest', '4900', 'Interest', 'revenue', 'other_income'),
        account('fees', '6700', 'Bank Charges', 'expense', 'bank_charges'),
      ],
      truncated: false,
    },
    'fn:getPostingAccounts:': { items: [{ symbol: 'bank_charges', account_id: 'fees' }] },
  };
  mocks.keys.clear();
  mocks.review.mockReset();
  mocks.denied.clear();
  mocks.call.mockReset().mockResolvedValue({});
  mocks.create.mockReset().mockResolvedValue({});
  mocks.toast.mockClear();
  mocks.refresh.mockClear();
  mocks.saveBlob.mockClear();
});
afterEach(cleanup);

describe('Bank reconciliation', () => {
  it('offers the accounts a statement comes for: banks, cash and company cards', () => {
    reconciliation({});
    open();
    const names = within(screen.getByLabelText('Account')).getAllByRole('option');
    expect(names.map((o) => o.textContent)).toEqual(['1010 Bank', '2050 Company Visa']);
  });

  it('renders only the selected option of long lists until a picker is focused', () => {
    reconciliation({
      statement_lines: [statement('one', 42), statement('two', 42)],
      ledger_lines: Array.from({ length: 100 }, (_, i) => ledger(String(i), 42)),
      suggestions: [{ statement_line_id: 'one', ledger_id: '67' }],
    });
    open();
    const [first, second] = screen.getAllByLabelText('Ledger line to match') as HTMLSelectElement[];
    expect(first!.options.length).toBe(1);
    expect(first!.value).toBe('67');
    expect(second!.value).toBe('0');
    fireEvent.focus(first!);
    expect(first!.options.length).toBe(100);
    expect(second!.options.length).toBe(1);
    fireEvent.change(first!, { target: { value: '81' } });
    fireEvent.blur(first!);
    expect(first!.options.length).toBe(1);
    expect(first!.value).toBe('81');
  });

  it('matches one statement line to several ledger lines and posts the fee', async () => {
    reconciliation({
      statement_lines: [statement('s1', 985)],
      ledger_lines: [ledger('a', 600), ledger('b', 400)],
      earlier_lines: [ledger('old', 12, { date: '2026-10-28T00:00:00Z' })],
    });
    open();
    fireEvent.click(screen.getByRole('button', { name: /^Match or post: Line s1/ }));
    expect(
      within(sheet().getByRole('group', { name: /^Ledger lines/ })).getAllByRole('checkbox'),
    ).toHaveLength(3);
    fireEvent.click(sheet().getByRole('checkbox', { name: /Receipt a/ }));
    fireEvent.click(sheet().getByRole('checkbox', { name: /Receipt b/ }));
    expect(sheet().getByRole('status').textContent).toContain('Difference to post-$15.00');
    const postTo = sheet().getByLabelText(/^Post the difference to/) as HTMLSelectElement;
    expect(postTo.value).toBe('fees');
    expect(
      within(postTo)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Choose an account', '6700 Bank Charges', '4900 Interest']);
    fireEvent.click(sheet().getByRole('button', { name: 'Match and post the difference' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(mocks.call).toHaveBeenCalledWith('matchBankStatementLines', {
      statement_line_id: 's1',
      ledger_ids: ['a', 'b'],
      difference_account_id: 'fees',
    });
    expect(mocks.refresh).toHaveBeenCalledWith('fn:getBankReconciliation:');
    expect(mocks.refresh).toHaveBeenCalledWith('entity:JournalEntry:');
  });

  it('posts a whole line only once an account is chosen, and keeps the sheet on an error', async () => {
    reconciliation({ statement_lines: [statement('s1', 3.2, { description: 'Interest' })] });
    open();
    fireEvent.click(screen.getByRole('button', { name: /^Match or post/ }));
    fireEvent.click(sheet().getByRole('button', { name: 'Post and match' }));
    expect(await sheet().findByText('Choose the account.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    mocks.call.mockRejectedValueOnce(new Error('The period is closed.'));
    fireEvent.change(sheet().getByLabelText(/^Post it to/), { target: { value: 'interest' } });
    fireEvent.click(sheet().getByRole('button', { name: 'Post and match' }));
    expect(await sheet().findByText('The period is closed.')).toBeTruthy();
    const links = sheet().getAllByRole('link') as HTMLAnchorElement[];
    const transfer = new URL(links[0]?.getAttribute('href') ?? '', 'http://x');
    expect(transfer.pathname).toBe('/erp/finance/transfer-money');
    expect(transfer.searchParams.get('to')).toBe('bank');
    expect(transfer.searchParams.get('amount')).toBe('3.2');
    expect(transfer.searchParams.get('reconcile')).toContain('from=2026-11-01');
    expect(links[1]?.getAttribute('href')).toContain('kind=receipt');
  });

  it('settles a card payout with the likely days ticked and the fee worked out', async () => {
    reconciliation({ statement_lines: [statement('s1', 970, { description: 'ACME PAY' })] });
    mocks.answers['fn:getUnsettledCardSales:'] = {
      lines: [
        ledger('c1', 600, { date: '2026-11-01T00:00:00Z' }),
        ledger('c2', 450, { date: '2026-11-02T00:00:00Z' }),
        ledger('refund', -50, { date: '2026-11-02T00:00:00Z' }),
        ledger('c3', 70),
      ],
      total: 1070,
      truncated: false,
    };
    open();
    fireEvent.click(screen.getByRole('button', { name: /^Match or post/ }));
    fireEvent.click(sheet().getByRole('button', { name: 'Card payout' }));
    expect(mocks.keys).toContain('fn:getUnsettledCardSales:2026-08-06:2026-11-04');
    expect(sheet().getByRole('status').textContent).toContain('Fee kept by the card company$30.00');
    fireEvent.click(sheet().getByRole('checkbox', { name: /Nov 1/ }));
    expect(sheet().getByText(/more than the sales ticked/)).toBeTruthy();
    fireEvent.click(sheet().getByRole('button', { name: 'Record payout' }));
    expect(mocks.call).not.toHaveBeenCalled();
    fireEvent.click(sheet().getByRole('checkbox', { name: /Nov 1/ }));
    mocks.call.mockRejectedValueOnce(new Error('Offline'));
    fireEvent.click(sheet().getByRole('button', { name: 'Record payout' }));
    expect(await sheet().findByText('Offline')).toBeTruthy();
    fireEvent.click(await sheet().findByRole('button', { name: 'Record payout' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    const [first, second] = mocks.call.mock.calls.map(([, args]) => args);
    expect(first).toMatchObject({ statement_line_id: 's1', ledger_ids: ['c1', 'c2', 'refund'] });
    expect(second).toEqual(first);
    expect(first?.['idempotency_key']).toBeTruthy();
  });

  it('records a payout no statement shows yet', async () => {
    reconciliation({});
    mocks.answers['fn:getUnsettledCardSales:'] = {
      lines: [ledger('c1', 100)],
      total: 100,
      truncated: false,
    };
    open();
    fireEvent.click(screen.getByRole('button', { name: 'Card payout' }));
    fireEvent.click(sheet().getByRole('button', { name: 'Record payout' }));
    expect(await sheet().findByText('Enter what arrived in the bank.')).toBeTruthy();
    fireEvent.change(sheet().getByLabelText(/^Amount that arrived/), { target: { value: '97.5' } });
    fireEvent.click(sheet().getByRole('button', { name: 'Record payout' }));
    await waitFor(() => expect(mocks.call).toHaveBeenCalled());
    expect(mocks.call.mock.calls[0]?.[1]).toMatchObject({
      bank_account_id: 'bank',
      received_amount: 97.5,
      ledger_ids: ['c1'],
    });
  });

  it('shows what a line is matched to, earlier lines, and lines that cancel out', () => {
    reconciliation({
      statement_lines: [
        statement('s1', 985, {
          ledger_id: 'a',
          matches: [
            { ledger_id: 'a', journal_id: 'j1', journal_number: 'JE-1', amount: 600 },
            { ledger_id: 'b', journal_id: 'j2', journal_number: 'JE-2', amount: 400 },
            {
              ledger_id: 'f',
              journal_id: 'j3',
              journal_number: 'JE-3',
              amount: -15,
              difference: true,
            },
          ],
        }),
      ],
      ledger_lines: [ledger('void', 50, { offset: true })],
      earlier_lines: [ledger('cheque', -80)],
    });
    open();
    const lines = screen.getByRole('table', { name: 'Statement lines' });
    expect(within(lines).getByRole('link', { name: 'JE-1' })).toBeTruthy();
    expect(lines.textContent).toContain('and 1 more');
    expect(
      screen.getByRole('table', { name: 'Ledger lines on this account' }).textContent,
    ).toContain('Cancelled out');
    expect(
      screen.getByRole('table', { name: 'Earlier ledger lines not on a statement yet' })
        .textContent,
    ).toContain('JE-cheque');
  });

  it('searches statement details and matched journals and clears an empty result', async () => {
    reconciliation({
      statement_lines: [
        statement('s1', -12.5, { reference: 'ACH-1' }),
        statement('s2', 42, {
          ledger_id: 'a',
          matches: [{ ledger_id: 'a', journal_id: 'j', journal_number: 'JE-5', amount: 42 }],
        }),
      ],
    });
    open();
    const search = screen.getByRole('searchbox', { name: 'Find statement lines' });
    for (const term of ['ach-1', '-12.50', 'line s1']) {
      fireEvent.change(search, { target: { value: term } });
      expect(screen.getByText('Line s1')).toBeTruthy();
      expect(screen.queryByText('Line s2')).toBeNull();
    }
    fireEvent.change(search, { target: { value: 'je-5' } });
    expect(screen.getByText('Line s2')).toBeTruthy();
    expect(screen.queryByText('Line s1')).toBeNull();
    fireEvent.click(
      screen.getByRole('button', { name: 'Download filtered statement lines as CSV' }),
    );
    const csv = await mocks.saveBlob.mock.calls[0]?.[0].text();
    expect(csv).toContain('Line s2');
    expect(csv).not.toContain('Line s1');
    fireEvent.change(search, { target: { value: 'missing' } });
    fireEvent.click(screen.getByRole('button', { name: 'Show all lines' }));
    expect(screen.getByText('Line s1')).toBeTruthy();
    expect(screen.getByText('Line s2')).toBeTruthy();
  });

  it('limits bulk suggestions to searched, editable statement lines', async () => {
    reconciliation({
      signed_off_to: '2026-11-04',
      statement_lines: [
        statement('s1', 5),
        statement('s2', 6, { statement_date: '2026-11-05', reference: 'ACH' }),
        statement('s3', 7, { statement_date: '2026-11-06' }),
        statement('s4', 8, { statement_date: '2026-11-07' }),
      ],
      suggestions: ['s1', 's2', 's3'].map((id) => ({ statement_line_id: id, ledger_id: id })),
      ledger_lines: [ledger('s1', 5), ledger('s2', 6), ledger('s3', 7)],
    });
    open();
    fireEvent.click(screen.getByRole('button', { name: /^Suggestions/ }));
    expect(screen.queryByText('Line s1')).toBeNull();
    expect(screen.queryByText('Line s4')).toBeNull();
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'ACH' } });
    fireEvent.click(screen.getByRole('button', { name: 'Accept 1 suggestion' }));
    await waitFor(() => expect(mocks.toast).toHaveBeenCalledWith('1 line matched', 'success'));
    expect(mocks.call.mock.calls).toEqual([
      ['matchBankStatementLine', { statement_line_id: 's2', ledger_id: 's2' }],
    ]);
  });

  it('removes lines imported by mistake after asking', async () => {
    reconciliation({ statement_lines: [statement('s1', 5), statement('s2', 6)] });
    open('/?account=bank&from=2026-11-01&to=2026-11-30&lines=unmatched');
    fireEvent.click(screen.getByRole('button', { name: 'Remove 2 lines' }));
    expect(mocks.call).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Remove lines' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('removeBankStatementLines', {
        statement_line_ids: ['s1', 's2'],
      }),
    );
  });

  it('posts lines by rule, one at a time or all together', async () => {
    const rule = (line: string, note?: string) => ({
      statement_line_id: line,
      rule_id: 'r1',
      rule_name: 'Monthly fee',
      account_id: 'fees',
      account_label: '6700 Bank Charges',
      note,
    });
    reconciliation({
      statement_lines: [statement('s1', -5), statement('s2', -6), statement('s3', 7)],
      rule_matches: [rule('s1', 'Account fee'), rule('s2')],
    });
    open();
    fireEvent.click(screen.getByRole('button', { name: /^Bank rules/ }));
    expect(screen.queryByText('Line s3')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Post -$6.00 to 6700 Bank Charges' }));
    await waitFor(() => expect(mocks.toast).toHaveBeenCalledWith('1 line posted', 'success'));
    expect(mocks.call.mock.calls).toEqual([
      ['matchBankStatementLines', { statement_line_id: 's2', difference_account_id: 'fees' }],
    ]);
    fireEvent.click(screen.getByRole('button', { name: 'Post 2 lines by rule' }));
    const dialog = within(screen.getByRole('alertdialog'));
    expect(dialog.getByText(/2 to 6700 Bank Charges/)).toBeTruthy();
    expect(mocks.call).toHaveBeenCalledTimes(1);
    fireEvent.click(dialog.getByRole('button', { name: 'Post lines' }));
    await waitFor(() => expect(mocks.toast).toHaveBeenCalledWith('2 lines posted', 'success'));
    expect(mocks.call.mock.calls[1]).toEqual([
      'matchBankStatementLines',
      {
        statement_line_id: 's1',
        difference_account_id: 'fees',
        difference_note: 'Account fee',
      },
    ]);
    cleanup();
    mocks.denied.add('journalentry:create');
    open();
    expect(screen.getAllByText('Monthly fee, to 6700 Bank Charges')).toHaveLength(2);
    expect(screen.queryByRole('button', { name: /^Post/ })).toBeNull();
  });

  it('remembers a posted line as a rule, and says so when only the rule fails', async () => {
    reconciliation({
      statement_lines: [statement('s1', -5, { description: '03/26 MONTHLY FEE 8841' })],
    });
    mocks.create.mockRejectedValueOnce(new Error('No connection.'));
    open();
    fireEvent.click(screen.getByRole('button', { name: /^Match or post/ }));
    fireEvent.click(sheet().getByRole('checkbox', { name: /Offer this account/ }));
    const says = sheet().getByLabelText(/^When the line says/) as HTMLInputElement;
    expect(says.value).toBe('MONTHLY FEE');
    fireEvent.change(says, { target: { value: 'ab' } });
    fireEvent.click(sheet().getByRole('button', { name: 'Post and match' }));
    expect(sheet().getByText(/Enter at least three letters/)).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    fireEvent.change(says, { target: { value: ' Monthly fee' } });
    fireEvent.click(sheet().getByRole('button', { name: 'Post and match' }));
    await waitFor(() =>
      expect(mocks.toast).toHaveBeenCalledWith(
        'The line is posted, but the rule was not saved. No connection.',
        'error',
      ),
    );
    expect(mocks.create).toHaveBeenCalledWith('BankRule', {
      name: 'Monthly fee',
      match_text: 'Monthly fee',
      direction: 'out',
      account_id: 'bank',
      target_account_id: 'fees',
      note: '',
      is_active: true,
    });
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('leaves the lines of a signed-off statement alone', () => {
    reconciliation({
      signed_off_to: '2026-11-04',
      statement_lines: [
        statement('s1', 5, { ledger_id: 'a' }),
        statement('s2', 6),
        statement('s3', 7, { statement_date: '2026-11-05T00:00:00Z' }),
      ],
    });
    open('/?account=bank&from=2026-11-01&to=2026-11-30');
    const lines = within(screen.getByRole('table', { name: 'Statement lines' }));
    expect(lines.getByText('Signed off')).toBeTruthy();
    expect(lines.queryByRole('button', { name: /Unmatch/ })).toBeNull();
    expect(lines.getAllByRole('button', { name: /^Match or post/ })).toHaveLength(1);
    expect(screen.getByRole('link', { name: 'Sign off' }).getAttribute('href')).toContain(
      '/erp/finance/bank-sign-off?account=bank&from=2026-11-01&date=2026-11-30',
    );
  });

  it('turns a card statement round before importing it', async () => {
    reconciliation({});
    open();
    const input = document.querySelector('input[type="file"]') as HTMLInputElement;
    const file = new File(['Date,Description,Amount\n2026-11-02,Fuel,40'], 'visa.csv');
    fireEvent.change(input, { target: { files: [file] } });
    fireEvent.click(await screen.findByRole('button', { name: 'Swap money in and out' }));
    expect(screen.getByText(/money out \$40\.00/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Import to 1010 Bank' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('importBankStatement', {
        account_id: 'bank',
        lines: [{ date: '2026-11-02', description: 'Fuel', reference: '', amount: -40 }],
      }),
    );
  });

  it('lets a viewer read and change nothing', () => {
    mocks.denied.add('journalentry:create');
    reconciliation({ statement_lines: [statement('s1', 5)] });
    open('/?account=bank&from=2026-11-01&to=2026-11-30&lines=unmatched');
    expect(
      screen.queryByRole('button', { name: /^(Match or post|Remove|Card payout|Import)/ }),
    ).toBeNull();
  });
});

describe('Bank reconciliation pages', () => {
  const page = {
    size: 100,
    statements: 101,
    matched: 1,
    ledger: 101,
    unmatched_ledger: 101,
    suggestions: 1,
    rules: 0,
    filtered_statements: 101,
    filtered_ledger: 101,
  };
  const request = () => mocks.review.mock.lastCall?.[0];
  const initial = () => {
    reconciliation({
      page,
      statement_lines: [statement('one', 30)],
      ledger_lines: [ledger('a', 10)],
      candidate_lines: [ledger('off-page', 30)],
      suggestions: [{ statement_line_id: 'one', ledger_id: 'off-page' }],
      statement_total: 1010,
      unmatched_statement: 1000,
    });
    return mocks.answers['fn:getBankReconciliation:'] as BankReconciliation;
  };

  it('keeps whole-period counts, joins off-page suggestions and pages the lists independently', async () => {
    const first = initial();
    const last = [statement('last', 99)];
    mocks.review.mockImplementation((req) => ({
      ...first,
      statement_lines: req.statement_offset || req.statement_search ? last : first.statement_lines,
      ledger_lines: req.ledger_offset ? [ledger('end', 40)] : first.ledger_lines,
    }));
    open();
    expect(screen.getByText('101 lines in the period')).toBeTruthy();
    const select = screen.getByLabelText('Ledger line to match') as HTMLSelectElement;
    expect(select.value).toBe('off-page');
    fireEvent.click(screen.getByRole('button', { name: 'Next ledger page' }));
    expect(screen.getByText('Receipt end')).toBeTruthy();
    expect(screen.getByText('Line one')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Next statement page' }));
    expect(screen.getByText('Line last')).toBeTruthy();
    expect(request()).toMatchObject({ ledger_offset: 100, statement_offset: 100 });
    const search = screen.getByRole('searchbox', { name: 'Find statement lines' });
    fireEvent.change(search, { target: { value: 'last' } });
    const expected = { statement_search: 'last', statement_offset: 0, ledger_offset: 100 };
    await waitFor(() => expect(request()).toMatchObject(expected));
  });

  it('keeps hand-selected rows from different ledger pages in one match', async () => {
    const first = initial();
    mocks.review.mockImplementation((req) =>
      req.open_only
        ? {
            ...first,
            page: { ...page, size: 60 },
            ledger_lines: req.ledger_offset ? [ledger('b', 20)] : [ledger('a', 10)],
          }
        : { ...first, candidate_lines: [], suggestions: [] },
    );
    open();
    expect(screen.getByText(/No match on this page/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Match or post: Line one/ }));
    fireEvent.click(sheet().getByRole('checkbox', { name: /Receipt a/ }));
    fireEvent.click(sheet().getByRole('button', { name: 'Next ledger page' }));
    fireEvent.click(sheet().getByRole('checkbox', { name: /Receipt b/ }));
    expect(sheet().getByRole('button', { name: /Remove JE-a from match/ })).toBeTruthy();
    fireEvent.click(sheet().getByRole('button', { name: 'Match' }));
    const args = { statement_line_id: 'one', ledger_ids: ['a', 'b'] };
    await waitFor(() => expect(mocks.call).toHaveBeenCalledWith('matchBankStatementLines', args));
  });

  it('exports all matching pages exactly once and refuses a changed page', async () => {
    const first = initial();
    const lines = Array.from({ length: 100 }, (_, i) => statement(String(i + 1), i + 1));
    const reply = (statement_lines: BankStatementLine[]) =>
      mocks.call.mockResolvedValueOnce({ ...first, statement_lines });
    reply(lines);
    reply([statement('101', 101)]);
    open();
    fireEvent.click(screen.getByRole('button', { name: 'CSV' }));
    await waitFor(() => expect(mocks.saveBlob).toHaveBeenCalledTimes(1));
    const csv = await mocks.saveBlob.mock.calls[0]![0].text();
    expect(csv.split('\r\n')).toHaveLength(102);
    expect(csv).toContain('Line 101');
    reply(lines);
    reply([statement('1', 1)]);
    fireEvent.click(screen.getByRole('button', { name: 'CSV' }));
    const warning = expect.stringContaining('statement changed');
    await waitFor(() => expect(mocks.toast).toHaveBeenCalledWith(warning, 'error'));
    expect(mocks.saveBlob).toHaveBeenCalledTimes(1);
  });
});
