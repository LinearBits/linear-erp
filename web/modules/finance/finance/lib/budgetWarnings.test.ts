import { describe, expect, it } from 'vitest';
import { fieldLinkOf } from '@erp/kit/fieldLinks';
import { billsSurface, expensesSurface } from '../surfaces/moneySurfaces';
import { budgetWarnings } from './budgetWarnings';

const OVER =
  'Budget "Utilities" (2026-01-01 to 2026-12-31): committed 600.00 + this document 500.00 = 1100.00 exceeds the budget of 1000.00 by 100.00 (Rana decides past the budget)';

describe('What the budget check said', () => {
  it('is read from the answer that booked the expense, and from the record later', () => {
    expect(budgetWarnings({ status: 'approved', budget_warnings: [OVER, ' ', 3] })).toEqual([OVER]);
    expect(budgetWarnings({ id: 'e1', raw_payload: { budget_warnings: [OVER] } })).toEqual([OVER]);
    expect(
      budgetWarnings({ id: 'e1', raw_payload: JSON.stringify({ budget_warnings: [OVER] }) }),
    ).toEqual([OVER]);
    for (const none of [undefined, null, 'ok', {}, { raw_payload: 'nope' }]) {
      expect(budgetWarnings(none)).toEqual([]);
    }
  });

  it('stands on an expense and on a bill, and leads to the budgets', () => {
    for (const surface of [expensesSurface, billsSurface]) {
      const field = surface.fields.find((f) => f.label === 'Budget');
      if (!field) throw new Error(`${surface.id} has no budget field`);
      expect(fieldLinkOf(field, { id: 'r1', raw_payload: { budget_warnings: [OVER] } })).toEqual({
        to: '/erp/budgeting',
        label: OVER,
      });
      expect(fieldLinkOf(field, { id: 'r1', raw_payload: {} })).toBeNull();
      // It is no column of the record, so no list or form may ask for it.
      expect([field.column, field.readOnly]).toEqual([false, true]);
    }
  });
});
