import { describe, expect, it } from 'vitest';
import { balanceMinor, signOffFigures, type BankSignOffPreview } from './bankSignOff';

const preview = (more: Partial<BankSignOffPreview> = {}): BankSignOffPreview => ({
  account_id: 'bank',
  period_start: '2026-03-01',
  statement_date: '2026-03-31',
  opening_balance: 0,
  statement_total: 280.1,
  statement_lines: 3,
  unmatched_lines: 0,
  book_balance: 635.1,
  outstanding_total: -145,
  outstanding: [],
  earlier: [
    {
      ledger_id: 'cheque',
      account_id: 'bank',
      journal_id: 'j',
      journal_number: 'JE-1',
      date: '2026-02-25',
      description: '',
      reference: '',
      amount: -60,
    },
  ],
  ...more,
});
const NONE = new Set<string>();

describe('signing a statement off', () => {
  it('reads a typed balance, below zero too', () => {
    expect(balanceMinor('1,840.5', 2)).toBe(184050);
    expect(balanceMinor(' -12.34 ', 2)).toBe(-1234);
    expect(balanceMinor('-0', 2)).toBe(0);
    expect(balanceMinor('12.345', 2)).toBeNull();
    expect(balanceMinor('12.345', 3)).toBe(12345);
    expect(balanceMinor('about 12', 2)).toBeNull();
  });

  it('follows what is typed and ticked for a first statement', () => {
    const typed = { opening: 56000, closing: 84010 };
    const before = signOffFigures(preview(), typed, NONE, 2);
    expect(before).toMatchObject({ expected: 840.1, difference: -60, addsUp: true, ready: false });
    const after = signOffFigures(preview(), typed, new Set(['cheque']), 2);
    expect(after).toMatchObject({
      outstanding: -205,
      difference: 0,
      booksAgree: true,
      ready: true,
    });
    expect(
      signOffFigures(preview(), { ...typed, closing: 84011 }, new Set(['cheque']), 2),
    ).toMatchObject({ addsUp: false, ready: false });
    expect(
      signOffFigures(preview({ unmatched_lines: 1 }), typed, new Set(['cheque']), 2).ready,
    ).toBe(false);
  });

  it('needs an opening balance once, then carries on from the last statement', () => {
    const settled = preview({ book_balance: 135.1, earlier: [] });
    expect(signOffFigures(settled, { opening: null, closing: 28010 }, NONE, 2)).toMatchObject({
      difference: 0,
      booksAgree: false,
      ready: false,
    });
    const next = preview({
      opening_balance: 560,
      book_balance: 695.1,
      earlier: null,
      previous: { id: 'p', statement_date: '2026-02-28', closing_balance: 560 },
    });
    expect(signOffFigures(next, { opening: 1, closing: 84010 }, NONE, 2)).toMatchObject({
      opening: 560,
      closing: 840.1,
      ready: true,
    });
  });
});
