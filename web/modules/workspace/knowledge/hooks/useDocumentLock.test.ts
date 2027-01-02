// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { HELD_ELSEWHERE, LOCK_RENEW_MS, useDocumentLock } from './useDocumentLock';

type Answer = { readonly locked?: boolean; readonly locked_by?: string; readonly error?: string };
const call = vi.fn<(name: string, payload: { action: string }) => Promise<Answer>>();
const announce = vi.fn();

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (name: string, payload: { action: string }) => call(name, payload),
}));
vi.mock('@linearbits/sdk/ui', () => ({
  announce: (...args: unknown[]) => announce(...args) as unknown,
}));

const actions = () => call.mock.calls.map(([, payload]) => payload.action);
const settle = () => act(() => vi.advanceTimersByTimeAsync(0));
const type = () => act(() => void window.dispatchEvent(new Event('keydown')));

beforeEach(() => {
  vi.useFakeTimers();
  call.mockReset();
  announce.mockReset();
  call.mockResolvedValue({ locked: true, locked_by: 'me' });
});
afterEach(() => {
  vi.useRealTimers();
});

describe('useDocumentLock', () => {
  it('takes the lock, renews it while the editor is in use, and lets it go on close', async () => {
    const { result, unmount } = renderHook(() => useDocumentLock('d1', true));
    await settle();
    expect(result.current).toEqual({ locked: true, lockedBy: 'me' });
    expect(call).toHaveBeenLastCalledWith('documentLocking', {
      action: 'lock',
      document_id: 'd1',
      document_type: 'Document',
      ttl_minutes: 10,
    });

    type();
    await act(() => vi.advanceTimersByTimeAsync(LOCK_RENEW_MS));
    expect(actions()).toEqual(['lock', 'lock']);

    unmount();
    expect(actions()).toEqual(['lock', 'lock', 'unlock']);
    await act(() => vi.advanceTimersByTimeAsync(LOCK_RENEW_MS * 3));
    expect(actions()).toHaveLength(3);
  });

  it('lets an untouched editor’s lock lapse and takes it back on the next key', async () => {
    const { result } = renderHook(() => useDocumentLock('d1', true));
    await settle();
    await act(() => vi.advanceTimersByTimeAsync(LOCK_RENEW_MS * 3));
    expect(actions()).toEqual(['lock']);

    type();
    await settle();
    expect(actions()).toEqual(['lock', 'lock']);
    expect(result.current?.locked).toBe(true);
  });

  it('says so and stops showing the lock as held once someone else holds it', async () => {
    const { result } = renderHook(() => useDocumentLock('d1', true));
    await settle();
    call.mockResolvedValue({ locked: false, locked_by: 'u2', error: 'document_already_locked' });
    await act(() => vi.advanceTimersByTimeAsync(LOCK_RENEW_MS * 3));
    type();
    await settle();
    expect(result.current).toEqual({ locked: false, lockedBy: 'u2', conflict: HELD_ELSEWHERE });
    expect(announce).toHaveBeenCalledWith(HELD_ELSEWHERE, 'assertive');
  });

  it('reports a lock someone else already holds when the editor opens and does not unlock on unmount', async () => {
    call.mockResolvedValue({ locked: false, locked_by: 'u2', error: 'document_already_locked' });
    const { result, unmount } = renderHook(() => useDocumentLock('d1', true));
    await settle();
    expect(result.current).toEqual({ locked: false, lockedBy: 'u2', conflict: HELD_ELSEWHERE });
    expect(announce).not.toHaveBeenCalled();

    unmount();
    expect(actions()).toEqual(['lock']);
  });

  it('does not send unlock on unmount after losing the lock during renewal', async () => {
    const { unmount } = renderHook(() => useDocumentLock('d1', true));
    await settle();
    call.mockResolvedValue({ locked: false, locked_by: 'u2', error: 'document_already_locked' });
    await act(() => vi.advanceTimersByTimeAsync(LOCK_RENEW_MS * 3));
    type();
    await settle();
    unmount();
    expect(actions()).toEqual(['lock', 'lock']);
  });

  it('does not send unlock on unmount when initial lock request fails', async () => {
    call.mockRejectedValueOnce(new Error('network error'));
    const { unmount } = renderHook(() => useDocumentLock('d1', true));
    await settle();
    unmount();
    expect(actions()).toEqual(['lock']);
  });

  it('tries a failed renewal again at the next beat', async () => {
    renderHook(() => useDocumentLock('d1', true));
    await settle();
    call.mockRejectedValueOnce(new Error('offline'));
    type();
    await act(() => vi.advanceTimersByTimeAsync(LOCK_RENEW_MS));
    await act(() => vi.advanceTimersByTimeAsync(LOCK_RENEW_MS));
    expect(actions()).toEqual(['lock', 'lock', 'lock']);
  });

  it('clears stale lock state immediately when cleared, disabled, or switching to a pending article', async () => {
    const { result, rerender } = renderHook(
      ({ id, enabled }) => useDocumentLock(id, enabled),
      { initialProps: { id: 'd1', enabled: true } },
    );
    await settle();
    expect(result.current).toEqual({ locked: true, lockedBy: 'me' });

    // Switching to an article whose lock request is still pending returns null immediately.
    call.mockReturnValueOnce(new Promise(() => undefined));
    rerender({ id: 'd2', enabled: true });
    expect(result.current).toBeNull();

    // Re-enabling d1 acquires fresh lock; clearing id or disabling returns null immediately.
    call.mockResolvedValue({ locked: true, locked_by: 'me' });
    rerender({ id: 'd1', enabled: true });
    await settle();
    expect(result.current).toEqual({ locked: true, lockedBy: 'me' });

    rerender({ id: 'd1', enabled: false });
    expect(result.current).toBeNull();

    rerender({ id: '', enabled: true });
    expect(result.current).toBeNull();
  });
});
