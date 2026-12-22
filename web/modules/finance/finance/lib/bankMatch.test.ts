import { describe, expect, it } from 'vitest';
import {
  cardDays,
  linesForMatch,
  matchTotals,
  openLedgerLines,
  payoutDays,
  ruleSummary,
  ruleText,
} from './bankMatch';
import type { BankLedgerLine } from './bankStatement';

const ledger = (
  id: string,
  date: string,
  amount: number,
  more: Partial<BankLedgerLine> = {},
): BankLedgerLine => ({
  ledger_id: id,
  account_id: 'a',
  journal_id: `j-${id}`,
  journal_number: `JE-${id}`,
  date: `${date}T00:00:00Z`,
  description: '',
  reference: '',
  amount,
  ...more,
});
const ids = (lines: readonly BankLedgerLine[]) => lines.map((l) => l.ledger_id);

describe('matching a statement line by hand', () => {
  it('offers unmatched lines of this period and earlier ones', () => {
    expect(
      ids(
        openLedgerLines({
          earlier_lines: [ledger('feb', '2026-02-26', -80)],
          ledger_lines: [
            ledger('mar', '2026-03-02', 5),
            ledger('taken', '2026-03-02', 5, { matched_line_id: 's' }),
          ],
        }),
      ),
    ).toEqual(['feb', 'mar']);
    expect(openLedgerLines(undefined)).toEqual([]);
  });

  it('puts money moving the same way first, then the nearest day, cancelled lines last', () => {
    const lines = [
      ledger('void', '2026-03-04', 50, { offset: true }),
      ledger('out', '2026-03-04', -50),
      ledger('far', '2026-03-20', 10),
      ledger('near', '2026-03-05', 900, { reference: 'INV-7' }),
    ];
    const line = { amount: 985, statement_date: '2026-03-04' };
    expect(ids(linesForMatch(lines, line))).toEqual(['near', 'far', 'out', 'void']);
    expect(ids(linesForMatch(lines, line, ' inv-7 '))).toEqual(['near']);
    expect(ids(linesForMatch(lines, line, '900'))).toEqual(['near']);
  });

  it('takes the words that come back from a bank text', () => {
    const text = (description: string, reference = '') => ruleText({ description, reference });
    expect(text('03/26 MONTHLY  FEE 8841 REF')).toBe('MONTHLY FEE');
    expect(text(' Account maintenance ')).toBe('Account maintenance');
    expect(text('', 'رسوم شهرية 12')).toBe('رسوم شهرية');
    expect(text('8841 03/26')).toBe('');
  });

  it('sums up what the rules will post', () => {
    const to = (account_label: string) => ({ account_label });
    expect(ruleSummary([to('6700 Fees'), to('4900 Interest'), to('6700 Fees')])).toBe(
      '2 to 6700 Fees, 1 to 4900 Interest',
    );
  });

  it('says what the chosen lines leave, to the minor unit', () => {
    expect(matchTotals(985, [{ amount: 600 }, { amount: 400 }], 2)).toEqual({
      chosen: 1000,
      difference: -15,
    });
    expect(matchTotals(0.3, [{ amount: 0.1 }, { amount: 0.2 }], 2).difference).toBe(0);
    expect(matchTotals(-12, [], 2)).toEqual({ chosen: 0, difference: -12 });
  });
});

describe('the card sales of a payout', () => {
  const days = cardDays(
    [
      ledger('c', '2026-03-03', 70),
      ledger('a', '2026-03-01', 600),
      ledger('b', '2026-03-02', 450),
      ledger('refund', '2026-03-02', -50),
    ],
    2,
  );

  it('groups the sales by day, oldest first', () => {
    expect(days.map((d) => [d.day, d.total, d.lines.length])).toEqual([
      ['2026-03-01', 600, 1],
      ['2026-03-02', 400, 2],
      ['2026-03-03', 70, 1],
    ]);
  });

  it('picks the oldest run of days worth the payout and a plausible fee', () => {
    const picked = (payout: number) => payoutDays(days, payout, 2).map((d) => d.day);
    expect(picked(970)).toEqual(['2026-03-01', '2026-03-02']);
    expect(picked(388)).toEqual(['2026-03-02']);
    expect(picked(600)).toEqual(['2026-03-01']);
    expect(picked(2000)).toEqual([]);
    expect(picked(200)).toEqual([]);
    expect(picked(-5)).toEqual([]);
  });
});
