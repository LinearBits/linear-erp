import { describe, expect, it } from 'vitest';
import {
  accrualMonth,
  buildRemitPayload,
  calendarMonth,
  calendarYear,
  currencyDecimals,
  inMonthScope,
  liabilityMonths,
  openByMonth,
  outstandingByLiability,
  runAccrual,
  stepCalendarYear,
  sumByMonth,
  sumMonths,
  totalOutstanding,
  yearMonths,
} from './liabilities';
import { FIRST_PAYROLL_YEAR } from './yearSummary';

describe('outstandingByLiability', () => {
  it('reads each liability and zeroes the rest', () => {
    expect(
      outstandingByLiability([
        { liability: 'income_tax', outstanding: '120.5' },
        { liability: 'benefits', outstanding: 30 },
        { liability: 'unknown', outstanding: 99 },
      ]),
    ).toEqual({ income_tax: 120.5, deductions: 0, benefits: 30, employer_contributions: 0 });
  });
});

describe('run accruals', () => {
  it('adds tax, deductions and the employer’s contributions', () => {
    expect(
      runAccrual({
        total_tax: 100,
        total_deductions: '50',
        total_employer_benefits: 20,
        total_employer_contributions: 30,
        total_net: 900,
      }),
    ).toBe(200);
  });

  it('dates a run by its approval, else its pay date', () => {
    expect(accrualMonth({ approved_at: '2026-03-31T22:00:00Z', pay_date: '2026-04-01' })).toBe(
      '2026-03',
    );
    expect(accrualMonth({ pay_date: '2026-04-30' })).toBe('2026-04');
    expect(accrualMonth({})).toBeNull();
    expect(accrualMonth({ approved_at: '2026-13-01', pay_date: '2026-12-01' })).toBe('2026-12');
  });

  it('sums by month', () => {
    const runs = [
      { m: '2026-01', a: 10 },
      { m: '2026-01', a: 5 },
      { m: null, a: 7 },
    ];
    expect([
      ...sumByMonth(
        runs,
        (r) => r.m,
        (r) => r.a,
      ),
    ]).toEqual([['2026-01', 15]]);
    expect(yearMonths(2026)[11]).toBe('2026-12');
  });
});

describe('openByMonth', () => {
  const accruals = new Map([
    ['2026-01', 100],
    ['2026-02', 100],
    ['2026-03', 100],
  ]);

  it('leaves the newest accruals open when the oldest were paid', () => {
    const result = openByMonth(accruals, 150);
    expect([...result.open]).toEqual([
      ['2026-03', 100],
      ['2026-02', 50],
    ]);
    expect(result.since).toBe('2026-02');
    expect(result.unattributed).toBe(0);
  });

  it('says nothing is open when everything was remitted', () => {
    expect(openByMonth(accruals, 0)).toEqual({ open: new Map(), unattributed: 0, since: null });
  });

  it('reports what is owed beyond the runs read', () => {
    const result = openByMonth(accruals, 350.25);
    expect(result.open.size).toBe(3);
    expect(result.unattributed).toBe(50.25);
    expect(result.since).toBe('2026-01');
  });

  it('rounds away float noise', () => {
    const result = openByMonth(new Map([['2026-05', 0.1 + 0.2]]), 0.3);
    expect(result.open.get('2026-05')).toBe(0.3);
    expect(result.unattributed).toBe(0);
  });
});

describe('buildRemitPayload', () => {
  const form = { amount: '100.50', accountId: 'acc', date: '2026-11-28', reference: 'TAX-11' };

  it('builds the payload', () => {
    expect(buildRemitPayload('r1', 'income_tax', 200, form)).toEqual({
      payload: {
        remittance_id: 'r1',
        liability: 'income_tax',
        amount: 100.5,
        payment_account_id: 'acc',
        payment_date: '2026-11-28',
        reference: 'TAX-11',
      },
    });
  });

  it('refuses bad amounts, overpayment, and missing fields', () => {
    expect(buildRemitPayload('r', 'income_tax', 200, { ...form, amount: '1.234' })).toHaveProperty(
      'error',
    );
    expect(buildRemitPayload('r', 'income_tax', 200, { ...form, amount: '0' })).toHaveProperty(
      'error',
    );
    expect(buildRemitPayload('r', 'income_tax', 100, form)).toEqual({
      field: 'amount',
      error: 'The amount is more than payroll owes.',
    });
    expect(buildRemitPayload('r', 'income_tax', 200, { ...form, accountId: ' ' })).toHaveProperty(
      'field',
      'accountId',
    );
    expect(buildRemitPayload('r', 'income_tax', 200, { ...form, reference: '' })).toHaveProperty(
      'field',
      'reference',
    );
    expect(buildRemitPayload('r', 'income_tax', 200, { ...form, date: 'soon' })).toHaveProperty(
      'field',
      'date',
    );
  });

  it('respects the currency’s decimals', () => {
    expect(currencyDecimals('KWD')).toBe(3);
    expect(currencyDecimals('JPY')).toBe(0);
    expect(currencyDecimals(undefined)).toBe(2);
    expect(buildRemitPayload('r', 'benefits', 10, { ...form, amount: '1.5' }, 0)).toEqual({
      field: 'amount',
      error: 'Enter a whole amount above zero.',
    });
    expect(buildRemitPayload('r', 'benefits', 10, { ...form, amount: '1.25' }, 1)).toEqual({
      field: 'amount',
      error: 'Enter an amount above zero with at most 1 decimal place.',
    });
    expect(buildRemitPayload('r', 'benefits', 10, { ...form, amount: '1.2345' }, 3)).toEqual({
      field: 'amount',
      error: 'Enter an amount above zero with at most 3 decimal places.',
    });
  });
});

describe('liability months', () => {
  it('scopes a month to the picked month, else to the year', () => {
    expect(inMonthScope('2026-03', 2026, '')).toBe(true);
    expect(inMonthScope('2025-12', 2026, '')).toBe(false);
    expect(inMonthScope('2026-03', 2026, '2026-04')).toBe(false);
    expect(inMonthScope('2026-04', 2026, '2026-04')).toBe(true);
    expect(inMonthScope(null, 2026, '')).toBe(false);
  });

  it('marks each month open, settled, or quiet', () => {
    const rows = liabilityMonths(
      ['2026-01', '2026-02', '2026-03'],
      new Map([
        ['2026-01', 100],
        ['2026-02', 80],
      ]),
      new Map([['2026-02', 30]]),
      new Map([['2026-02', 50]]),
    );
    expect(rows.map((r) => r.state)).toEqual(['settled', 'open', 'quiet']);
    expect(rows[1]).toEqual({
      month: '2026-02',
      added: 80,
      remitted: 30,
      stillOwed: 50,
      state: 'open',
    });
    expect(liabilityMonths(['2026-01'], new Map(), new Map(), undefined)[0]?.stillOwed).toBe(0);
  });

  it('does not mark accrued amounts settled before balances have been read', () => {
    const rows = liabilityMonths(['2026-03'], new Map([['2026-03', 300]]), new Map(), undefined);
    expect(rows[0]?.state).toBe('unknown');
  });
});

describe('totalOutstanding', () => {
  it('adds the four liabilities', () => {
    expect(
      totalOutstanding({
        income_tax: 100,
        deductions: 20.5,
        benefits: 0,
        employer_contributions: 4,
      }),
    ).toBe(124.5);
  });
});

describe('sumMonths', () => {
  it('adds what each month added, remitted and still owes', () => {
    expect(
      sumMonths([
        { month: '2026-01', added: 100, remitted: 40, stillOwed: 0, state: 'settled' },
        { month: '2026-02', added: 50, remitted: 0, stillOwed: 30, state: 'open' },
      ]),
    ).toEqual({ added: 150, remitted: 40, stillOwed: 30 });
  });

  it('is all zeros for no months', () => {
    expect(sumMonths([])).toEqual({ added: 0, remitted: 0, stillOwed: 0 });
  });
});

describe('calendar params', () => {
  it('keeps a year from the first payroll year up to next year', () => {
    expect(calendarYear('2025', 2026)).toBe(2025);
    expect(calendarYear('2027', 2026)).toBe(2027);
    expect(calendarYear(String(FIRST_PAYROLL_YEAR), 2026)).toBe(FIRST_PAYROLL_YEAR);
  });

  it('falls back to this year for a missing, odd or out-of-range year', () => {
    expect(calendarYear(null, 2026)).toBe(2026);
    expect(calendarYear('2028', 2026)).toBe(2026);
    expect(calendarYear(String(FIRST_PAYROLL_YEAR - 1), 2026)).toBe(2026);
    expect(calendarYear('2025.5', 2026)).toBe(2026);
    expect(calendarYear('soon', 2026)).toBe(2026);
  });

  it('reads a YYYY-MM month and drops anything else', () => {
    expect(calendarMonth('2026-03')).toBe('2026-03');
    expect(calendarMonth('2026-3')).toBe('');
    expect(calendarMonth('2026-03-01')).toBe('');
    expect(calendarMonth('2026-13')).toBe('');
    expect(calendarMonth('2026-00')).toBe('');
    expect(calendarMonth(null)).toBe('');
  });

  it('steps a year within the calendar range', () => {
    expect(stepCalendarYear(2025, 1, 2026)).toBe(2026);
    expect(stepCalendarYear(2027, 1, 2026)).toBe(2027);
    expect(stepCalendarYear(FIRST_PAYROLL_YEAR, -1, 2026)).toBe(FIRST_PAYROLL_YEAR);
  });
});
