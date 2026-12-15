// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { useTaskDraft } from './ProjectInspector';

describe('useTaskDraft', () => {
  it('keeps the draft while the same project stays open', () => {
    const { result, rerender } = renderHook(({ id }) => useTaskDraft(id), {
      initialProps: { id: 'p1' },
    });
    expect(result.current[0]).toEqual({ title: '', priority: 'medium' });
    act(() => result.current[1]((d) => ({ ...d, title: 'Write the brief' })));
    act(() => result.current[1]((d) => ({ ...d, priority: 'high' })));
    rerender({ id: 'p1' });
    expect(result.current[0]).toEqual({ title: 'Write the brief', priority: 'high' });
  });

  it('starts another project empty and does not leak the old draft into it', () => {
    const { result, rerender } = renderHook(({ id }) => useTaskDraft(id), {
      initialProps: { id: 'p1' },
    });
    act(() => result.current[1]((d) => ({ ...d, title: 'For p1' })));
    rerender({ id: 'p2' });
    expect(result.current[0]).toEqual({ title: '', priority: 'medium' });
    act(() => result.current[1]((d) => ({ ...d, priority: 'low' })));
    expect(result.current[0]).toEqual({ title: '', priority: 'low' });
  });
});
