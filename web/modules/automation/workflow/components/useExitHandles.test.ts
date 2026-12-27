// @vitest-environment happy-dom
import { cleanup, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const measured = vi.hoisted(() => vi.fn());
vi.mock('@xyflow/react', () => ({ useUpdateNodeInternals: () => measured }));

import { useExitHandles } from './useExitHandles';

afterEach(cleanup);

describe('the exits of a step', () => {
  it('leaves the first measure to the canvas, which then shows every step', () => {
    const step = renderHook(({ exits }) => useExitHandles('ask', exits), {
      initialProps: { exits: 'true|false' },
    });
    step.rerender({ exits: 'true|false' });
    expect(measured).not.toHaveBeenCalled();
    step.rerender({ exits: 'low|high|other' });
    expect(measured).toHaveBeenCalledExactlyOnceWith('ask');
  });
});
