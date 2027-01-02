// @vitest-environment happy-dom
import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ErpApiError } from './http';
import { connectErpWorkspace, resetErpSessionForTests } from './session';
import { invalidateErpResources, useErpResource } from './useErpResource';

describe('useErpResource keepPrevious', () => {
  const answers = new Map<string, (value: string | Error) => void>();
  const load = (key: string) => () =>
    new Promise<string>((resolve, reject) => {
      answers.set(key, (value) => (value instanceof Error ? reject(value) : resolve(value)));
    });
  const settle = (key: string, value: string | Error) => act(async () => answers.get(key)?.(value));
  const list = (first: string, group = 'Order') =>
    renderHook(
      ({ page, name }) => useErpResource(`keep:${page}`, load(page), { keepPrevious: name }),
      { initialProps: { page: first, name: group } },
    );

  it('keeps the last page, marked previous, until the next one arrives', async () => {
    const { result, rerender } = list('a1');
    expect(result.current.data).toBeUndefined();
    await settle('a1', 'page 1');
    const readAt = result.current.updatedAt;
    expect(result.current).toMatchObject({ data: 'page 1', loading: false });
    expect(result.current.previous).toBeUndefined();
    rerender({ page: 'a2', name: 'Order' });
    expect(result.current).toMatchObject({
      data: 'page 1',
      previous: true,
      loading: true,
      updatedAt: readAt,
    });
    rerender({ page: 'a3', name: 'Order' });
    expect(result.current).toMatchObject({ data: 'page 1', previous: true });
    await settle('a3', 'page 3');
    expect(result.current).toMatchObject({ data: 'page 3', loading: false });
    expect(result.current.previous).toBeUndefined();
  });

  it('never shows one list under the name of another', async () => {
    const { result, rerender } = list('b1');
    await settle('b1', 'orders');
    rerender({ page: 'b2', name: 'Invoice' });
    expect(result.current.data).toBeUndefined();
    expect(result.current.previous).toBeUndefined();
  });

  it('never shows one workspace the rows of another', async () => {
    connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'pad-1');
    const { result } = list('c1');
    await settle('c1', 'rows of c1');
    expect(result.current.data).toBe('rows of c1');
    act(() => connectErpWorkspace({ tenantId: 't1', companyId: 'c2' }, 'pad-1'));
    expect(result.current.data).toBeUndefined();
    expect(result.current.previous).toBeUndefined();
    resetErpSessionForTests();
  });

  it('drops the old rows when the next read is refused, also while it is tried again', async () => {
    const { result, rerender } = list('d1');
    await settle('d1', 'page 1');
    rerender({ page: 'd2', name: 'Order' });
    expect(result.current.data).toBe('page 1');
    await settle('d2', new ErpApiError('forbidden', 403));
    expect(result.current).toMatchObject({ data: undefined, errorStatus: 403 });
    act(() => result.current.reload());
    expect(result.current).toMatchObject({ data: undefined, loading: true });
    expect(result.current.previous).toBeUndefined();
  });
});

describe('useErpResource', () => {
  it('keeps the HTTP status of a refused read', async () => {
    const { result } = renderHook(() =>
      useErpResource('test:refused', () =>
        Promise.reject(new ErpApiError('forbidden', 403, 'forbidden')),
      ),
    );
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.error).toBe('forbidden');
    expect(result.current.errorStatus).toBe(403);
  });

  it('has no status for a failure that never reached the server', async () => {
    const { result } = renderHook(() =>
      useErpResource('test:offline', () => Promise.reject(new TypeError('Failed to fetch'))),
    );
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.error).toBe('Failed to fetch');
    expect(result.current.errorStatus).toBeNull();
  });

  it('clears the status once a read succeeds', async () => {
    let fail = true;
    const { result } = renderHook(() =>
      useErpResource('test:recovers', () =>
        fail ? Promise.reject(new ErpApiError('down', 503)) : Promise.resolve('ok'),
      ),
    );
    await waitFor(() => expect(result.current.errorStatus).toBe(503));
    fail = false;
    result.current.reload();
    await waitFor(() => expect(result.current.data).toBe('ok'));
    expect(result.current.error).toBeNull();
    expect(result.current.errorStatus).toBeNull();
  });

  it('keeps the time of the last good read through a failed reload', async () => {
    let fail = false;
    const { result } = renderHook(() =>
      useErpResource('test:updated-at', () =>
        fail ? Promise.reject(new ErpApiError('down', 503)) : Promise.resolve('ok'),
      ),
    );
    expect(result.current.updatedAt).toBeNull();
    await waitFor(() => expect(result.current.data).toBe('ok'));
    const readAt = result.current.updatedAt;
    expect(typeof readAt).toBe('number');
    fail = true;
    result.current.reload();
    await waitFor(() => expect(result.current.errorStatus).toBe(503));
    expect(result.current.updatedAt).toBe(readAt);
    expect(result.current.data).toBe('ok');
  });

  it.each([401, 403, 404, 410])(
    'forgets inaccessible records on %i, including across retries and remounts',
    async (status) => {
      const load = vi
        .fn<() => Promise<string>>()
        .mockResolvedValueOnce('old')
        .mockRejectedValueOnce(new ErpApiError('cannot read', status))
        .mockRejectedValueOnce(new ErpApiError('temporarily unavailable', 503))
        .mockResolvedValueOnce('new');
      const read = () => useErpResource('test:removed:' + status, load);
      const first = renderHook(read);
      await waitFor(() => expect(first.result.current.data).toBe('old'));
      act(() => first.result.current.reload());
      await waitFor(() => expect(first.result.current.errorStatus).toBe(status));
      expect(first.result.current.data).toBeUndefined();
      expect(first.result.current.updatedAt).toBeNull();
      first.unmount();

      const next = renderHook(read);
      expect(next.result.current.data).toBeUndefined();
      act(() => next.result.current.reload());
      expect(next.result.current.data).toBeUndefined();
      await waitFor(() => expect(next.result.current.errorStatus).toBe(503));
      expect(next.result.current.data).toBeUndefined();
      expect(next.result.current.updatedAt).toBeNull();
      act(() => next.result.current.reload());
      await waitFor(() => expect(next.result.current.data).toBe('new'));
      next.unmount();
    },
  );

  it('keeps the last failure through reloads in flight until a read succeeds', async () => {
    let step: 'fail' | 'wait' = 'fail';
    let settle: (value: string) => void = () => undefined;
    const seen: (string | null | undefined)[] = [];
    const { result } = renderHook(() => {
      const read = useErpResource('test:last-error', () =>
        step === 'fail'
          ? Promise.reject(new ErpApiError('down', 503))
          : new Promise<string>((resolve) => {
              settle = resolve;
            }),
      );
      seen.push(read.lastError);
      return read;
    });
    expect(result.current.lastError).toBeNull();
    await waitFor(() => expect(result.current.error).toBe('down'));
    const firstFailure = seen.length - 1;
    act(() => result.current.reload());
    await waitFor(() => expect(result.current.error).toBe('down'));
    step = 'wait';
    act(() => result.current.reload());
    expect(result.current.loading).toBe(true);
    expect(result.current.error).toBeNull();
    expect(result.current.lastError).toBe('down');
    expect(seen.slice(firstFailure).every((error) => error === 'down')).toBe(true);
    act(() => settle('ok'));
    await waitFor(() => expect(result.current.data).toBe('ok'));
    expect(result.current.lastError).toBeNull();
  });

  it('keeps a refused read’s status through a reload in flight', async () => {
    let refuse = true;
    let settle: (value: string) => void = () => undefined;
    const { result } = renderHook(() =>
      useErpResource('test:last-error-status', () =>
        refuse
          ? Promise.reject(new ErpApiError('forbidden', 403, 'forbidden'))
          : new Promise<string>((resolve) => {
              settle = resolve;
            }),
      ),
    );
    expect(result.current.lastErrorStatus).toBeNull();
    await waitFor(() => expect(result.current.errorStatus).toBe(403));
    expect(result.current.lastErrorStatus).toBe(403);
    refuse = false;
    act(() => result.current.reload());
    expect(result.current.loading).toBe(true);
    expect(result.current.errorStatus).toBeNull();
    expect(result.current.lastErrorStatus).toBe(403);
    act(() => settle('ok'));
    await waitFor(() => expect(result.current.data).toBe('ok'));
    expect(result.current.lastErrorStatus).toBeNull();
  });

  it('has no last failure before a read fails', async () => {
    const { result } = renderHook(() =>
      useErpResource('test:no-last-error', () => Promise.resolve('ok')),
    );
    await waitFor(() => expect(result.current.data).toBe('ok'));
    expect(result.current.lastError).toBeNull();
    const skipped = renderHook(() => useErpResource(null, () => Promise.resolve('never')));
    expect(skipped.result.current.lastError).toBeNull();
  });

  it('restarts a read that was aborted when its last screen unmounted', async () => {
    let calls = 0;
    const load = (signal: AbortSignal) =>
      new Promise<string>((resolve, reject) => {
        calls += 1;
        if (calls === 1) {
          signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
          return;
        }
        resolve('loaded');
      });
    const first = renderHook(() => useErpResource('remount-after-abort', load));
    expect(first.result.current.loading).toBe(true);
    first.unmount();
    const second = renderHook(() => useErpResource('remount-after-abort', load));
    await waitFor(() => expect(second.result.current.data).toBe('loaded'));
    expect(second.result.current.loading).toBe(false);
    expect(calls).toBe(2);
  });

  it('replaces a pending read immediately when a write invalidates it', async () => {
    const requests: { signal: AbortSignal; respond: (value: string) => void }[] = [];
    const load = vi.fn(
      (signal: AbortSignal) =>
        new Promise<string>((respond) => {
          requests.push({ signal, respond });
        }),
    );
    const { result } = renderHook(() => useErpResource('catalog:after-write', load));
    expect(requests).toHaveLength(1);

    await act(async () => invalidateErpResources('catalog:after-write'));

    expect(requests[0]?.signal.aborted).toBe(true);
    expect(requests).toHaveLength(2);
    await act(async () => requests[1]?.respond('latest'));
    await act(async () => requests[0]?.respond('obsolete'));
    expect(result.current.data).toBe('latest');
  });

  it('surfaces synchronous loader errors and allows the screen to retry', async () => {
    const load = vi
      .fn(async () => 'recovered')
      .mockImplementationOnce(() => {
        throw new TypeError('Invalid request parameters');
      });
    const { result } = renderHook(() => useErpResource('test:sync-throw', load));

    await waitFor(() => expect(result.current.error).toBe('Invalid request parameters'));
    await act(async () => result.current.reload());
    expect(result.current.data).toBe('recovered');
  });

  it('evicts unwatched failed searches even when all recent requests fail', async () => {
    const load = vi.fn(async () => {
      throw new Error('Offline');
    });
    const { result, rerender } = renderHook(({ page }) => useErpResource(`offline:${page}`, load), {
      initialProps: { page: 0 },
    });
    await waitFor(() => expect(result.current.error).toBe('Offline'));
    for (let page = 1; page <= 405; page += 1) {
      await act(async () => rerender({ page }));
    }

    await act(async () => rerender({ page: 0 }));

    expect(load).toHaveBeenCalledTimes(407);
  });

  it('does not invoke load when enabled is false and loads once enabled becomes true', async () => {
    const load = vi.fn(async () => 'loaded-data');
    const { result, rerender } = renderHook(
      ({ enabled }) => useErpResource('test:enabled-flag', load, { enabled }),
      { initialProps: { enabled: false } },
    );

    await act(async () => {});
    expect(load).not.toHaveBeenCalled();
    expect(result.current.data).toBeUndefined();

    rerender({ enabled: true });
    await waitFor(() => expect(result.current.data).toBe('loaded-data'));
    expect(load).toHaveBeenCalledTimes(1);
  });
});
