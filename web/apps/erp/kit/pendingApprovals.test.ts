import { describe, expect, it } from 'vitest';
import { PENDING_APPROVAL_FIELD } from './actionRules';
import {
  approvalRecordTypes,
  pendingApprovalPath,
  readPendingApprovals,
  withPendingApproval,
} from './pendingApprovals';

describe('records waiting for an approval request', () => {
  it('names the record type of each entity a request can be about', () => {
    expect(approvalRecordTypes('LeaveRequest')).toEqual(['leave_request']);
    expect(approvalRecordTypes('Invoice')).toEqual(['supplier_bill']);
    expect(approvalRecordTypes('Payment')).toEqual(['supplier_payment', 'customer_refund']);
    expect(approvalRecordTypes('Product')).toEqual([]);
  });

  it('reads the server answer by record, skipping what it cannot use', () => {
    const approvals = readPendingApprovals({
      items: [
        { record_id: 'r1', approval_id: 'ap-1', requested_by_me: true, can_decide: false },
        { record_id: 'r2', approval_id: 'ap-2', can_decide: true },
        { record_id: 'r3' },
        null,
      ],
    });
    expect([...approvals]).toEqual([
      ['r1', { approvalId: 'ap-1', requestedByMe: true, canDecide: false }],
      ['r2', { approvalId: 'ap-2', requestedByMe: false, canDecide: true }],
    ]);
    expect(readPendingApprovals(null).size).toBe(0);
  });

  it('marks only the records that wait', () => {
    const approvals = readPendingApprovals({ items: [{ record_id: 'r1', approval_id: 'ap-1' }] });
    const free = { id: 'r2', status: 'pending' };
    expect(withPendingApproval(free, approvals)).toBe(free);
    expect(withPendingApproval({ id: 'r1' }, approvals)[PENDING_APPROVAL_FIELD]).toEqual({
      approvalId: 'ap-1',
      requestedByMe: false,
      canDecide: false,
    });
  });

  it('links to the request, to the viewer’s own requests, or nowhere', () => {
    const theirs = { approvalId: 'ap 1', requestedByMe: false, canDecide: false };
    expect(pendingApprovalPath(theirs, true)).toBe('/erp/operations/approvals?record=ap%201');
    expect(pendingApprovalPath(theirs, false)).toBeNull();
    expect(pendingApprovalPath({ ...theirs, requestedByMe: true }, false)).toBe(
      '/erp/operations/inbox?box=mine',
    );
  });
});
