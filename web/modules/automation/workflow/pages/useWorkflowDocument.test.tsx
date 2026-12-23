// @vitest-environment happy-dom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { WorkflowDocument } from '../lib/workflowApi';

const mocks = vi.hoisted(() => ({ getWorkflow: vi.fn(), loadCss: vi.fn() }));

vi.mock('../lib/workflowApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/workflowApi')>()),
  getWorkflow: mocks.getWorkflow,
}));
vi.mock('@/styles/ensureWorkspaceCss', () => ({ ensureReactFlowCssLoaded: mocks.loadCss }));

import { useWorkflowDocument } from './useWorkflowDocument';

const DOC: WorkflowDocument = {
  id: 'w1',
  name: 'Invoice reminders',
  enabled: false,
  updatedAt: '2026-11-30T09:00:00.000000Z',
  canChange: true,
  issues: [],
  nodes: [],
  edges: [],
};

/** Lets a read finish and the hook show it. */
const settle = () => act(() => new Promise<void>((done) => setTimeout(done, 5)));

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

beforeEach(() => {
  mocks.getWorkflow.mockReset();
  mocks.loadCss.mockReset().mockResolvedValue(undefined);
});
afterEach(cleanup);

describe('workflow designer reads', () => {
  it('reads a workflow again on return, instead of showing the copy from before a save', async () => {
    mocks.getWorkflow.mockResolvedValueOnce(DOC).mockResolvedValueOnce({ ...DOC, name: 'Renamed' });
    const first = renderHook(() => useWorkflowDocument('w1', 1));
    await settle();
    first.unmount();
    await settle();
    const second = renderHook(() => useWorkflowDocument('w1', 1));
    expect(second.result.current.load.status).toBe('loading');
    await settle();
    expect(second.result.current.load).toMatchObject({ status: 'ready', doc: { name: 'Renamed' } });
  });

  it('does not open the previous workflow when its stylesheet finishes after navigation', async () => {
    const css = deferred<void>();
    const next = deferred<WorkflowDocument>();
    mocks.loadCss.mockReturnValue(css.promise);
    mocks.getWorkflow.mockResolvedValueOnce(DOC).mockReturnValueOnce(next.promise);
    const { result, rerender } = renderHook(({ id }) => useWorkflowDocument(id, 1), {
      initialProps: { id: 'w1' },
    });
    const firstSignal = mocks.getWorkflow.mock.calls[0]?.[1] as AbortSignal;
    rerender({ id: 'w2' });
    expect(firstSignal.aborted).toBe(true);
    await act(async () => css.resolve());
    await settle();
    expect(result.current.load.status).toBe('loading');
    await act(async () => next.resolve({ ...DOC, id: 'w2', name: 'Purchase reminders' }));
    await settle();
    expect(result.current.load).toEqual({
      status: 'ready',
      doc: { ...DOC, id: 'w2', name: 'Purchase reminders' },
    });
  });

  it('hides an open document as soon as the workspace changes and reads it fresh', async () => {
    const next = deferred<WorkflowDocument>();
    mocks.getWorkflow.mockResolvedValueOnce(DOC).mockReturnValueOnce(next.promise);
    const { result, rerender } = renderHook(({ epoch }) => useWorkflowDocument('w1', epoch), {
      initialProps: { epoch: 1 },
    });
    await waitFor(() => expect(result.current.load.status).toBe('ready'));
    rerender({ epoch: 2 });
    expect(result.current.load.status).toBe('loading');
    expect(mocks.getWorkflow).toHaveBeenCalledTimes(2);
    await act(async () => next.resolve({ ...DOC, name: 'Other workspace workflow' }));
    await settle();
    expect(result.current.load).toEqual({
      status: 'ready',
      doc: { ...DOC, name: 'Other workspace workflow' },
    });
    rerender({ epoch: 0 });
    expect(result.current.load.status).toBe('loading');
    expect(mocks.getWorkflow).toHaveBeenCalledTimes(2);
  });

  it('discards a pending response when the viewer retries the read', async () => {
    const first = deferred<WorkflowDocument>();
    const retry = deferred<WorkflowDocument>();
    mocks.getWorkflow.mockReturnValueOnce(first.promise).mockReturnValueOnce(retry.promise);
    const { result } = renderHook(() => useWorkflowDocument('w1', 1));
    const firstSignal = mocks.getWorkflow.mock.calls[0]?.[1] as AbortSignal;
    act(() => result.current.reload());
    expect(firstSignal.aborted).toBe(true);
    await act(async () => retry.resolve({ ...DOC, name: 'Fresh version' }));
    await act(async () => first.resolve(DOC));
    await settle();
    expect(result.current.load).toEqual({
      status: 'ready',
      doc: { ...DOC, name: 'Fresh version' },
    });
  });
});
