// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

type Row = Record<string, unknown>;
const mocks = vi.hoisted(() => ({
  journals: {} as Record<string, Record<string, unknown>>,
  calls: [] as [string, unknown][],
  fail: '' as string,
  refused: new Set<string>(),
}));

const ACCOUNTS = {
  items: [
    {
      id: 'expense',
      account_code: '6900',
      account_name: 'General Expenses',
      account_type: 'expense',
      account_subtype: 'operating_expense',
    },
    {
      id: 'prepaid',
      account_code: '1300',
      account_name: 'Prepaid',
      account_type: 'asset',
      account_subtype: 'prepaid_expense',
    },
  ],
  truncated: false,
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key?.startsWith('entity:Account')
      ? ACCOUNTS
      : key?.startsWith('entity:JournalEntry:record:')
        ? mocks.journals[key.slice('entity:JournalEntry:record:'.length)]
        : undefined,
    error: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: 1,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(),
  getEntity: vi.fn(),
  callErpFunction: async (name: string, payload: unknown) => {
    mocks.calls.push([name, payload]);
    if (mocks.fail === name) throw new Error(`${name} was refused`);
    return { success: true, message: 'JE-1' };
  },
  createEntity: async (_entity: string, row: Row) => {
    mocks.calls.push(['create', row]);
    mocks.journals['new-1'] = { ...row, id: 'new-1', total_debit: 333.33, updated_at: '1' };
    return { ...row, id: 'new-1' };
  },
  updateEntity: async (_entity: string, id: string, row: Row) => {
    mocks.calls.push(['update', { id, ...row }]);
    return { ...row, id };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'co-1', name: 'Linear', currency: 'USD' }),
  useErpCurrency: () => 'USD',
  useErpCan: () => (permission: string) => !mocks.refused.has(permission),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));

import JournalEntryPage from './JournalEntryPage';

const open = (url = '/erp/finance/journal-entry') =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <JournalEntryPage />
    </MemoryRouter>,
  );
const field = (name: string | RegExp) => screen.getByLabelText(name) as HTMLInputElement;
const type = (name: string | RegExp, value: string) =>
  fireEvent.change(field(name), { target: { value } });
const click = (name: string | RegExp) => fireEvent.click(screen.getByRole('button', { name }));
const names = () => mocks.calls.map(([name]) => name);
const sent = (name: string) => mocks.calls.find(([n]) => n === name)?.[1];

function spread() {
  type(/^Date/, '2026-01-31');
  click('Spread a prepaid cost');
  type('Total paid', '1000');
  type('Over how many months', '3');
  click('Work out the parts');
}

describe('a journal that acts by itself', () => {
  beforeEach(() => {
    mocks.calls = [];
    mocks.fail = '';
    mocks.journals = {};
    mocks.refused.clear();
  });
  afterEach(cleanup);

  it('takes the parts of a spread away with its template, and keeps a typed line', () => {
    open();
    spread();
    type('Line 1 debit', '90');
    click('Accrued expense');
    expect(field('Line 1 debit').value).toBe('90');
    expect(field('Line 2 credit').value).toBe('');
    expect(field('Line 3 memo').value).toBe('Owed to the supplier');
    expect(screen.queryByLabelText('Total paid')).toBeNull();
    expect(screen.queryByText(/The last copy is for/)).toBeNull();
    expect(field('Description').value).toBe('Accrued expense for January 2026');
    type(/^Date/, '2026-02-28');
    expect(field('Description').value).toBe('Accrued expense for February 2026');
  });

  it('copies a row independently, restores a removal and adds the missing credit', () => {
    open();
    type('Line 1 account', 'expense');
    type('Line 1 memo', 'Rent');
    type('Line 1 debit', '10.25');
    click('Duplicate line 1');
    expect(field('Line 2 account').value).toBe('expense');
    expect(field('Line 2 memo').value).toBe('Rent');
    expect(field('Line 2 debit').value).toBe('10.25');
    type('Line 2 debit', '20');
    expect(field('Line 1 debit').value).toBe('10.25');
    click('Remove line 2');
    click('Undo removal');
    expect(field('Line 2 debit').value).toBe('20');
    click('Add balancing line');
    expect(field('Line 4 credit').value).toBe('30.25');
    expect(field('Line 4 account').value).toBe('');
    type('Line 4 account', 'prepaid');
    expect(screen.getByRole('button', { name: 'Post journal' })).toHaveProperty('disabled', false);
  });

  it('allows a draft editor to save without granting posting authority', () => {
    mocks.refused.add('journalentry:create');
    mocks.journals['j1'] = { id: 'j1', status: 'draft', journal_date: '2026-01-31', entries: [] };
    open('/erp/finance/journal-entry?id=j1');
    expect(screen.getByRole('button', { name: 'Save draft' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Post journal' })).toBeNull();
  });

  it('saves the reversal day and the repeat of a spread cost before it posts', async () => {
    open();
    spread();
    expect(screen.getByText(/The last copy is for .*333\.34/)).toBeTruthy();
    type(/^Reverse it on/, '2026-02-01');
    click('Post journal');
    await waitFor(() => expect(names()).toContain('postJournal'));
    expect(names()).toEqual(['create', 'setJournalRecurrence', 'postJournal']);
    expect(sent('create')).toMatchObject({
      journal_date: '2026-01-31',
      auto_reverse_on: '2026-02-01',
      entries: [
        expect.objectContaining({ account_id: 'expense', debit: 333.33 }),
        expect.objectContaining({ account_id: 'prepaid', credit: 333.33 }),
      ],
    });
    expect(sent('setJournalRecurrence')).toEqual({
      journal_id: 'new-1',
      frequency: 'monthly',
      next_date: '2026-02-28',
      end_date: '2026-03-31',
      auto_post: false,
      last_amount: 333.34,
    });
  });

  it('keeps the draft and its repeat when the repeat is refused, and tries again on it', async () => {
    mocks.fail = 'setJournalRecurrence';
    open();
    spread();
    click('Post journal');
    expect(await screen.findByText('setJournalRecurrence was refused')).toBeTruthy();
    expect(names()).toEqual(['create', 'setJournalRecurrence']);
    await screen.findByRole('button', { name: 'Cancel draft' });
    mocks.fail = '';
    click('Post journal');
    await waitFor(() => expect(names()).toContain('postJournal'));
    expect(names().slice(2)).toEqual(['update', 'setJournalRecurrence', 'postJournal']);
  });

  it('drops the odd last amount when the lines are changed by hand', async () => {
    open();
    spread();
    fireEvent.change(field('Line 1 debit'), { target: { value: '400' } });
    fireEvent.change(field('Line 2 credit'), { target: { value: '400' } });
    expect(screen.getByText(/every copy is for the same amount/)).toBeTruthy();
    click('Save draft');
    await waitFor(() => expect(names()).toContain('setJournalRecurrence'));
    expect(sent('setJournalRecurrence')).toMatchObject({ last_amount: 0 });
  });

  it('does not save a reversal on the journal’s own date', async () => {
    open();
    type(/^Date/, '2026-01-31');
    type(/^Reverse it on/, '2026-01-31');
    click('Save draft');
    await waitFor(() =>
      expect(screen.getAllByText(/a day after its own date/).length).toBeGreaterThan(1),
    );
    expect(names()).toEqual([]);
  });

  it('changes the schedule of a posted journal on its own', async () => {
    mocks.journals['j1'] = {
      id: 'j1',
      status: 'posted',
      journal_number: 'JE-1',
      journal_date: '2026-01-31',
      total_debit: 100,
      is_recurring: true,
      recurring_frequency: 'monthly',
      recurring_next_date: '2026-02-28',
      auto_reverse_on: null,
      entries: [],
    };
    open('/erp/finance/journal-entry?id=j1');
    expect(screen.getByText(/Repeats monthly/)).toBeTruthy();
    click('Change');
    type(/^Reverse it on/, '2026-02-01');
    type('Repeats', '');
    click('Save');
    await waitFor(() => expect(names()).toContain('stopJournalRecurrence'));
    expect(mocks.calls).toEqual([
      ['setJournalReversalDate', { journal_id: 'j1', reverse_on: '2026-02-01' }],
      ['stopJournalRecurrence', { journal_id: 'j1' }],
    ]);
  });

  it('offers no schedule on a module’s journal, and no repeat without the right to edit', () => {
    mocks.journals['sys'] = {
      id: 'sys',
      status: 'posted',
      journal_date: '2026-01-31',
      is_auto_generated: false,
      dedupe_key: 'invoice:1',
      entries: [],
    };
    open('/erp/finance/journal-entry?id=sys');
    expect(screen.queryByText('Repeat and reverse')).toBeNull();
    cleanup();
    mocks.refused.add('journalentry:edit');
    open();
    expect(screen.queryByLabelText('Repeats')).toBeNull();
    expect(field(/^Reverse it on/)).toBeTruthy();
  });

  it('lets a repeat editor schedule without journalentry:create and hides empty forms on reversed journals', () => {
    mocks.journals['j1'] = {
      id: 'j1',
      status: 'posted',
      journal_number: 'JE-1',
      journal_date: '2026-01-31',
      total_debit: 100,
      entries: [],
    };
    mocks.refused.add('journalentry:create');
    open('/erp/finance/journal-entry?id=j1');
    click('Set it up');
    expect(screen.getByLabelText('Repeats')).toBeTruthy();
    expect(screen.queryByLabelText(/^Reverse it on/)).toBeNull();
    cleanup();

    mocks.refused.clear();
    mocks.refused.add('journalentry:edit');
    mocks.journals['rev'] = {
      id: 'rev',
      status: 'reversed',
      journal_number: 'JE-2',
      journal_date: '2026-01-31',
      auto_reverse_on: '2026-02-01',
      total_debit: 100,
      entries: [],
    };
    open('/erp/finance/journal-entry?id=rev');
    expect(screen.queryByRole('button', { name: 'Change' })).toBeNull();
  });
});
