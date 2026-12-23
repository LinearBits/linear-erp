import { describe, expect, it } from 'vitest';
import { actionAvailable, actionWhenFields } from '@erp/kit/actionRules';
import { ENTRY_ACTIONS } from './entryActions';

const viewer = { userId: 'u1', employeeIds: ['emp-9'], roles: [], now: new Date() };
const offered = (record: Record<string, unknown>) =>
  ENTRY_ACTIONS.filter((action) => actionAvailable(action, record, viewer)).map(({ id }) => id);

describe('commission entry actions', () => {
  it('leaves an entry a payslip pays to payroll', () => {
    const entry = { id: 'e1', employee_id: 'emp-1', status: 'approved' };
    expect(offered(entry)).toEqual(['approve', 'pay-cash', 'pay-bank', 'void']);
    expect(offered({ ...entry, payroll_item_id: 'p1' })).toEqual(['approve']);
    expect(offered({ ...entry, employee_id: 'emp-9' })).toEqual([]);
    expect(actionWhenFields(ENTRY_ACTIONS)).toContain('payroll_item_id');
  });
});
