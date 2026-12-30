import { describe, expect, it } from 'vitest';
import {
  accountLedgerLink,
  accountNamesFrom,
  accountText,
  compareLines,
  filterLines,
  journalLink,
  lineSortOf,
  mapLedgerLine,
  shapeTransactions,
  sortLines,
  typeLabel,
} from './transactions';

const window = { from: '2026-11-01', to: '2026-11-03' };

const rows = [
  {
    id: 'l1',
    transaction_date: '2026-11-01T00:00:00Z',
    journal_id: 'j1',
    account_id: 'cash',
    debit: 100,
    credit: 0,
    transaction_type: 'debit',
    journal_type: 'sale',
    reference_number: 'SALE-1',
    notes: 'Till sale',
  },
  {
    id: 'l2',
    transaction_date: '2026-11-01',
    journal_id: 'j1',
    account_id: 'revenue',
    debit: 0,
    credit: 100,
    transaction_type: 'credit',
    journal_type: 'sale',
    reference_number: 'SALE-1',
  },
  {
    id: 'l3',
    transaction_date: '2026-11-03',
    journal_id: 'j2',
    account_id: 'rent',
    debit: '250.5',
    credit: 0,
    transaction_type: '',
    description: 'November rent',
  },
  {
    id: 'l4',
    transaction_date: '2026-11-03',
    journal_id: 'j2',
    account_id: 'cash',
    debit: 0,
    credit: 250.5,
    transaction_type: 'Manual_Journal',
  },
  // Outside the window: counted in totals, not on the daily chart.
  { id: 'l5', transaction_date: '2026-10-31', journal_id: 'j3', account_id: 'cash', debit: 5 },
];

describe('transactions report', () => {
  it('maps a ledger row, reading the notes before the line memo', () => {
    expect(mapLedgerLine(rows[0]!, 0)).toEqual({
      id: 'l1',
      date: '2026-11-01',
      reference: 'SALE-1',
      accountId: 'cash',
      journalId: 'j1',
      type: 'sale',
      description: 'Till sale',
      debit: 100,
      credit: 0,
    });
    expect(mapLedgerLine({}, 4).id).toBe('line-4');
    expect(mapLedgerLine(rows[2]!, 2).description).toBe('November rent');
  });

  it('labels what posted a line', () => {
    expect(typeLabel('supplier_payment')).toBe('Supplier payment');
    expect(typeLabel('')).toBe('Manual entry');
    expect(typeLabel('general')).toBe('Manual entry');
  });

  it('orders newest day first, a journal together, debits first', () => {
    const lines = rows.map(mapLedgerLine).sort(compareLines);
    expect(lines.map((l) => l.id)).toEqual(['l3', 'l4', 'l1', 'l2', 'l5']);
  });

  it('totals the window, checks the balance, and groups by type and account', () => {
    const view = shapeTransactions({ rows: rows.slice(0, 4) }, window);
    expect(view.journals).toBe(2);
    expect(view.debit).toBe(350.5);
    expect(view.credit).toBe(350.5);
    expect(view.difference).toBe(0);
    expect(view.byType.map((t) => [t.label, t.lines, t.debit])).toEqual([
      ['Manual entry', 1, 250.5],
      ['Sale', 2, 100],
      ['Manual journal', 1, 0],
    ]);
    expect(view.byAccount[0]).toEqual({
      accountId: 'cash',
      lines: 2,
      debit: 100,
      credit: 250.5,
      net: -150.5,
    });
    expect(view.daily.map((p) => [p.date, p.value, p.count])).toEqual([
      ['2026-11-01', 100, 2],
      ['2026-11-02', 0, 0],
      ['2026-11-03', 250.5, 2],
    ]);
    expect(view.incomplete).toBe(false);
  });

  it('finds offsetting differences at company precision only for complete reads', () => {
    const entries = [
      { journal_id: 'j1', debit: 1.001, credit: 1 },
      { journal_id: 'j2', debit: 1, credit: 1.001 },
      { journal_id: 'j3', debit: 2, credit: 2 },
    ];
    const view = shapeTransactions({ rows: entries }, window, 'KWD');
    expect(view.difference).toBe(0);
    expect([...view.differences]).toEqual([
      ['j1', 0.001],
      ['j2', -0.001],
    ]);
    const filter = { account: '', type: '', q: '', differencesOnly: true };
    expect(filterLines(view.lines, filter, view.differences)).toHaveLength(2);
    expect(
      shapeTransactions({ rows: entries, incomplete: true }, window, 'KWD').differences.size,
    ).toBe(0);
    expect(shapeTransactions({ rows: entries }, window, 'USD').differences.size).toBe(0);
  });

  it('reports an out-of-balance or capped read', () => {
    const view = shapeTransactions({ rows, incomplete: true }, window);
    expect(view.difference).toBe(5);
    expect(view.incomplete).toBe(true);
    expect(view.daily.reduce((n, p) => n + p.count, 0)).toBe(4);
  });

  it('filters by account, by type (or none), and by reference or description', () => {
    const lines = rows.map(mapLedgerLine);
    expect(filterLines(lines, { account: 'cash', type: '', q: '' }).map((l) => l.id)).toEqual([
      'l1',
      'l4',
      'l5',
    ]);
    expect(filterLines(lines, { account: '', type: 'sale', q: '' })).toHaveLength(2);
    expect(filterLines(lines, { account: '', type: '-', q: '' }).map((l) => l.id)).toEqual([
      'l3',
      'l5',
    ]);
    expect(filterLines(lines, { account: '', type: '', q: 'rent' }).map((l) => l.id)).toEqual([
      'l3',
    ]);
    expect(filterLines(lines, { account: '', type: '', q: 'sale-1' })).toHaveLength(2);
  });
});

describe('ledger line order', () => {
  it('reads only the sorts the table offers', () => {
    expect(lineSortOf('-debit')).toBe('-debit');
    expect(lineSortOf('credit')).toBe('credit');
    expect(lineSortOf('-reference')).toBe('-date');
    expect(lineSortOf(null)).toBe('-date');
  });

  it('keeps the ledger order by default and a journal together within a day', () => {
    const lines = shapeTransactions({ rows }, window).lines;
    expect(sortLines(lines, '-date')).toBe(lines);
    expect(sortLines(lines, 'date').map((l) => l.id)).toEqual(['l5', 'l1', 'l2', 'l3', 'l4']);
    expect(sortLines(lines, '-debit').map((l) => l.id)[0]).toBe('l3');
    expect(sortLines(lines, '-credit').map((l) => l.id)[0]).toBe('l4');
  });
});

describe('account names and links', () => {
  const names = accountNamesFrom([
    { id: 'cash', account_code: '1000', account_name: 'Cash' },
    { id: 'sales', account_code: '', account_name: 'Sales' },
    { id: 'blank', account_code: '', account_name: '' },
    { account_code: '9999', account_name: 'No id' },
  ]);

  it('reads the chart of accounts by id, skipping rows without one', () => {
    expect([...names.keys()]).toEqual(['cash', 'sales', 'blank']);
  });

  it('names an account by code and name, falling back to its id', () => {
    expect(accountText(names, 'cash')).toBe('1000 · Cash');
    expect(accountText(names, 'sales')).toBe('Sales');
    expect(accountText(names, 'blank')).toBe('blank');
    expect(accountText(names, '0123456789abcdef')).toBe('Account 01234567');
    expect(accountText(names, '')).toBe('No account');
  });

  it('links to the journal and to the account ledger over the same days', () => {
    expect(journalLink('j 1')).toMatch(/\?record=j%201$/);
    expect(accountLedgerLink('cash', window)).toMatch(
      /\?account=cash&from=2026-11-01&to=2026-11-03$/,
    );
  });
});
