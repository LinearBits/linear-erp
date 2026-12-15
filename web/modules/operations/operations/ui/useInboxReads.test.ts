// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

const calls = vi.fn((..._args: unknown[]) => Promise.resolve({ items: [] }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    if (key) void load(new AbortController().signal);
    return { data: undefined };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => calls(...args),
  listEntities: vi.fn(() => Promise.resolve({ items: [], total: 0 })),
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
});
