/**
 * @vitest-environment happy-dom
 */
import { act, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useErpResilience } from './useErpResilience';

afterEach(() => vi.unstubAllGlobals());

describe('useErpResilience', () => {
  it.each([
    ['answers', new Response('{}'), true],
    ['is down', new Response('', { status: 503 }), false],
  ])('asks the server again when it %s', async (_, answer, reachable) => {
    const fetched = vi.fn().mockResolvedValue(answer);
    vi.stubGlobal('fetch', fetched);
    const { result } = renderHook(() => useErpResilience());
    let found: boolean | undefined;
    await act(async () => {
      found = await result.current.retryConnection();
    });
    expect(found).toBe(reachable);
    expect(fetched).toHaveBeenCalledOnce();
    expect(result.current).toMatchObject({ isOnline: reachable, checkingConnection: false });
  });
});
