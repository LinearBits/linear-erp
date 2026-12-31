import { describe, expect, it } from 'vitest';
import { categoryTotals, expenseMove, isImageUrl, readExpenses, receiptUrls } from './expenses';

const EXPENSES = readExpenses([
  { id: 'a', category: 'rent', amount: 1000, expense_date: '2026-11-01', status: 'paid' },
  {
    id: 'b',
    category: 'rent',
    amount: '500',
    expense_date: '2026-11-15T10:00:00Z',
    status: 'approved',
  },
  { id: 'c', category: 'supplies', amount: 80, expense_date: '2026-11-03', status: 'approved' },
  { id: 'd', category: 'supplies', amount: 999, expense_date: '2026-11-03', status: 'pending' },
  { id: 'e', amount: 20, expense_date: '2026-10-31', status: 'paid' },
  { id: 'f', amount: 30, expense_date: '2026-11-05', status: 'paid' },
]);

describe('expenses', () => {
  it('reads expenses with defaults', () => {
    expect(EXPENSES[1]).toMatchObject({ amount: 500, date: '2026-11-15' });
    expect(EXPENSES[4]?.category).toBe('other');
  });

  it('totals booked spend per category within the period', () => {
    expect(categoryTotals(EXPENSES, '2026-11-01', '2026-11-30')).toEqual([
      { category: 'rent', amount: 1500, count: 2 },
      { category: 'supplies', amount: 80, count: 1 },
      { category: 'other', amount: 30, count: 1 },
    ]);
    const kwd = readExpenses([
      { id: 'k1', category: 'travel', amount: 1.125, expense_date: '2026-11-01', status: 'paid' },
      { id: 'k2', category: 'travel', amount: 2.25, expense_date: '2026-11-02', status: 'paid' },
    ]);
    expect(categoryTotals(kwd, '2026-11-01', '2026-11-30', 3)).toEqual([
      { category: 'travel', amount: 3.375, count: 2 },
    ]);
  });

  it('offers only the lifecycle moves the server allows', () => {
    expect(expenseMove('draft', 'pending')?.fn).toBe('submitExpenseForApproval');
    expect(expenseMove('rejected', 'pending')?.fn).toBe('submitExpenseForApproval');
    expect(expenseMove('pending', 'approved')?.fn).toBe('approveExpense');
    expect(expenseMove('pending', 'rejected')).toMatchObject({
      fn: 'rejectExpense',
      needsReason: true,
    });
    expect(expenseMove('approved', 'paid')?.permission).toBe('expense:approve');
    expect(expenseMove('paid', 'approved')).toBeNull();
    expect(expenseMove('draft', 'paid')).toBeNull();
  });

  it('reads receipts kept on the expense and keeps only safe links', () => {
    expect(
      receiptUrls({
        raw_payload: {
          receipt_urls: [
            'https://files.example/r1.jpg',
            '/uploads/r2.pdf',
            'javascript:alert(1)',
            '//evil/x.png',
            3,
          ],
        },
      }),
    ).toEqual(['https://files.example/r1.jpg', '/uploads/r2.pdf']);
    expect(receiptUrls({ raw_payload: JSON.stringify({ receipt_urls: ['/r.png'] }) })).toEqual([
      '/r.png',
    ]);
    expect(receiptUrls({ raw_payload: 'nope' })).toEqual([]);
    expect(receiptUrls(undefined)).toEqual([]);
    expect(isImageUrl('/r.PNG?x=1')).toBe(true);
    expect(isImageUrl('/r.pdf')).toBe(false);
  });
});
