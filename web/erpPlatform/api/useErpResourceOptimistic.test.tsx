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

  it('revalidates instead of restoring a stale snapshot when a newer write won', async () => {
    let loadCount = 0;
    const load = vi.fn(async () => {
      loadCount += 1;
      return loadCount === 1 ? ['alpha'] : ['server-latest'];
    });
    const { result } = renderHook(() => useErpResource('items:race', load));
    await waitFor(() => expect(result.current.data).toEqual(['alpha']));

    let rejectFirst!: (err: Error) => void;
    let resolveSecond!: () => void;
    let first!: Promise<void>;
    let second!: Promise<void>;
    act(() => {
      first = result.current.mutateOptimistic(
        ['first'],
        () =>
          new Promise<void>((_res, rej) => {
            rejectFirst = rej;
          }),
      );
      second = result.current.mutateOptimistic(
        ['second'],
        () =>
          new Promise<void>((res) => {
            resolveSecond = res;
          }),
      );
    });
    expect(result.current.data).toEqual(['second']);

    await act(async () => {
      rejectFirst(new Error('first failed'));
      await expect(first).rejects.toThrow('first failed');
    });
    expect(result.current.data).not.toEqual(['alpha']);
    await waitFor(() => expect(load).toHaveBeenCalledTimes(2));

    await act(async () => {
      resolveSecond();
      await second;
    });
    await waitFor(() => expect(result.current.data).toEqual(['server-latest']));
  });

  it('restarts the read instead of sticking at loading: true when rollback restores a loading snapshot', async () => {
    let calls = 0;
    let resolveFirst!: (val: string) => void;
    const load = vi.fn(() => {
      calls += 1;
      if (calls === 1) {
        return new Promise<string>((res) => {
          resolveFirst = res;
        });
      }
      return Promise.resolve('recovered');
    });
    const { result } = renderHook(() => useErpResource('items:loading-rb', load));
    expect(result.current.loading).toBe(true);

    await act(async () => {
      await expect(
        result.current.mutateOptimistic('optimistic', async () => {
          throw new Error('boom');
        }),
      ).rejects.toThrow('boom');
    });
    resolveFirst('stale');
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.data).toBe('recovered');
    expect(load).toHaveBeenCalledTimes(2);
  });
});
