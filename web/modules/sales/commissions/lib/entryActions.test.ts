import { afterEach, describe, expect, it, vi } from 'vitest';
import { actionAvailable, actionWhenFields } from '@erp/kit/actionRules';
import { ReasonRequired } from '@erp/components/entityActions';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { ENTRY_ACTIONS } from './entryActions';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

const viewer = { userId: 'u1', employeeIds: ['emp-9'], roles: [], now: new Date() };
const offered = (record: Record<string, unknown>) =>
  ENTRY_ACTIONS.filter((action) => actionAvailable(action, record, viewer)).map(({ id }) => id);

afterEach(() => vi.mocked(callErpFunction).mockReset());

describe('commission entry actions', () => {
  it('leaves an entry a payslip pays to payroll', () => {
    const entry = { id: 'e1', employee_id: 'emp-1', status: 'approved' };
    expect(offered(entry)).toEqual(['approve', 'pay-cash', 'pay-bank', 'void']);
    expect(offered({ ...entry, payroll_item_id: 'p1' })).toEqual(['approve']);
    expect(offered({ ...entry, employee_id: 'emp-9' })).toEqual([]);
    expect(actionWhenFields(ENTRY_ACTIONS)).toContain('payroll_item_id');
  });

  const run = (id: string, reason = '') =>
    ENTRY_ACTIONS.find((action) => action.id === id)!.run({ id: 'e1' }, { reason });

  it('names the entry by its id, so a rule of the company can read it', async () => {
    await run('approve');
    await run('pay-cash');
    await run('void', 'Wrong rate');
    expect(vi.mocked(callErpFunction).mock.calls).toEqual([
      ['approveCommissionEntries', { id: 'e1' }],
      ['markCommissionEntriesPaid', { id: 'e1', payment_method: 'cash' }],
      ['voidCommissionEntries', { id: 'e1', reason: 'Wrong rate' }],
    ]);
  });

  it('shows what refused the entry, and asks the only approver for a reason', async () => {
    const refusal = new ErpApiError('Commission over 500 waits for the owner.', 422, 'DOMAIN', {
      rule: 'record.commissionentry.status',
      rule_title: 'Large commission',
    });
    vi.mocked(callErpFunction).mockRejectedValue(refusal);
    await expect(run('approve')).rejects.toBe(refusal);
    vi.mocked(callErpFunction).mockRejectedValue(
      new ErpApiError('give a reason', 400, 'VALIDATION', {
        reason: 'self_approval_reason_required',
      }),
    );
    await expect(run('approve')).rejects.toBeInstanceOf(ReasonRequired);
    await expect(run('approve', 'Agreed by phone')).rejects.toBeInstanceOf(ErpApiError);
  });
});
