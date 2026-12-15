import { describe, expect, it } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import {
  approvalTokenFrom,
  claimIsFinal,
  pettyApprovalNeed,
  pettyApprovalTarget,
  pollDelayMs,
  remoteOutcome,
} from './pettyApproval';

const refusal = (details: Record<string, unknown>, status = 403) =>
  new ErpApiError('a manager must approve paying an expense from the drawer', status, undefined, {
    approval_action: 'petty_cash',
    resource_id: 's1',
    amount: 12.5,
    ...details,
  });

describe('pettyApprovalNeed', () => {
  it('reads the session and amount an approval must be bound to', () => {
    const need = pettyApprovalNeed(refusal({ reason: 'approval_required' }));
    expect(need).toEqual({
      sessionId: 's1',
      amount: 12.5,
      message: 'a manager must approve paying an expense from the drawer',
      refused: false,
    });
    expect(need && pettyApprovalTarget(need)).toEqual({
      approval_action: 'petty_cash',
      approval_resource_id: 's1',
      approval_amount: 12.5,
    });
    expect(pettyApprovalNeed(refusal({ reason: 'approval_refused' }))?.refused).toBe(true);
  });

  it('is null for any other refusal', () => {
    expect(pettyApprovalNeed(new Error('Offline'))).toBeNull();
    expect(pettyApprovalNeed(new ErpApiError('Forbidden', 403))).toBeNull();
    expect(pettyApprovalNeed(refusal({ reason: 'approval_required' }, 422))).toBeNull();
    expect(pettyApprovalNeed(refusal({ reason: 'no_open_session' }))).toBeNull();
    expect(
      pettyApprovalNeed(refusal({ reason: 'approval_required', approval_action: 'cash_out' })),
    ).toBeNull();
    expect(pettyApprovalNeed(refusal({ reason: 'approval_required', resource_id: '' }))).toBeNull();
    expect(pettyApprovalNeed(refusal({ reason: 'approval_required', amount: 'x' }))).toBeNull();
  });
});

describe('approval answers', () => {
  it('finds the token wrapped in data or at the top', () => {
    expect(approvalTokenFrom({ success: true, data: { approval_token: ' tok ' } })).toBe('tok');
    expect(approvalTokenFrom({ approval_token: 'tok' })).toBe('tok');
    expect(approvalTokenFrom({ success: true, data: {} })).toBeNull();
    expect(approvalTokenFrom(null)).toBeNull();
  });

  it('reads a remote request, taking an unknown status as still pending', () => {
    expect(
      remoteOutcome({ status: 'APPROVED', approval_token: 'tok', approved_by_name: 'Sam' }),
    ).toEqual({ status: 'approved', token: 'tok', decidedBy: 'Sam' });
    expect(remoteOutcome({ status: 'rejected' })).toEqual({
      status: 'rejected',
      token: null,
      decidedBy: '',
    });
    expect(remoteOutcome({ status: 'queued' }).status).toBe('pending');
    expect(remoteOutcome(undefined).status).toBe('pending');
  });

  it('gives up on a claim only when no later poll can get past the failure', () => {
    for (const status of [400, 401, 403, 404, 409, 422]) {
      expect(claimIsFinal(new ErpApiError('No', status))).toBe(true);
    }
    for (const status of [0, 408, 429, 500, 503]) {
      expect(claimIsFinal(new ErpApiError('Later', status))).toBe(false);
    }
    expect(claimIsFinal(new TypeError('Failed to fetch'))).toBe(false);
  });

  it('polls quickly at first and no slower than every 4 seconds', () => {
    expect(pollDelayMs(0)).toBe(1500);
    expect(pollDelayMs(2)).toBe(2500);
    expect(pollDelayMs(50)).toBe(4000);
  });
});
