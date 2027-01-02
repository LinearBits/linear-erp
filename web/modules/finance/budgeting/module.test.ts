import { describe, expect, it } from 'vitest';
import { isFieldEditable } from '@erp/kit/entity';
import budgeting from './module';

describe('budgeting module', () => {
  it('locks a budget’s fiscal year once it leaves draft, as the server refuses the change', () => {
    const surface = budgeting.entities?.find((s) => s.id === 'budgets');
    const year = surface?.fields.find((f) => f.key === 'fiscal_year');
    if (!surface || !year) throw new Error('the budgets surface has no fiscal year');
    expect(isFieldEditable(surface, year, { id: 'b1', status: 'draft' })).toBe(true);
    for (const status of ['pending', 'approved', 'closed']) {
      expect(isFieldEditable(surface, year, { id: 'b1', status })).toBe(false);
    }
  });

  it('allows archiving budgets and budget lines via entity surfaces', () => {
    expect(budgeting.entities?.find((s) => s.id === 'budgets')?.allowDelete).toBe(true);
    expect(budgeting.entities?.find((s) => s.id === 'lines')?.allowDelete).toBe(true);
  });
});
