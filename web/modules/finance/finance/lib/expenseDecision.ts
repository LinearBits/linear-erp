import type { PendingApproval } from '@erp/kit/actionRules';
import { callErpFunction, listEntities } from '@erp-platform/api/client';

export type ExpenseDecision = 'approved' | 'rejected';

/** The pending approval request a submitted expense waits for, if any can be read. */
async function pendingRequestId(expenseId: string): Promise<string | null> {
  try {
    const page = await listEntities('ApprovalWorkflow', {
      filter: { entity_type: 'expense', entity_id: expenseId, status: 'pending' },
      size: 1,
      fields: ['id'],
    });
    const id = page.items[0]?.id;
    return typeof id === 'string' && id ? id : null;
  } catch {
    return null;
  }
}

/**
 * Approves or rejects a pending expense. A submitted expense waits for its
 * approval request (a chain, or the approver a rule named), so the verdict
 * decides that request (`decideApprovalRequest`, as the Approvals inbox
 * does) and the expense moves with it. One without a request is decided
 * directly (`approveExpense` / `rejectExpense`). `pending` is the request
 * the expense's list already found it waiting for, if any.
 */
export async function decideExpense(
  expenseId: string,
  decision: ExpenseDecision,
  reason?: string,
  pending?: PendingApproval | null,
): Promise<unknown> {
  const why = reason?.trim() ? { reason: reason.trim() } : {};
  const requestId = pending?.approvalId || (await pendingRequestId(expenseId));
  if (requestId) {
    return callErpFunction('decideApprovalRequest', { approval_id: requestId, decision, ...why });
  }
  return callErpFunction(decision === 'approved' ? 'approveExpense' : 'rejectExpense', {
    expense_id: expenseId,
    ...why,
  });
}
