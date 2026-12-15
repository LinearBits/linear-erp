// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { notAwaitingApproval } from '@erp/kit/actionRules';
import type { ErpEntitySurface } from '@erp/kit/entity';

const resource = vi.hoisted(() => ({
  current: { data: undefined as unknown, error: null as string | null, loading: true },
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({ ...resource.current, reload: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

import { usePendingApprovalRows } from './usePendingApprovals';

const gate = notAwaitingApproval();
const surface = {
  entity: 'Timesheet',
  actions: [{ id: 'approve', label: 'Approve', fn: 'approveTimesheet', ...gate }],
} as unknown as ErpEntitySurface;
const rows = [{ id: 't1' }, { id: 't2' }];

describe('usePendingApprovalRows', () => {
  it('holds gated actions back until the answer comes, then shows them where nothing waits', () => {
    resource.current = { data: undefined, error: null, loading: true };
    const { result, rerender } = renderHook(() => usePendingApprovalRows(surface, rows, [], null));
    expect(result.current.rows.map((row) => gate.when?.(row, {} as never))).toEqual([false, false]);

    resource.current = {
      data: new Map([['t2', { approvalId: 'ap-2', requestedByMe: false, canDecide: false }]]),
      error: null,
      loading: false,
    };
    rerender();
    expect(result.current.rows.map((row) => gate.when?.(row, {} as never))).toEqual([true, false]);
  });

  it('shows the actions when the read fails: the server still refuses a held record', () => {
    resource.current = { data: undefined, error: 'Network error', loading: false };
    const { result } = renderHook(() => usePendingApprovalRows(surface, rows, [], null));
    expect(result.current.rows.map((row) => gate.when?.(row, {} as never))).toEqual([true, true]);
  });
});
