import { describe, expect, it } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import {
  approvalNeedFrom,
  approvalRefusal,
  approvalTarget,
  askNote,
  decisionPayload,
  pollDelayMs,
  remoteOutcome,
  saleApprovalNeed,
  timeLeft,
  tillRequestFrom,
  tokenFrom,
} from './approval';

const refused = (details: unknown, status = 403) =>
  new ErpApiError(
    'a 25% discount is over your 10% limit; it needs approval',
    status,
    'FORBIDDEN',
    details,
  );

describe('approval needs from a refusal', () => {
  it('reads an over-limit discount bound to the till session', () => {
    const need = approvalNeedFrom(
      refused({
        reason: 'approval_required',
        approval_action: 'apply_discount',
        resource_id: 'sess-1',
        amount: 12.5,
        discount_pct: 25,
      }),
    );
    expect(need).toMatchObject({
      action: 'apply_discount',
      resourceId: 'sess-1',
      amount: 12.5,
      refused: false,
      tokenField: 'discount_approval_token',
      title: 'A discount needs a manager',
    });
    expect(approvalTarget(need!)).toEqual({
      approval_action: 'apply_discount',
      approval_resource_id: 'sess-1',
      approval_amount: 12.5,
      approval_discount_pct: 25,
    });
  });

  it.each([
    ['invalid pin', 'That PIN is not right. Check it and try again.'],
    [
      "this approver's limit is 25% and the discount is 50%; ask somebody with a higher limit",
      "This approver's limit is 25% and the discount is 50%; ask somebody with a higher limit",
    ],
    ['', 'Not approved.'],
  ])('puts the refusal "%s" in a sentence', (said, shown) => {
    expect(approvalRefusal(new Error(said), 'Not approved.')).toBe(shown);
  });

  it.each([
    ['open_session', 'manager_approval_required', 422],
    ['close_session_with_variance', 'variance_approval_required', 422],
    ['force_close_session', 'variance_approval_required', 422],
    ['cash_out', 'cash_out_approval_required', 403],
  ] as const)('reads the exact drawer approval for %s', (action, reason, status) => {
    const details = { approval_action: action, reason, resource_id: 'drawer-or-shift', amount: 11 };
    const need = approvalNeedFrom(refused(details, status));
    expect(need).toMatchObject({
      action,
      resourceId: 'drawer-or-shift',
      amount: 11,
      refused: false,
      tokenField: 'approval_token',
    });
    expect(approvalTarget(need!)).toEqual({
      approval_action: action,
      approval_resource_id: 'drawer-or-shift',
      approval_amount: 11,
    });
    expect(approvalNeedFrom(refused({ ...details, amount: null }, status))).toBeNull();
    expect(approvalNeedFrom(refused({ ...details, resource_id: '' }, status))).toBeNull();
  });

  it('binds a refund to the sale being returned and its net refund', () => {
    const need = approvalNeedFrom(
      refused({
        reason: 'approval_required',
        approval_action: 'process_return',
        net_refund: '80.4',
      }),
      { saleId: 'sale-9' },
    );
    expect(need).toMatchObject({
      resourceId: 'sale-9',
      amount: 80.4,
      tokenField: 'approval_token',
    });
    expect(
      approvalNeedFrom(refused({ reason: 'approval_required', approval_action: 'process_return' })),
    ).toBeNull();
  });

  it('reads a return past its window as an override on the sale (a 422)', () => {
    const need = approvalNeedFrom(
      refused(
        {
          reason: 'return_window_expired',
          approval_action: 'return_window_override',
          return_window_days: 30,
        },
        422,
      ),
      { saleId: 'sale-9' },
    );
    expect(need).toMatchObject({
      action: 'return_window_override',
      resourceId: 'sale-9',
      amount: null,
      tokenField: 'window_override_token',
      refused: false,
    });
    expect(approvalTarget(need!)).toEqual({
      approval_action: 'return_window_override',
      approval_resource_id: 'sale-9',
    });
  });

  it('names the rule of the company that asks, and only then', () => {
    const details = {
      reason: 'approval_required',
      approval_action: 'apply_discount',
      resource_id: 'sess-1',
    };
    expect(approvalNeedFrom(refused(details))?.rule).toBeNull();
    const rule = { rule: 'pos.overring.policy', rule_title: 'Discounts by hand' };
    expect(approvalNeedFrom(refused({ ...details, ...rule }))?.rule).toEqual({
      key: 'pos.overring.policy',
      title: 'Discounts by hand',
    });
  });

  it('asks again when a token was refused, and ignores other refusals', () => {
    const need = approvalNeedFrom(
      refused({
        reason: 'approver_limit_exceeded',
        approval_action: 'cash_refund',
        resource_id: 'sale-2',
        amount: 30,
      }),
    );
    expect(need).toMatchObject({ refused: true, tokenField: 'cash_refund_approval_token' });
    expect(approvalNeedFrom(refused({ reason: 'insufficient_stock' }))).toBeNull();
    expect(
      approvalNeedFrom(
        refused({
          reason: 'approval_required',
          approval_action: 'mfa_enrollment',
          resource_id: 'x',
        }),
      ),
    ).toBeNull();
    expect(approvalNeedFrom(refused({ reason: 'approval_required' }, 409))).toBeNull();
    expect(approvalNeedFrom(new Error('network'))).toBeNull();
  });
});

describe('tokens and remote requests', () => {
  it('finds the token in a credential check, wrapped or not', () => {
    expect(tokenFrom({ success: true, data: { verified: true, approval_token: ' t1 ' } })).toBe(
      't1',
    );
    expect(tokenFrom({ approval_token: 't2' })).toBe('t2');
    expect(tokenFrom({ success: true, data: { verified: true } })).toBeNull();
    expect(tokenFrom(null)).toBeNull();
  });

  it('reads a claim, treating anything unknown as still waiting', () => {
    expect(
      remoteOutcome({ status: 'approved', approval_token: 'tok', approved_by_name: 'Mona' }),
    ).toEqual({
      status: 'approved',
      token: 'tok',
      decidedBy: 'Mona',
      reason: '',
    });
    expect(
      remoteOutcome({
        status: 'rejected',
        approved_by_name: 'Mona',
        decision_reason: ' Too much ',
      }),
    ).toMatchObject({ status: 'rejected', reason: 'Too much' });
    expect(remoteOutcome({ status: 'weird' }).status).toBe('pending');
    expect(remoteOutcome(undefined)).toEqual({
      status: 'pending',
      token: null,
      decidedBy: '',
      reason: '',
    });
  });

  it('polls quickly first, then every 4 s, and counts down the 10 minutes', () => {
    expect([0, 1, 2, 10].map(pollDelayMs)).toEqual([1500, 2000, 2500, 4000]);
    expect(timeLeft(0, 0)).toBe('10:00');
    expect(timeLeft(0, 61_500)).toBe('8:59');
    expect(timeLeft(0, 11 * 60_000)).toBe('0:00');
  });
});

describe('asking before the money is taken', () => {
  const answer = {
    required: true,
    message: 'a 50.00% discount is over your 10% limit; it needs approval',
    approval: {
      reason: 'approval_required',
      approval_action: 'apply_discount',
      resource_id: 'sess-1',
      amount: 125,
      discount_pct: 50,
    },
  };

  it('reads the same need checkout would refuse with', () => {
    const need = saleApprovalNeed(answer);
    expect(need).toEqual(
      approvalNeedFrom(refused(answer.approval)) && {
        ...approvalNeedFrom(refused(answer.approval)),
        message: answer.message,
      },
    );
    expect(need).toMatchObject({
      amount: 125,
      refused: false,
      tokenField: 'discount_approval_token',
    });
  });

  it('asks for nothing when the cashier may book it alone, or the answer is unreadable', () => {
    for (const res of [
      { required: false },
      null,
      'yes',
      { required: true },
      { required: true, approval: {} },
    ])
      expect(saleApprovalNeed(res)).toBeNull();
  });

  it('sends the reason and the share of the goods with the request', () => {
    const need = saleApprovalNeed(answer);
    if (!need) throw new Error('no need');
    const money = (n: number) => `EGP ${n.toFixed(2)}`;
    expect(askNote(need, 'Price match', 250, money)).toBe(
      'Price match · 50% off goods worth EGP 250.00',
    );
    expect(askNote(need, undefined, 375, money)).toBe('33.3% off goods worth EGP 375.00');
    expect(askNote({ ...need, action: 'process_return' }, 'Broken', 250, money)).toBe('Broken');
  });
});

describe('the manager screen', () => {
  const now = Date.parse('2026-11-28T12:05:00Z');
  const row = {
    id: 'apr-1',
    created_at: '2026-11-28T12:00:00Z',
    raw_payload: {
      binding: { action: 'apply_discount', resource_id: 'sess-1', amount: 12.5 },
      metadata: {
        cashier_name: 'Omar',
        requested_by: 'cashier-1',
        discount_pct: 12.5,
        register_name: 'Front till',
        reason: 'Loyal regular',
        rule: 'pos.overring.policy',
        rule_title: 'Discounts by hand',
        submitted_at: '2026-11-28T12:00:00Z',
        amount: 12.5,
      },
    },
  };

  it('shows who asks, on which till, for how much, and when', () => {
    expect(tillRequestFrom(row, now)).toMatchObject({
      id: 'apr-1',
      title: 'A discount needs a manager',
      boundAmount: 12.5,
      discountPct: 12.5,
      requesterId: 'cashier-1',
      shownAmount: 12.5,
      cashier: 'Omar',
      register: 'Front till',
      reason: 'Loyal regular',
      rule: 'Discounts by hand',
      stale: false,
    });
    expect(tillRequestFrom(row, now + 10 * 60_000)?.stale).toBe(true);
  });

  it('stops offering decisions at the countdown boundary or without a readable time', () => {
    expect(tillRequestFrom(row, Date.parse('2026-11-28T12:10:00Z'))?.stale).toBe(true);
    const unknownTime = {
      id: 'apr-3',
      raw_payload: { binding: { action: 'cash_out', resource_id: 'till-1' } },
    };
    expect(tillRequestFrom(unknownTime, now)).toMatchObject({ submittedAt: null, stale: true });
  });

  it('shows a void at the sale total but decides it with no bound amount', () => {
    const voidRow = {
      id: 'apr-2',
      raw_payload: JSON.stringify({
        binding: { action: 'void_sale', resource_id: 'sale-1' },
        metadata: { amount: 99, submitted_at: '2026-11-28T12:04:00Z' },
      }),
    };
    const request = tillRequestFrom(voidRow, now)!;
    expect(request).toMatchObject({ title: 'Void a sale', boundAmount: null, shownAmount: 99 });
    expect(decisionPayload(request, 'approve', ' Mona ', '')).toEqual({
      id: 'apr-2',
      decision: 'approve',
      approval_action: 'void_sale',
      approval_resource_id: 'sale-1',
      approval_amount: null,
      approver_name: 'Mona',
    });
    expect(decisionPayload(request, 'reject', 'Mona', ' Not this time ')['reason']).toBe(
      'Not this time',
    );
  });

  it('skips rows that are not a till request', () => {
    expect(tillRequestFrom({ id: 'x', raw_payload: {} }, now)).toBeNull();
  });
});
