import { describe, expect, it } from 'vitest';
import { reconciliationProgress, type BankReconciliation } from './bankStatement';

function recon(overrides: Partial<BankReconciliation>): BankReconciliation {
  return {
    account_id: 'bank',
    from: '2026-11-01',
    to: '2026-11-30',
    statement_lines: [],
    ledger_lines: [],
    suggestions: [],
    book_balance: 0,
    statement_total: 0,
    unmatched_statement: 0,
    unmatched_ledger: 0,
    ...overrides,
  };
}

const line = (id: string, amount: number, ledger?: string) => ({
  id,
  account_id: 'bank',
  statement_date: '2026-11-02',
  description: '',
  reference: '',
  amount,
  ledger_id: ledger,
});

describe('bank reconciliation progress', () => {
  it('measures matched lines and the difference left to explain', () => {
    const progress = reconciliationProgress(
      recon({
        statement_lines: [line('a', 100, 'l1'), line('b', -40.1), line('c', 25.05)],
        unmatched_statement: -15.05,
        unmatched_ledger: 10.1,
      }),
    );
    expect(progress.matchedShare).toBeCloseTo(1 / 3);
    expect(progress.difference).toBe(-25.15);
    expect(progress.reconciled).toBe(false);
  });

  it('is reconciled when every line on both sides is matched', () => {
    const progress = reconciliationProgress(
      recon({
        statement_lines: [line('a', 100, 'l1')],
        ledger_lines: [
          {
            ledger_id: 'l1',
            account_id: 'bank',
            journal_id: 'j',
            journal_number: 'J-1',
            date: '2026-11-02',
            description: '',
            reference: '',
            amount: 100,
            matched_line_id: 'a',
          },
        ],
      }),
    );
    expect(progress).toEqual({ matchedShare: 1, difference: 0, reconciled: true });
    expect(reconciliationProgress(null)).toEqual({
      matchedShare: 0,
      difference: 0,
      reconciled: false,
    });
  });
});
