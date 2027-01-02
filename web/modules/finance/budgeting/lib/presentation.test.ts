import { describe, expect, it } from 'vitest';
import {
  accountLedgerPath,
  budgetingPath,
  budgetStatus,
  budgetStatusKey,
  latestBudgetsNote,
  percent,
  periodLabel,
  shownLinesNote,
} from './presentation';

describe('budgeting presentation', () => {
  it('builds module and ledger links', () => {
    expect(budgetingPath('planner')).toBe('/erp/budgeting/planner');
    expect(budgetingPath('budgets', 'new=1')).toBe('/erp/budgeting/budgets?new=1');
    expect(accountLedgerPath('a 1', '2026-01-01', '2026-12-31')).toBe(
      '/erp/finance/account-ledger?account=a+1&from=2026-01-01&to=2026-12-31',
    );
  });

  it('reads budget statuses, treating anything unknown as a draft', () => {
    expect(budgetStatus('approved')).toEqual({ label: 'Approved', tone: 'good' });
    expect(budgetStatus('PENDING').tone).toBe('warn');
    expect(budgetStatus('closed').label).toBe('Closed');
    expect(budgetStatus('archived').label).toBe('Draft');
    expect(budgetStatus(undefined).label).toBe('Draft');
    expect(budgetStatus(' Closed ').tone).toBe('muted');
    expect(budgetStatusKey('Closed')).toBe('closed');
    expect(budgetStatusKey(null)).toBe('');
    expect(percent(89.6)).toBe('90%');
  });

  it('says which lines the report filters leave, in words', () => {
    const none = { show: 'all', query: '', unusedHidden: false } as const;
    expect(shownLinesNote(40, 40, { ...none, show: 'over' })).toBeUndefined();
    expect(shownLinesNote(3, 40, none)).toBe('Showing 3 of 40 lines.');
    expect(shownLinesNote(3, 40, { ...none, show: 'over', query: ' rent ' })).toBe(
      'Showing 3 of 40 lines: over budget and matching “rent”.',
    );
    expect(shownLinesNote(1, 40, { show: 'near', query: '', unusedHidden: true })).toBe(
      'Showing 1 of 40 lines: near the limit and used lines only.',
    );
    expect(
      shownLinesNote(2, 40, {
        show: 'all',
        query: '',
        unusedHidden: false,
        budgetName: 'Operating',
        ordersOnly: true,
      }),
    ).toBe('Showing 2 of 40 lines: in Operating and on order only.');
  });

  it('shows a line period as dates in the viewer locale, not raw days', () => {
    const month = periodLabel('2026-01-01', '2026-01-31');
    expect(month).not.toContain('2026-01');
    expect(month).toContain('2026');
    expect(month).toContain('31');
    expect(periodLabel('2026-03-05T00:00:00Z', '2026-03-05')).not.toMatch(/[–-]/);
    expect(periodLabel('2026-02-01', '2026-01-01')).toContain(' – ');
    expect(periodLabel('', '2026-01-31')).toBe('2026-01-31');
    expect(periodLabel('soon', 'later')).toBe('soon – later');
  });

  it('says what the hub budget list leaves out', () => {
    expect(latestBudgetsNote(12, 12, true)).toBeUndefined();
    expect(latestBudgetsNote(12, 30, true)).toBe('The latest 12 of 30 budgets.');
    expect(latestBudgetsNote(12, 30, false)).toBe(
      'The latest 12 of 30 budgets, closed ones hidden.',
    );
  });
});
