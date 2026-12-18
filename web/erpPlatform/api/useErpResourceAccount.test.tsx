/**
 * @vitest-environment happy-dom
 */
import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  resetSessionSignalForTests,
  subscribeSessionUnauthorized,
} from '@/lib/session/sessionSignal';
import { publishAccountSession, resetAccountSessionForTests } from '@/lib/session/accountSession';
import { sendJson } from './http';
import { connectErpWorkspace, currentSelection, resetErpSessionForTests } from './session';
import { useErpResource } from './useErpResource';

describe('erpPlatform account isolation & 401 session propagation', () => {
  beforeEach(() => {
    resetAccountSessionForTests();
    resetErpSessionForTests();
    resetSessionSignalForTests();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    resetAccountSessionForTests();
    resetErpSessionForTests();
    resetSessionSignalForTests();
  });

  it('publishes session-unauthorized when sendJson receives HTTP 401', async () => {
    const seen: string[] = [];
    const unsub = subscribeSessionUnauthorized((path) => seen.push(path));
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(JSON.stringify({ message: 'expired' }), { status: 401 })),
    );

    await expect(sendJson('/api/erp/workspaces')).rejects.toMatchObject({ status: 401 });
    unsub();
    expect(seen).toEqual(['/api/erp/workspaces']);
  });

  it('purges unscoped resources and aborts inflight reads when account session changes', async () => {
    act(() => publishAccountSession({ id: 'acct-a', anonymous: false }));

    const abortedSignals: AbortSignal[] = [];
    const loader = vi.fn(async (signal: AbortSignal) => {
      abortedSignals.push(signal);
      if (abortedSignals.length === 1) return 'data-for-acct-a';
      return 'data-for-acct-b';
    });

    const { result, unmount } = renderHook(() =>
      useErpResource('platform:users', loader, { unscoped: true }),
    );
    await waitFor(() => expect(result.current.data).toBe('data-for-acct-a'));

    act(() => publishAccountSession({ id: 'acct-b', anonymous: false }));
    await waitFor(() => expect(result.current.data).toBe('data-for-acct-b'));
    expect(loader).toHaveBeenCalledTimes(2);

    // Unmount aborts any still-pending inflight read instead of leaking it.
    let pendingSignal: AbortSignal | undefined;
    const pendingLoader = vi.fn(
      (signal: AbortSignal) =>
        new Promise<string>(() => {
          pendingSignal = signal;
        }),
    );
    const pendingHook = renderHook(() =>
      useErpResource('platform:slow', pendingLoader, { unscoped: true }),
    );
    await waitFor(() => expect(pendingSignal).toBeDefined());
    pendingHook.unmount();
    expect(pendingSignal?.aborted).toBe(true);
    unmount();
  });

  it('continues observing account changes when another resource unmounts', async () => {
    act(() => publishAccountSession({ id: 'acct-a', anonymous: false }));
    const loader = vi.fn().mockResolvedValueOnce('account A').mockResolvedValueOnce('account B');
    const first = renderHook(() =>
      useErpResource('platform:first', async () => 'first', {
        unscoped: true,
      }),
    );
    const remaining = renderHook(() =>
      useErpResource('platform:remaining', loader, {
        unscoped: true,
      }),
    );
    await waitFor(() => expect(remaining.result.current.data).toBe('account A'));
    first.unmount();

    act(() => publishAccountSession({ id: 'acct-b', anonymous: false }));

    await waitFor(() => expect(remaining.result.current.data).toBe('account B'));
  });

  it('loads the selected company immediately without relying on a parent render', async () => {
    act(() => {
      publishAccountSession({ id: 'acct-a', anonymous: false });
      connectErpWorkspace({ tenantId: 'tenant', companyId: 'company-a' }, 'acct-a');
    });
    const loader = vi.fn(async () => currentSelection()?.companyId);
    const { result } = renderHook(() => useErpResource('orders:open', loader));
    await waitFor(() => expect(result.current.data).toBe('company-a'));

    act(() => connectErpWorkspace({ tenantId: 'tenant', companyId: 'company-b' }, 'acct-a'));

    await waitFor(() => expect(result.current.data).toBe('company-b'));
    expect(loader).toHaveBeenCalledTimes(2);
  });
});
