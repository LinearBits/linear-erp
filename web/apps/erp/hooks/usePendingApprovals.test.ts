import { afterEach, describe, expect, it, vi } from 'vitest';

const call = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: call }));

import { loadPendingApprovals } from './usePendingApprovals';

describe('loadPendingApprovals', () => {
  afterEach(() => vi.clearAllMocks());

  it('asks about a hundred records per call and merges the answers', async () => {
    const ids = Array.from({ length: 150 }, (_, i) => `r${i}`);
    call.mockImplementation(async (_name: string, payload: { record_ids: string[] }) => ({
      items: payload.record_ids
        .filter((id) => id === 'r0' || id === 'r120')
        .map((id) => ({ record_id: id, approval_id: `ap-${id}` })),
    }));
    const signal = new AbortController().signal;
    const approvals = await loadPendingApprovals('timesheet', ids, signal);
    expect(call).toHaveBeenCalledTimes(2);
    expect(call).toHaveBeenNthCalledWith(
      1,
      'getPendingApprovals',
      { record_type: 'timesheet', record_ids: ids.slice(0, 100) },
      signal,
    );
    expect(call.mock.calls[1]?.[1]).toEqual({
      record_type: 'timesheet',
      record_ids: ids.slice(100),
    });
    expect([...approvals.keys()]).toEqual(['r0', 'r120']);
    expect(approvals.get('r120')?.approvalId).toBe('ap-r120');
  });

  it('asks about each record type a row can wait on', async () => {
    call.mockImplementation(async (_name: string, payload: { record_type: string }) => ({
      items:
        payload.record_type === 'customer_refund'
          ? [{ record_id: 'refund-1', approval_id: 'ap-refund' }]
          : [{ record_id: 'disb-1', approval_id: 'ap-disb' }],
    }));
    const approvals = await loadPendingApprovals(
      ['supplier_payment', 'customer_refund'],
      ['disb-1', 'refund-1', 'paid-1'],
      new AbortController().signal,
    );
    expect(call.mock.calls.map((c) => (c[1] as { record_type: string }).record_type)).toEqual([
      'supplier_payment',
      'customer_refund',
    ]);
    expect(Object.fromEntries([...approvals].map(([id, a]) => [id, a.approvalId]))).toEqual({
      'disb-1': 'ap-disb',
      'refund-1': 'ap-refund',
    });
  });
});
