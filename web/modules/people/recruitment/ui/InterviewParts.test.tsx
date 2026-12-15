// @vitest-environment happy-dom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useCopyGuestLink } from './InterviewParts';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('useCopyGuestLink', () => {
  it('stops reading as copied once the link is rotated', async () => {
    const writeText = vi.fn(() => Promise.resolve());
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } });
    const { result, rerender } = renderHook(({ token }) => useCopyGuestLink(token), {
      initialProps: { token: 'old' },
    });

    act(() => result.current.copy());
    await waitFor(() => expect(result.current.copied).toBe(true));
    expect(writeText).toHaveBeenCalledWith(expect.stringMatching(/\/erp\/interview\/old$/));

    rerender({ token: 'new' });
    expect(result.current.copied).toBe(false);
  });
});
