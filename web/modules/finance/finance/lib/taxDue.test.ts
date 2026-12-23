import { describe, expect, it } from 'vitest';
import { buildTaxPayment, taxDue, taxDueRows, taxDueTotals, type TaxDueReturn } from './taxDue';

const TODAY = '2026-05-10';

const filed = (extra: Partial<TaxDueReturn>): TaxDueReturn => ({
  id: 'r',
  report_type: 'vat_return',
  period_start: '2026-01-01T00:00:00Z',
  period_end: '2026-03-31T00:00:00Z',
  status: 'submitted',
  submitted_at: '2026-04-10T09:00:00Z',
  amount_due: 70,
  amount_paid: 0,
  ...extra,
});

describe('tax due on a return', () => {
  it('reads the payment state from the amounts', () => {
    const state = (extra: Partial<TaxDueReturn>) => taxDue(filed(extra), TODAY)?.state;
    expect(state({})).toBe('due');
    expect(state({ due_date: '2026-05-10' })).toBe('due');
    expect(state({ due_date: '2026-04-30T00:00:00Z' })).toBe('overdue');
    expect(state({ amount_paid: '30.0000' })).toBe('part-paid');
    expect(state({ amount_paid: 30, due_date: '2026-04-30' })).toBe('overdue');
    expect(state({ amount_paid: 70 })).toBe('paid');
    expect(state({ amount_due: -12.5, due_date: '2026-04-30' })).toBe('refund-due');
    expect(state({ amount_due: -12.5, amount_paid: 12.5 })).toBe('refunded');
    expect(state({ amount_due: 0 })).toBe('nothing');
  });

  it('says nothing of drafts and of returns filed before payments were tracked', () => {
    expect(taxDue(filed({ status: 'draft', submitted_at: null }), TODAY)).toBeNull();
    expect(taxDue(filed({ submitted_at: null, amount_due: null }), TODAY)).toBeNull();
  });

  it('leaves no binary noise in what is left', () => {
    expect(taxDue(filed({ amount_due: 0.3, amount_paid: 0.1 }), TODAY)?.outstanding).toBe(0.2);
  });

  it('lists what is unpaid by due date and totals it', () => {
    const rows = taxDueRows(
      [
        filed({ id: 'none', due_date: null, amount_due: 5 }),
        filed({ id: 'late', due_date: '2026-04-30' }),
        filed({ id: 'paid', amount_paid: 70 }),
        filed({ id: 'soon', due_date: '2026-06-01', amount_due: 10, amount_paid: 4 }),
        filed({ id: 'back', due_date: '2026-06-02', amount_due: -8 }),
      ],
      TODAY,
    );
    expect(rows.map((r) => r.taxReturn.id)).toEqual(['late', 'soon', 'back', 'none']);
    expect(taxDueTotals(rows)).toEqual({ toPay: 81, toReceive: 8, overdue: 1 });
  });

  it('checks a payment before it is sent', () => {
    const due = { state: 'due', outstanding: 40, refund: false } as const;
    const draft = { amount: '40.00', accountId: 'a1', date: '2026-05-01', reference: ' P-1 ' };
    expect(buildTaxPayment('r', due, draft, TODAY, 2)).toEqual({
      payload: {
        id: 'r',
        amount: 40,
        payment_account_id: 'a1',
        payment_date: '2026-05-01',
        reference: 'P-1',
      },
    });
    const field = (extra: Partial<typeof draft>, decimals = 2) => {
      const built = buildTaxPayment('r', due, { ...draft, ...extra }, TODAY, decimals);
      return 'field' in built ? built.field : null;
    };
    expect(field({ amount: '40.01' })).toBe('amount');
    expect(field({ amount: '-1' })).toBe('amount');
    expect(field({ amount: '1.5' }, 0)).toBe('amount');
    expect(field({ accountId: '' })).toBe('accountId');
    expect(field({ date: '2026-05-11' })).toBe('date');
    expect(field({ reference: ' ' })).toBe('reference');
  });
});
