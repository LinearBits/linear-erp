// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

const calls = vi.fn((..._args: unknown[]) => Promise.resolve({ items: [] }));
const lists = vi.fn((..._args: unknown[]) => Promise.resolve({ items: [], total: 0 }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    if (key) void load(new AbortController().signal);
    return { data: undefined };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => calls(...args),
  listEntities: (...args: unknown[]) => lists(...args),
}));

import { useInboxReads } from './useInboxReads';

describe('useInboxReads', () => {
  it('lists the viewer’s withdrawn or cancelled requests under Sent by me too', () => {
    renderHook(() => useInboxReads(false, 'mine'));
    const statuses = calls.mock.calls
      .filter(([name]) => name === 'getMyApprovalRequests')
      .map(([, payload]) => (payload as { status: string }).status);
    expect(statuses).toEqual(['pending', 'approved', 'rejected', 'cancelled']);
  });

  it('asks whether the viewer may decide their own request, and for whom they decide', () => {
    renderHook(() => useInboxReads(true, 'waiting'));
    const { fields } = lists.mock.calls[0]?.[1] as { fields: string[] };
    expect(fields).toEqual(expect.arrayContaining(['can_self_approve', 'decides_for']));
  });
});
