import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  list: vi.fn(),
  call: vi.fn(async () => ({})),
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: mocks.list,
  callErpFunction: mocks.call,
}));

import { decideExpense } from './expenseDecision';

describe('decideExpense', () => {
  afterEach(() => vi.clearAllMocks());

  it('decides the approval request a submitted expense waits for', async () => {
    mocks.list.mockResolvedValueOnce({ items: [{ id: 'aw-1' }], total: 1 });
    await decideExpense('e-1', 'rejected', ' no receipt ');
    expect(mocks.list).toHaveBeenCalledWith(
      'ApprovalWorkflow',
      expect.objectContaining({
        filter: { entity_type: 'expense', entity_id: 'e-1', status: 'pending' },
      }),
    );
    expect(mocks.call).toHaveBeenCalledWith('decideApprovalRequest', {
      approval_id: 'aw-1',
      decision: 'rejected',
      reason: 'no receipt',
    });
  });

  it('decides the request the expense list already found without reading it again', async () => {
    await decideExpense('e-4', 'approved', undefined, {
      approvalId: 'aw-4',
      requestedByMe: false,
      canDecide: true,
    });
    expect(mocks.list).not.toHaveBeenCalled();
    expect(mocks.call).toHaveBeenCalledWith('decideApprovalRequest', {
      approval_id: 'aw-4',
      decision: 'approved',
    });
  });

  it('decides an expense without a request directly, also when requests cannot be read', async () => {
    mocks.list.mockResolvedValueOnce({ items: [], total: 0 });
    await decideExpense('e-2', 'approved');
    expect(mocks.call).toHaveBeenLastCalledWith('approveExpense', { expense_id: 'e-2' });

    mocks.list.mockRejectedValueOnce(new Error('forbidden'));
    await decideExpense('e-3', 'rejected', 'late');
    expect(mocks.call).toHaveBeenLastCalledWith('rejectExpense', {
      expense_id: 'e-3',
      reason: 'late',
    });
  });
});
