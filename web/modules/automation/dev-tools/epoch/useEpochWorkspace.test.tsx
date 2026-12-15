// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import type { ChangeEvent } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { useEpochWorkspace } from './useEpochWorkspace';

describe('useEpochWorkspace', () => {
  const originalTz = process.env.TZ;
  afterEach(() => {
    cleanup();
    if (originalTz === undefined) delete process.env.TZ;
    else process.env.TZ = originalTz;
  });

  it('refuses a quick jump past the last moment a Date can hold', () => {
    process.env.TZ = 'UTC';
    const { result } = renderHook(() => useEpochWorkspace());
    act(() => {
      result.current.changeEpoch({
        target: { value: '8640000000000' },
      } as ChangeEvent<HTMLInputElement>);
    });
    act(() => result.current.shiftMoment(86_400_000));
    expect(result.current.moment).toBe(8.64e15);
    expect(result.current.iso).toBe('+275760-09-13T00:00:00.000Z');
  });
});
