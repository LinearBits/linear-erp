import { describe, expect, it } from 'vitest';
import { actionWhenFields } from '@erp/kit/actionRules';
import {
  approvalRecordLink,
  approvalsSurface,
  mayDecideApproval,
  mayWithdrawApproval,
} from './approvals';

const now = new Date('2026-12-12T10:00:00Z');
const me = { userId: 'u-me', employeeIds: ['e-me'], roles: ['manager'], now };
const chain = (requesters: string[]) => ({ id: 'c1', requester_ids: requesters });

describe('mayDecideApproval', () => {
  it('hides a decision on a request the viewer sent, by chain or by route', () => {
    expect(mayDecideApproval({ chain: chain(['u-me']) }, me)).toBe(false);
    expect(
      mayDecideApproval({ raw_payload: JSON.stringify({ requester_ids: ['u-me'] }) }, me),
    ).toBe(false);
    expect(mayDecideApproval({ chain: chain(['u-2']) }, me)).toBe(true);
  });

  it('offers it on their own request when the server allows it', () => {
    expect(mayDecideApproval({ chain: chain(['u-me']), can_self_approve: true }, me)).toBe(true);
  });

  it('hides it on a chain stage the viewer already approved', () => {
    const request = {
      chain: chain(['u-2']),
      current_level: 2,
      approvals: [{ approver_user_id: 'u-me', stage: 1 }],
    };
    expect(mayDecideApproval(request, me)).toBe(true);
    expect(
      mayDecideApproval(
        { ...request, approvals: [...request.approvals, { approver_user_id: 'u-me', stage: 2 }] },
        me,
      ),
    ).toBe(false);
  });

  it('lists each request with the approvers the server reads to let its sender decide it alone', () => {
    // Without required_approvers in the list read, the server never marks a
    // routed request can_self_approve, and its sole admin sees no Approve.
    expect(actionWhenFields(approvalsSurface.actions ?? [])).toContain('required_approvers');
  });

  it('offers everything while the viewer is unknown', () => {
    expect(mayDecideApproval({ chain: chain(['u-me']) }, { now })).toBe(true);
  });
});

describe('mayWithdrawApproval', () => {
  it('lets whoever sent a request outside a chain withdraw it', () => {
    expect(mayWithdrawApproval({ created_by_id: 'u-me' }, me)).toBe(true);
    expect(mayWithdrawApproval({ raw_payload: { requester_ids: ['u-me'] } }, me)).toBe(true);
    expect(mayWithdrawApproval({ created_by_id: 'u-2' }, me)).toBe(false);
  });

  it('leaves a chain request to company admins', () => {
    expect(mayWithdrawApproval({ chain: chain(['u-me']) }, me)).toBe(false);
    expect(mayWithdrawApproval({ chain: chain(['u-2']) }, { ...me, roles: ['owner'] })).toBe(true);
  });
});

describe('approvalRecordLink', () => {
  it('opens the record a request is about where that kind of record opens', () => {
    expect(approvalRecordLink({ entity_type: 'leave_request', entity_id: 'l1' })).toEqual({
      to: '/erp/hr/leave-requests?record=l1',
      label: 'Open the leave request',
    });
    expect(approvalRecordLink({ entity_type: 'payroll_run', entity_id: 'r 1' })?.to).toBe(
      '/erp/payroll/run-detail?id=r%201',
    );
    expect(approvalRecordLink({ entity_type: 'stock_count', entity_id: 'c1' })?.to).toBe(
      '/erp/inventory/counts/c1',
    );
  });

  it('leaves kinds with no page, and requests with no record, as plain text', () => {
    expect(approvalRecordLink({ entity_type: 'workflow_run', entity_id: 'w1' })).toBeNull();
    expect(approvalRecordLink({ entity_type: 'leave_request', entity_id: '' })).toBeNull();
  });
});
