// @vitest-environment happy-dom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { resetErpResourcesForTests, useErpResource } from './useErpResource';

beforeEach(() => {
  resetErpResourcesForTests();
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't1', companyId: 'c1', name: 'Test Co' } as never);
});

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  resetErpSessionForTests();
});

describe('useErpResource optimistic updates', () => {
  it('applies optimistic data immediately and rolls back when commit rejects', async () => {
    const load = vi.fn(async () => ['alpha']);
    const { result } = renderHook(() => useErpResource('items:opt', load));
    await waitFor(() => expect(result.current.data).toEqual(['alpha']));

    let rejectCommit!: (err: Error) => void;
    const commit = () =>
      new Promise<void>((_res, rej) => {
        rejectCommit = rej;
      });

    let promise!: Promise<void>;
    act(() => {
      promise = result.current.mutateOptimistic((prev) => [...(prev ?? []), 'beta'], commit);
    });
    expect(result.current.data).toEqual(['alpha', 'beta']);

    await act(async () => {
      rejectCommit(new Error('server rejected'));
      await expect(promise).rejects.toThrow('server rejected');
    });
    expect(result.current.data).toEqual(['alpha']);
  });

  it('revalidates after commit succeeds', async () => {
    let calls = 0;
    const load = vi.fn(async () => {
      calls += 1;
      return calls === 1 ? 'v1' : 'v2';
    });
    const { result } = renderHook(() => useErpResource('items:ok', load));
    await waitFor(() => expect(result.current.data).toBe('v1'));

    await act(async () => {
      await result.current.mutateOptimistic('optimistic', async () => undefined);
    });
    await waitFor(() => expect(result.current.data).toBe('v2'));
    expect(load).toHaveBeenCalledTimes(2);
  });
});
