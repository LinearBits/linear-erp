import { describe, expect, it } from 'vitest';
import { readChainProgress } from './approvalChain';
import { requestSource } from './requestSource';

const now = new Date('2026-12-27T12:00:00Z');
const chainOf = (id: string, name: string) => ({
  chain: { id, name, stages: [{ name: 'Manager', approver: { type: 'role', role: 'manager' } }] },
});
const sourceOf = (row: Record<string, unknown>) =>
  requestSource(row, readChainProgress({ status: 'pending', ...row }, now));

describe('what sent a request to its approvers', () => {
  it('is the approval chain it was routed by', () => {
    expect(sourceOf(chainOf('5b0c', 'Big purchases'))).toEqual({
      kind: 'chain',
      id: '5b0c',
      name: 'Big purchases',
    });
  });

  it('is the workflow whose step asks', () => {
    expect(sourceOf(chainOf('workflow:w-7', 'Check big orders'))).toEqual({
      kind: 'workflow',
      id: 'w-7',
      name: 'Check big orders',
    });
  });

  it('is the routing rule, with or without a chain made from it', () => {
    const rule = { kind: 'rule', id: 'approval.route', name: '' };
    expect(sourceOf(chainOf('rule:approval.route', 'Approval rule'))).toEqual(rule);
    expect(sourceOf({ raw_payload: { used_logic: true, amount: 900 } })).toEqual(rule);
  });

  it('is nothing the company set up for a standard approval', () => {
    expect(sourceOf(chainOf('default:leave_request', 'Leave approval'))).toBeNull();
    expect(sourceOf({ raw_payload: { used_logic: false } })).toBeNull();
    expect(sourceOf({})).toBeNull();
  });
});
