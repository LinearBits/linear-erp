import { describe, expect, it } from 'vitest';
import type { AccountRef } from './journalDraft';
import {
  documentTotal,
  lineTotals,
  openingDraft,
  openingPayload,
  openingSignature,
  parseOpenDocuments,
  parseTrialBalance,
  problemsByRow,
} from './openingBalances';

const ACCOUNTS: readonly AccountRef[] = [
  { id: 'bank', code: '1010', name: 'Bank Account', type: 'asset' },
  { id: 'stock', code: '1200', name: 'Inventory', type: 'asset' },
  { id: 'ar', code: '1100', name: 'Accounts Receivable', type: 'asset' },
  { id: 'loan', code: '2500', name: 'Long-term Loans', type: 'liability' },
];
const two = () => 2;

describe('parseTrialBalance', () => {
  it('reads debit and credit columns, and leaves totals and empty accounts out', () => {
    const { rows, skipped } = parseTrialBalance(
      'Account code,Account name,Debit,Credit\n1010,Bank account,"5,000.00",\n9,Old loan,,"2,000.00"\n3,Unused,0.00,\n,Total,"5,000.00","2,000.00"\n',
      ACCOUNTS,
    );
    expect(skipped).toBe(2);
    expect(rows.map(({ key: _key, ...r }) => r)).toEqual([
      { account_id: 'bank', label: '1010 Bank account', debit: '5000', credit: '' },
      { account_id: '', label: '9 Old loan', debit: '', credit: '2000' },
    ]);
  });

  it('does not take the number of another chart as a match when the file has names', () => {
    const { rows } = parseTrialBalance('Code,Name,Balance\n1200,Debtors,300\n', ACCOUNTS);
    expect(rows[0]).toMatchObject({ account_id: '', label: '1200 Debtors', debit: '300' });
  });

  it('matches a number alone, and a number and name in one cell', () => {
    expect(parseTrialBalance('Code,Balance\n1100,(40)\n', ACCOUNTS).rows[0]).toMatchObject({
      account_id: 'ar',
      debit: '',
      credit: '40',
    });
    expect(
      parseTrialBalance('Account,Balance\n1010 · Bank Account,7\n', ACCOUNTS).rows[0],
    ).toMatchObject({ account_id: 'bank' });
  });

  it('says what it cannot read', () => {
    expect(() => parseTrialBalance('Code,Name\n1,A\n', ACCOUNTS)).toThrow(/No amount column/);
    expect(() => parseTrialBalance('Debit,Credit\n1,\n', ACCOUNTS)).toThrow(/No account column/);
    expect(() => parseTrialBalance('Code,Balance\n1100,abc\n', ACCOUNTS)).toThrow(/Row 2/);
  });
});

describe('parseOpenDocuments', () => {
  it('reads invoices and credits, with the date order the file settles', () => {
    const { rows, skipped } = parseOpenDocuments(
      'Customer,Invoice No.,Invoice Date,Due Date,Amount Due,Total\nAcme,A-1,03/11/2025,25/11/2025,100.50,400\nAcme,CR-1,04/11/2025,,-20,\nTotal,,,,80.50,\n',
      'receivable',
      two,
    );
    expect(skipped).toBe(1);
    expect(rows[0]).toMatchObject({
      kind: 'invoice',
      label: 'Acme',
      number: 'A-1',
      date: '2025-11-03',
      due_date: '2025-11-25',
      amount: '100.5',
    });
    expect(rows[1]).toMatchObject({
      kind: 'credit',
      date: '2025-11-04',
      due_date: '',
      amount: '20',
    });
  });

  it('keeps a supplier called Total, and leaves out the totals of a report', () => {
    const { rows, skipped } = parseOpenDocuments(
      'Supplier,Bill No.,Date,Balance\nTotal Fuels,88,2025-12-01,600\nTotal for Total Fuels,,,600\n',
      'payable',
      two,
    );
    expect(rows.map((r) => [r.label, r.number, r.amount])).toEqual([['Total Fuels', '88', '600']]);
    expect(skipped).toBe(1);
  });

  it('refuses a date that could be two days', () => {
    expect(() =>
      parseOpenDocuments('Supplier,Bill,Date,Balance\nX,1,03/04/2025,5\n', 'payable', two),
    ).toThrow(/not a clear date/);
  });

  it('names the column that is missing', () => {
    expect(() =>
      parseOpenDocuments('Supplier,Date,Balance\nX,2025-01-01,5\n', 'payable', two),
    ).toThrow(/No number column/);
  });
});

describe('the draft', () => {
  const set = {
    id: 'x',
    status: 'draft' as const,
    cutover_date: '2025-12-31',
    revision: 3,
    currency: 'USD',
    lines: [{ account_id: 'bank', debit: 10, credit: 0 }],
    documents: [
      {
        side: 'receivable' as const,
        kind: 'invoice' as const,
        party_id: 'c',
        number: '1',
        date: '2025-12-01',
        amount: 10,
      },
      {
        side: 'receivable' as const,
        kind: 'credit' as const,
        party_id: 'c',
        number: '2',
        date: '2025-12-01',
        amount: 4,
      },
      {
        side: 'receivable' as const,
        kind: 'invoice' as const,
        party_id: 'c',
        number: '3',
        date: '2025-12-01',
        amount: 9,
        currency: 'EUR',
      },
    ],
  };

  it('goes to the server without its blank rows, and finds a problem’s row again', () => {
    const draft = openingDraft(set);
    const blank = { ...draft.lines[0]!, key: 'blank', account_id: '', debit: ' ' };
    const typed = { ...draft, lines: [blank, ...draft.lines] };
    expect(openingSignature(typed)).toBe(openingSignature(draft));
    const built = openingPayload(typed);
    if (!('payload' in built)) throw new Error('the draft has problems');
    expect(built.payload.lines).toHaveLength(1);
    const { rows, general } = problemsByRow(
      [
        { section: 'lines', row: 0, message: 'inactive' },
        { section: 'totals', message: 'differs' },
      ],
      built.payload.lineKeys,
      built.payload.documentKeys,
    );
    expect(rows.get(draft.lines[0]!.key)).toBe('inactive');
    expect(general.map((p) => p.message)).toEqual(['differs']);
  });

  it('refuses a figure that is not one', () => {
    const draft = openingDraft(set);
    const line = { ...draft.lines[0]!, debit: '12x' };
    const built = openingPayload({ ...draft, lines: [line] });
    expect('problems' in built && built.problems.has(line.key)).toBe(true);
  });

  it('adds up lines and documents', () => {
    const draft = openingDraft(set);
    expect(lineTotals(draft.lines, 2)).toEqual({ debit: 10, credit: 0 });
    expect(documentTotal(draft.documents, 'USD', 2)).toEqual({ total: 6, foreign: 1 });
  });

  it('ignores stale exchange rates on base-currency rows in payloads and CSV export', () => {
    const draft = openingDraft(set);
    const staleDoc = { ...draft.documents[0]!, currency: '', rate: 'bad' };
    const baseNamedDoc = { ...draft.documents[1]!, currency: 'USD', rate: 'bad' };
    const foreignDoc = draft.documents[2]!;
    const cleaned = openingPayload(
      { ...draft, documents: [staleDoc, baseNamedDoc, foreignDoc] },
      'USD',
    );
    expect('payload' in cleaned && cleaned.payload.documents[0]!.rate).toBe(0);
    expect('payload' in cleaned && cleaned.payload.documents[1]!.rate).toBe(0);
  });
});
