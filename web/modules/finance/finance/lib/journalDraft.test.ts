import { describe, expect, it } from 'vitest';
import {
  accountRefs,
  balancingLine,
  draftProblems,
  emptyLine,
  entriesPayload,
  groupAccountRefs,
  journalContent,
  journalSignature,
  journalTotals,
  journalViewRows,
  lineProblems,
  linesFromEntries,
  parseAmount,
  postProblems,
  type AccountRef,
  type JournalLineDraft,
} from './journalDraft';
import { sourceDocumentLink } from './sourceDocs';

const HEADER = { journal_date: '2026-11-28', description: 'Accrual', reference_number: '' };

function line(account: string, debit: string, credit: string, description = ''): JournalLineDraft {
  return { ...emptyLine(), account_id: account, debit, credit, description };
}

describe('journal drafts', () => {
  it('reads typed amounts', () => {
    expect(parseAmount('')).toBe(0);
    expect(parseAmount(' 1,250.50 ')).toBe(1250.5);
    expect(parseAmount('-3')).toBeNull();
    expect(parseAmount('abc')).toBeNull();
    expect(parseAmount('.')).toBeNull();
    expect(parseAmount('12,34')).toBeNull();
    expect(parseAmount('1 2')).toBeNull();
  });

  it('totals the non-blank lines to the minor unit', () => {
    const lines = [
      line('a', '100.10', ''),
      line('b', '', '60.05'),
      line('c', '', '40.05'),
      emptyLine(),
    ];
    expect(journalTotals(lines)).toEqual({
      debit: 100.1,
      credit: 100.1,
      difference: 0,
      balanced: true,
      lines: 3,
    });
    expect(journalTotals([line('a', '10', ''), line('b', '', '4')]).difference).toBe(6);
    expect(journalTotals([emptyLine(), emptyLine()]).balanced).toBe(false);
  });

  it('marks each line the server would refuse', () => {
    const lines = [
      line('a', '10', '10'),
      line('', '5', ''),
      line('b', '', ''),
      line('c', 'x', ''),
      line('d', '1.005', ''),
      line('e', '3', ''),
      emptyLine(),
    ];
    expect(lineProblems(lines).map((p) => p.message)).toEqual([
      'A line is a debit or a credit, not both.',
      'Choose the account.',
      'Enter a debit or a credit.',
      'Amounts are numbers of zero or more.',
      'Amounts have at most 2 decimal places.',
    ]);
  });

  it('saves a draft with a date and sound lines, and posts only a balanced one', () => {
    const balanced = [line('a', '50', ''), line('b', '', '50')];
    expect(draftProblems(HEADER, balanced)).toEqual([]);
    expect(postProblems(HEADER, balanced)).toEqual([]);
    expect(draftProblems({ ...HEADER, journal_date: '' }, balanced)).toEqual([
      'Pick the journal date.',
    ]);
    expect(draftProblems(HEADER, [line('a', '50', '')])).toEqual([]);
    expect(postProblems(HEADER, [line('a', '50', '')])).toEqual([
      'A journal needs at least two lines.',
    ]);
    expect(postProblems(HEADER, [line('a', '50', ''), line('b', '', '40')])).toEqual([
      'Debits and credits must be equal.',
    ]);
    expect(postProblems(HEADER, [line('a', '50', ''), line('b', '50', '')])).toEqual([
      'A journal needs both debits and credits.',
    ]);
  });

  it('rejects impossible calendar days, inactive accounts and unsafe minor-unit totals', () => {
    const balanced = [line('a', '50', ''), line('b', '', '50')];
    expect(draftProblems({ ...HEADER, journal_date: '2026-02-30' }, balanced)).toEqual([
      'Pick the journal date.',
    ]);
    expect(postProblems(HEADER, balanced, 2, new Set(['b']))).toContain(
      'Fix the lines marked below.',
    );
    expect(lineProblems([line('a', '90071992547410', '')])[0]?.message).toBe(
      'This amount is too large.',
    );
    expect(
      draftProblems(HEADER, [line('a', '60000000000000', ''), line('b', '60000000000000', '')]),
    ).toContain('The journal totals are too large.');
  });

  it('fills the amount that balances the journal on a line', () => {
    const lines = [line('a', '120', ''), line('b', '', '20'), line('c', '', '')];
    expect(balancingLine(lines, lines[2]!.key)).toMatchObject({ debit: '', credit: '100.00' });
    const short = [line('a', '', '30'), line('b', '', '')];
    expect(balancingLine(short, short[1]!.key)).toMatchObject({ debit: '30.00', credit: '' });
    const even = [line('a', '30', ''), line('b', '', '30'), line('c', '', '')];
    expect(balancingLine(even, even[2]!.key)).toBeNull();
  });

  it('builds the entries the server reads and reads stored ones back', () => {
    const accounts = new Map<string, AccountRef>([
      ['a', { id: 'a', code: '6100', name: 'Rent', type: 'expense' }],
    ]);
    const payload = entriesPayload(
      [line('a', '99.999', '', ' March rent '), emptyLine(), line('b', '', '100')],
      accounts,
    );
    expect(payload).toEqual([
      {
        account_id: 'a',
        account_name: 'Rent',
        account_type: 'expense',
        debit: 100,
        credit: 0,
        description: 'March rent',
      },
      { account_id: 'b', debit: 0, credit: 100 },
    ]);
    const split = entriesPayload([{ ...line('b', '5', ''), cost_center_id: 'cc-1' }], accounts);
    expect(split[0]).toMatchObject({ account_id: 'b', cost_center_id: 'cc-1' });
    expect(linesFromEntries(split)[0]).toMatchObject({ cost_center_id: 'cc-1' });
    const back = linesFromEntries(JSON.stringify([{ account_id: 'a', debit: 5, notes: 'Memo' }]));
    expect(back).toHaveLength(1);
    expect(back[0]).toMatchObject({ account_id: 'a', debit: '5', credit: '', description: 'Memo' });
    expect(linesFromEntries('not json')).toEqual([]);
    expect(linesFromEntries(null)).toEqual([]);
  });
});

describe('source documents', () => {
  it('links a posting to the screen of the document that posted it', () => {
    expect(sourceDocumentLink('invoice', 'inv 1')).toEqual({
      label: 'Invoice',
      to: '/erp/sales/invoices?record=inv%201',
    });
    expect(sourceDocumentLink('Expense', 'e1')).toEqual({
      label: 'Expense',
      to: '/erp/finance/expenses?record=e1',
    });
    expect(sourceDocumentLink('opening_balance', 'o1')?.to).toBe('/erp/finance/opening-balances');
    expect(sourceDocumentLink('journal', 'j1')?.to).toBe('/erp/finance/journal-entry?id=j1');
    expect(sourceDocumentLink('manual', 'x')).toBeNull();
    expect(sourceDocumentLink('unknown_thing', 'x')).toBeNull();
    expect(sourceDocumentLink('sale', '')).toBeNull();
  });
});

describe('accountRefs and groupAccountRefs', () => {
  const items = [
    { id: 'x1', account_code: '9000', account_name: 'Suspense', account_type: 'Memo' },
    { id: 'e1', account_code: '6100', account_name: 'Rent', account_type: 'Expense' },
    { id: 'a1', account_code: '1000', account_name: 'Cash', account_type: 'asset' },
    {
      id: 'a2',
      account_code: '1010',
      account_name: 'Old bank',
      account_type: 'asset',
      is_active: false,
    },
    { account_code: 'no id' },
  ];

  it('reads refs with lower-case types and notes the inactive ones', () => {
    const { list, inactive } = accountRefs(items);
    expect(list.map((a) => a.id)).toEqual(['x1', 'e1', 'a1', 'a2']);
    expect(list[1]).toEqual({ id: 'e1', code: '6100', name: 'Rent', type: 'expense' });
    expect([...inactive]).toEqual(['a2']);
  });

  it('groups active accounts by type in statement order, unknown types last', () => {
    const { list, inactive } = accountRefs(items);
    const groups = groupAccountRefs(list, inactive);
    expect(groups.map(([type, refs]) => [type, refs.map((r) => r.id)])).toEqual([
      ['asset', ['a1']],
      ['expense', ['e1']],
      ['memo', ['x1']],
    ]);
  });
});

describe('journalViewRows', () => {
  it('reads the posted ledger lines when there are any', () => {
    const rows = journalViewRows(
      [
        {
          id: 'l1',
          account_id: 'a1',
          cost_center_id: 'cc-1',
          notes: 'Rent',
          debit: '120.5',
          credit: 0,
        },
        { account_id: 'a2', description: 'Bank', debit: null, credit: 120.5 },
      ],
      [{ account_id: 'ignored', debit: 1 }],
    );
    expect(rows).toEqual([
      { key: 'l1', accountId: 'a1', costCenterId: 'cc-1', memo: 'Rent', debit: 120.5, credit: 0 },
      { key: '1', accountId: 'a2', costCenterId: '', memo: 'Bank', debit: 0, credit: 120.5 },
    ]);
  });

  it('lists the debit lines first', () => {
    const rows = journalViewRows(
      [
        { id: 'c', account_id: 'a2', debit: 0, credit: 10 },
        { id: 'd', account_id: 'a1', debit: 10, credit: 0 },
      ],
      [],
    );
    expect(rows.map((r) => r.key)).toEqual(['d', 'c']);
  });

  it('falls back to the lines stored on the journal', () => {
    const rows = journalViewRows([], JSON.stringify([{ account_id: 'a1', credit: 40 }]));
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ accountId: 'a1', memo: '', debit: 0, credit: 40 });
  });
});

describe('journalSignature', () => {
  it('ignores line keys and blank lines', () => {
    const a = journalSignature(HEADER, [line('a1', '10', ''), emptyLine()]);
    const b = journalSignature(HEADER, [emptyLine(), line('a1', '10', '')]);
    expect(a).toBe(b);
  });

  it('changes with the header or any line', () => {
    const base = journalSignature(HEADER, [line('a1', '10', '')]);
    expect(journalSignature({ ...HEADER, description: 'Other' }, [line('a1', '10', '')])).not.toBe(
      base,
    );
    expect(journalSignature(HEADER, [line('a1', '11', '')])).not.toBe(base);
  });
});

describe('journalContent', () => {
  it('reads a journal as typed and as stored back the same', () => {
    const typed = [line('a1', '1,250.50', '', ' Rent '), line('a2', '', '1250.5'), emptyLine()];
    const stored = linesFromEntries([
      { account_id: 'a1', debit: 1250.5, credit: 0, description: 'Rent' },
      { account_id: 'a2', debit: 0, credit: 1250.5 },
    ]);
    expect(journalContent(HEADER, typed)).toBe(journalContent(HEADER, stored));
    expect(journalSignature(HEADER, typed)).not.toBe(journalSignature(HEADER, stored));
  });

  it('changes with an amount, an account, or the header', () => {
    const base = journalContent(HEADER, [line('a1', '10', '')]);
    expect(journalContent(HEADER, [line('a1', '10.01', '')])).not.toBe(base);
    expect(journalContent(HEADER, [line('a2', '10', '')])).not.toBe(base);
    expect(journalContent({ ...HEADER, description: 'Other' }, [line('a1', '10', '')])).not.toBe(
      base,
    );
    expect(journalContent(HEADER, [line('a1', '10.001', '')], 3)).not.toBe(
      journalContent(HEADER, [line('a1', '10', '')], 3),
    );
  });
});
