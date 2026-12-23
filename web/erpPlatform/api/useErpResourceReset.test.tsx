// @vitest-environment happy-dom
import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { resetErpResourcesForTests, useErpResource } from './useErpResource';

beforeEach(() => resetErpResourcesForTests());

describe('resetErpResourcesForTests', () => {
  it('loads a read that later tests in the file reuse', async () => {
    const { result, unmount } = renderHook(() =>
      useErpResource('test:reset', () => Promise.resolve('ok')),
    );
    await waitFor(() => expect(result.current.data).toBe('ok'));
    unmount();
  });

  it('lets a later test see that read fail on its first load', async () => {
    const { result } = renderHook(() =>
      useErpResource('test:reset', () => Promise.reject(new Error('down'))),
    );
    expect(result.current.data).toBeUndefined();
    await waitFor(() => expect(result.current.error).toBe('down'));
    expect(result.current.updatedAt).toBeNull();
  });
});
