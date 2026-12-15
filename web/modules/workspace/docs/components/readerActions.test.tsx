// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { readDocBookmarks, toggleDocBookmark } from '../lib/knowledgeBridge';
import { useDocBookmark } from './readerActions';

describe('useDocBookmark', () => {
  beforeEach(() => {
    window.localStorage.clear();
    resetAccountSessionForTests();
    resetAccountCloudStorageForTests();
  });

  afterEach(() => {
    cleanup();
    resetAccountCloudStorageForTests();
    resetAccountSessionForTests();
  });

  it('follows the open doc and re-reads its saved state on every doc change', () => {
    toggleDocBookmark('docs/b');
    const { result, rerender } = renderHook(({ id }) => useDocBookmark(id), {
      initialProps: { id: 'docs/a' },
    });
    expect(result.current[0]).toBe(false);
    act(() => result.current[1]());
    expect(result.current[0]).toBe(true);

    rerender({ id: 'docs/b' });
    expect(result.current[0]).toBe(true);
    act(() => result.current[1]());
    expect(result.current[0]).toBe(false);
    expect(readDocBookmarks().has('docs/b')).toBe(false);

    rerender({ id: 'docs/a' });
    expect(result.current[0]).toBe(true);
  });

  it('does not reuse a value read before the doc changed', () => {
    const { result, rerender } = renderHook(({ id }) => useDocBookmark(id), {
      initialProps: { id: 'docs/a' },
    });
    rerender({ id: 'docs/b' });
    toggleDocBookmark('docs/a');
    rerender({ id: 'docs/a' });
    expect(result.current[0]).toBe(true);
  });
});
