/**
 * @vitest-environment happy-dom
 */
import { renderHook, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';

vi.mock('@erp-platform/api/session', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/session')>()),
  currentSelection: () => ({ tenantId: 't1', companyId: 'c1' }),
}));
vi.mock('@linearbits/shared/api/request', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiUrl: (path: string) => `https://api.example.test${path}`,
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  erpRequest: vi.fn(),
}));

import { erpRequest } from '@erp-platform/api/client';
import * as erpResource from '@erp-platform/api/useErpResource';
import {
  AUTOMATION_LOGIC_KEY,
  fetchDependencies,
  useAutomationChangeSync,
} from './automationSync';

afterEach(() => vi.unstubAllGlobals());

it('keeps the record types a rule is checked for', async () => {
  vi.mocked(erpRequest).mockResolvedValue({
    data: {
      kind: 'rule',
      id: 'sales.credit_check',
      module: 'sales',
      entities: ['Customer', 'SalesOrder', null],
      workflows: [{ workflowId: 'w1', name: 'Hold orders', enabled: true, nodeIds: ['n1'] }],
    },
  });
  const impact = await fetchDependencies('rule', 'sales.credit_check');
  expect(impact.entities).toEqual(['Customer', 'SalesOrder']);
  expect(impact.workflows.map((w) => [w.name, w.nodeIds])).toEqual([['Hold orders', ['n1']]]);
  expect(erpRequest).toHaveBeenCalledWith(
    '/api/v1/workflow/tenants/t1/dependencies',
    expect.objectContaining({ query: { kind: 'rule', id: 'sales.credit_check' } }),
  );
});

it('listens on the API address and passes a change on', async () => {
  const invalidateSpy = vi.spyOn(erpResource, 'invalidateErpResources');
  const fetched = vi
    .fn()
    .mockResolvedValue(
      new Response(
        ': connected\n\nevent: change\ndata: {"kind":"workflow","id":"w1"}\n\nevent: change\ndata: {"kind":"decision_table","id":"dt1"}\n\n',
      ),
    );
  vi.stubGlobal('fetch', fetched);
  const onEvent = vi.fn();
  const { unmount } = renderHook(() => useAutomationChangeSync(onEvent));
  await waitFor(() => expect(onEvent).toHaveBeenCalledWith({ kind: 'workflow', id: 'w1' }));
  await waitFor(() => expect(onEvent).toHaveBeenCalledWith({ kind: 'decision_table', id: 'dt1' }));
  expect(invalidateSpy).toHaveBeenCalledTimes(2);
  const invalidated = invalidateSpy.mock.calls.flat();
  expect(invalidated).toContain('workflow:documents');
  expect(invalidated).toContain(AUTOMATION_LOGIC_KEY);
  expect(fetched.mock.calls[0]?.[0]).toBe(
    'https://api.example.test/api/v1/workflow/tenants/t1/events/stream',
  );
  invalidateSpy.mockRestore();
  unmount();
});

const stream = (body = ': connected\n\n') => new Response(body);

it('reads everything again after a break in the stream', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const fetched = vi
    .fn()
    .mockResolvedValueOnce(stream())
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce(stream())
    .mockReturnValue(new Promise(() => {}));
  vi.stubGlobal('fetch', fetched);
  const onEvent = vi.fn();
  const { unmount } = renderHook(() => useAutomationChangeSync(onEvent));
  await waitFor(() => expect(fetched).toHaveBeenCalledTimes(1));
  expect(onEvent).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(1000);
  expect(fetched).toHaveBeenCalledTimes(2);
  expect(onEvent).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(2000);
  expect(fetched).toHaveBeenCalledTimes(3);
  await waitFor(() => expect(onEvent.mock.calls).toEqual([[{ kind: 'module' }]]));
  // It worked again, so the next try does not wait longer than the first.
  await vi.advanceTimersByTimeAsync(1000);
  expect(fetched).toHaveBeenCalledTimes(4);
  unmount();
  vi.useRealTimers();
});

it('stops asking when this person may not listen', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const fetched = vi.fn().mockResolvedValue(new Response('', { status: 403 }));
  vi.stubGlobal('fetch', fetched);
  const { unmount } = renderHook(() => useAutomationChangeSync());
  await waitFor(() => expect(fetched).toHaveBeenCalledTimes(1));
  await vi.advanceTimersByTimeAsync(120_000);
  expect(fetched).toHaveBeenCalledTimes(1);
  unmount();
  vi.useRealTimers();
});
