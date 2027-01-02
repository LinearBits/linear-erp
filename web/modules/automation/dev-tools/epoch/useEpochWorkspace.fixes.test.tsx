// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import type { ChangeEvent } from 'react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { epochKey } from './sidebar-tools';
import { useEpochWorkspace } from './useEpochWorkspace';

describe('useEpochWorkspace cloud hydration sync', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });
  afterEach(() => {
    cleanup();
    window.localStorage.clear();
  });

  it('does not write default prefs to empty localStorage on mount and updates on storage events', () => {
    const { result } = renderHook(() => useEpochWorkspace());
    expect(window.localStorage.getItem(epochKey('epoc-prefs'))).toBeNull();

    act(() => {
      const next = JSON.stringify({ unit: 'milliseconds', zone: 'Asia/Tokyo', language: 'Python' });
      window.localStorage.setItem(epochKey('epoc-prefs'), next);
      window.dispatchEvent(
        new StorageEvent('storage', {
          key: epochKey('epoc-prefs'),
          newValue: next,
          storageArea: window.localStorage,
        }),
      );
    });
    expect(result.current.unit).toBe('milliseconds');
    expect(result.current.zone).toBe('Asia/Tokyo');
    expect(result.current.language).toBe('Python');

    act(() => {
      result.current.changeUnit({ target: { value: 'seconds' } } as ChangeEvent<HTMLSelectElement>);
    });
    expect(JSON.parse(window.localStorage.getItem(epochKey('epoc-prefs')) ?? '{}')).toMatchObject({
      unit: 'seconds',
      zone: 'Asia/Tokyo',
    });
  });
});
