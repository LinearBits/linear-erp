import { describe, expect, it } from 'vitest';
import {
  currencyDecimals,
  ledgerCandidates,
  indexLedgerCandidates,
  parseBankStatement,
  parseCsvRows,
  readStatementAmount,
  readStatementDate,
  reconciliationSummary,
  type BankLedgerLine,
} from './bankStatement';
import {
  filingFrequencyOrDefault,
  filingPeriods,
  filingRows,
  filingSummary,
  type TaxReturn,
} from './taxFiling';

describe('bank statement CSV', () => {
  it('splits quoted, semicolon, and CRLF rows', () => {
    expect(parseCsvRows('a,b\r\n"x, y","say ""hi"""\n')).toEqual([
      ['a', 'b'],
      ['x, y', 'say "hi"'],
    ]);
    expect(parseCsvRows('a;b\n1,5;2')).toEqual([
      ['a', 'b'],
      ['1,5', '2'],
    ]);
    expect(() => parseCsvRows('a\n"open')).toThrow(/never closes/);
  });

  it('reads dates only when they are unambiguous', () => {
    expect(readStatementDate('2026-11-03')).toBe('2026-11-03');
    expect(readStatementDate('2026/1/9')).toBe('2026-01-09');
    expect(readStatementDate('25/11/2026')).toBe('2026-11-25');
    expect(readStatementDate('11/25/2026')).toBe('2026-11-25');
    expect(readStatementDate('03/04/2026')).toBeNull();
    expect(readStatementDate('04/04/2026')).toBe('2026-04-04');
    expect(readStatementDate('2026-02-30')).toBeNull();
    expect(readStatementDate('Opening balance')).toBeNull();
  });

  it('reads amounts in the usual bank formats', () => {
    expect(readStatementAmount('1,234.50')).toBe(1234.5);
    expect(readStatementAmount('1.234,50')).toBe(1234.5);
    expect(readStatementAmount('(12.00)')).toBe(-12);
    expect(readStatementAmount('12-')).toBe(-12);
    expect(readStatementAmount('EGP -7.5')).toBe(-7.5);
    expect(readStatementAmount('$12')).toBe(12);
    expect(readStatementAmount('12,5')).toBe(12.5);
    expect(readStatementAmount('1.234')).toBeNull();
    expect(readStatementAmount('1.234', 3)).toBe(1.234);
    expect(readStatementAmount('abc')).toBeNull();
  });

  it('reads a signed amount column', () => {
    const parsed = parseBankStatement(
      [
        'Date,Description,Reference,Amount,Balance',
        'Opening balance,,,,1000',
        '2026-11-02,Card sale,PAY-1,"1,200.00",2200',
        '2026-11-03,Rent,,-500,1700',
        '2026-11-04,Zero,,0,1700',
      ].join('\n'),
    );
    expect(parsed.lines).toEqual([
      { date: '2026-11-02', description: 'Card sale', reference: 'PAY-1', amount: 1200 },
      { date: '2026-11-03', description: 'Rent', reference: '', amount: -500 },
    ]);
    expect(parsed.skipped).toBe(2);
  });

  it('reads money-out and money-in columns', () => {
    const parsed = parseBankStatement(
      [
        'Posting Date;Narration;Withdrawals;Deposits',
        '25/11/2026;Fee;5,00;',
        '26/11/2026;Transfer;;250',
      ].join('\n'),
    );
    expect(parsed.lines.map((l) => l.amount)).toEqual([-5, 250]);
    expect(parsed.lines[0]?.date).toBe('2026-11-25');
  });

  it('applies a debit/credit direction column', () => {
    const parsed = parseBankStatement('Date,Amount,Direction\n2026-11-02,40,DR\n2026-11-03,60,CR');
    expect(parsed.lines.map((l) => l.amount)).toEqual([-40, 60]);
    const named = parseBankStatement(
      'Date,Description,Amount,Debit/Credit\n2026-11-02,Rent,1200.00,Debit\n2026-11-03,Sale,60,Credit',
    );
    expect(named.lines.map((l) => l.amount)).toEqual([-1200, 60]);
  });

  it('never reads a value date column as the amount', () => {
    const parsed = parseBankStatement(
      'Date,Value Date,Description,Debit,Credit,Balance\n' +
        '2026-11-01,2026-11-01,Opening balance,,,500.00\n' +
        '2026-11-02,2026-11-03,Rent,120.00,,380.00',
    );
    expect(parsed.lines.map((l) => [l.date, l.amount])).toEqual([['2026-11-02', -120]]);
    expect(parsed.skipped).toBe(1);
  });

  it('refuses a statement it would have to guess at', () => {
    expect(() => parseBankStatement('Description,Amount\nx,1')).toThrow(/date column/);
    expect(() => parseBankStatement('Date,Description\n2026-11-01,x')).toThrow(/amount column/);
    expect(() => parseBankStatement('Date,Amount\n03/04/2026,5')).toThrow(/clear date/);
    expect(() => parseBankStatement('Date,Debit,Credit\n2026-11-01,5,6')).toThrow(/both/);
    expect(() => parseBankStatement('')).toThrow(/empty/);
  });

  it('knows the minor units of a currency', () => {
    expect(currencyDecimals('USD')).toBe(2);
    expect(currencyDecimals('JPY')).toBe(0);
    expect(currencyDecimals('KWD')).toBe(3);
    expect(currencyDecimals(undefined)).toBe(2);
  });
});

describe('bank reconciliation', () => {
  const ledger: BankLedgerLine[] = [
    {
      ledger_id: 'l1',
      account_id: 'a',
      journal_id: 'j1',
      journal_number: 'J-1',
      date: '2026-11-10',
      description: '',
      reference: '',
      amount: 100,
    },
    {
      ledger_id: 'l2',
      account_id: 'a',
      journal_id: 'j2',
      journal_number: 'J-2',
      date: '2026-11-03',
      description: '',
      reference: '',
      amount: 100,
    },
    {
      ledger_id: 'l3',
      account_id: 'a',
      journal_id: 'j3',
      journal_number: 'J-3',
      date: '2026-11-03',
      description: '',
      reference: '',
      amount: 100,
      matched_line_id: 's9',
    },
    {
      ledger_id: 'l4',
      account_id: 'a',
      journal_id: 'j4',
      journal_number: 'J-4',
      date: '2026-11-03',
      description: '',
      reference: '',
      amount: 99.99,
    },
  ];

  it('offers unmatched ledger lines of the same amount, nearest first', () => {
    expect(
      ledgerCandidates(ledger, { amount: 100, statement_date: '2026-11-04T00:00:00Z' }).map(
        (l) => l.ledger_id,
      ),
    ).toEqual(['l2', 'l1']);
  });

  it('indexes each amount once and keeps nearest-first ties stable by ledger order', () => {
    let reads = 0;
    const input = ['2026-11-03', '2026-11-05', '2026-11-04'].map((date, i) => ({
      ...ledger[0]!,
      date,
      ledger_id: String(i),
      get amount() {
        reads++;
        return -1.234;
      },
    }));
    const candidates = indexLedgerCandidates(
      [...input, { ...input[0]!, offset: true }, ...ledger],
      3,
    );
    reads = 0;
    const line = { amount: -1.234, statement_date: '2026-11-04' };
    expect(candidates(line).map((l) => l.ledger_id)).toEqual(['2', '0', '1']);
    expect(candidates({ ...line, statement_date: '2026-11-06' }).map((l) => l.ledger_id)).toEqual([
      '1',
      '2',
      '0',
    ]);
    expect(candidates({ ...line, amount: -1.233 })).toEqual([]);
    expect(candidates({ ...line, amount: 100 }).map((l) => l.ledger_id)).toEqual(['l2', 'l1']);
    expect(reads).toBe(0);
  });

  it('summarizes the reconciliation', () => {
    expect(
      reconciliationSummary({
        account_id: 'a',
        from: '2026-11-01',
        to: '2026-11-30',
        statement_lines: [
          {
            id: 's1',
            account_id: 'a',
            statement_date: '2026-11-03',
            description: '',
            reference: '',
            amount: 100,
            ledger_id: 'l2',
          },
          {
            id: 's2',
            account_id: 'a',
            statement_date: '2026-11-04',
            description: '',
            reference: '',
            amount: 20,
          },
        ],
        ledger_lines: ledger,
        suggestions: [{ statement_line_id: 's2', ledger_id: 'l1' }],
        book_balance: 500,
        statement_total: 120,
        unmatched_statement: 20,
        unmatched_ledger: 300,
      }),
    ).toEqual({
      statementLines: 2,
      matched: 1,
      matchedAmount: 100,
      unmatchedStatementLines: 1,
      unmatchedLedgerLines: 3,
      suggested: 1,
    });
    expect(reconciliationSummary(null).statementLines).toBe(0);
  });
});

describe('tax filing calendar', () => {
  const TODAY = '2026-11-28';

  it('reads the saved frequency, quarterly by default', () => {
    expect(filingFrequencyOrDefault('monthly')).toBe('monthly');
    expect(filingFrequencyOrDefault('"monthly"')).toBe('monthly');
    expect(filingFrequencyOrDefault(undefined)).toBe('quarterly');
    expect(filingFrequencyOrDefault('weekly')).toBe('quarterly');
  });

  it('lists the open period then the finished ones', () => {
    const quarters = filingPeriods('quarterly', TODAY, 2);
    expect(quarters.map((p) => [p.label, p.start, p.end, p.closed])).toEqual([
      ['Q4 2026', '2026-10-01', '2026-12-31', false],
      ['Q3 2026', '2026-07-01', '2026-09-30', true],
      ['Q2 2026', '2026-04-01', '2026-06-30', true],
    ]);
    const months = filingPeriods('monthly', TODAY, 1);
    expect(months.map((p) => [p.start, p.end])).toEqual([
      ['2026-11-01', '2026-11-30'],
      ['2026-10-01', '2026-10-31'],
    ]);
  });

  it('matches returns to periods and counts what is due', () => {
    const returns: TaxReturn[] = [
      {
        id: 'r3',
        report_type: 'vat_return',
        period_start: '2026-07-01',
        period_end: '2026-09-30',
        status: 'draft',
        net_tax: 90,
      },
      {
        id: 'r1',
        report_type: 'vat_return',
        period_start: '2026-01-01',
        period_end: '2026-03-31',
        status: 'approved',
        net_tax: 40,
      },
      {
        id: 'r2',
        report_type: 'sales_tax',
        period_start: '2026-04-01',
        period_end: '2026-06-30',
        status: 'submitted',
        net_tax: 10,
      },
    ];
    const rows = filingRows(filingPeriods('quarterly', TODAY, 3), returns, 'vat_return', TODAY);
    expect(rows.map((r) => r.state)).toEqual(['open', 'draft', 'to-generate', 'approved']);
    expect(rows[0]?.days).toBe(33);
    expect(rows[2]?.days).toBe(151);
    expect(rows[1]?.taxReturn?.id).toBe('r3');
    expect(filingSummary(rows, returns, 'vat_return', TODAY)).toEqual({
      toGenerate: 1,
      toFile: 1,
      awaitingAcceptance: 0,
      filedThisYear: 40,
    });
  });
});
