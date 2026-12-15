// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import {
  isVersionConflict,
  listWorkflowRevisions,
  listWorkflows,
  rejectedIssues,
  restoreWorkflowRevision,
  saveWorkflow,
  setWorkflowEnabled,
} from './workflowApi';

type Call = { path: string; init: RequestInit };

function installFetch(answer: (path: string, init: RequestInit) => Response) {
  const calls: Call[] = [];
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const url = new URL(String(input), 'http://api.test');
    const call = { path: `${url.pathname}${url.search}`, init: init ?? {} };
    calls.push(call);
    return answer(call.path, call.init);
  });
  return calls;
}

beforeEach(() => {
  window.localStorage.clear();
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't 1' }, 'pad-user');
});

afterEach(() => {
  vi.restoreAllMocks();
  resetErpSessionForTests();
});

describe('workflow API', () => {
  it('lists automations from the tenant document list, newest first', async () => {
    const calls = installFetch(() =>
      Response.json({
        data: {
          documents: [
            {
              id: 'a',
              name: 'Old',
              enabled: true,
              updatedAt: '2026-01-01T00:00:00Z',
              trigger: 'manual',
            },
            {
              id: 'b',
              name: 'New',
              enabled: false,
              updatedAt: '2026-02-01T00:00:00Z',
              lastRun: { status: 'failed' },
              canChange: true,
              canShare: false,
            },
          ],
          meta: { total: 2 },
        },
      }),
    );
    const rows = await listWorkflows();
    expect(calls[0]?.path).toBe('/api/v1/workflow/tenants/t%201/canvas/documents?kind=workflow');
    expect(rows.map((r) => [r.id, r.enabled, r.lastRunStatus, r.canChange, r.canShare])).toEqual([
      ['b', false, 'failed', true, false],
      ['a', true, undefined, true, true],
    ]);
  });

  it('reads a revision by its number and change summary', async () => {
    installFetch(() =>
      Response.json({
        data: {
          revisions: [
            {
              id: 'abcdef1234',
              revisionNumber: 7,
              status: 'published',
              changeSummary: 'Added the approval step',
              createdAt: '2026-11-30T10:00:00Z',
            },
          ],
        },
      }),
    );
    expect(await listWorkflowRevisions('w1')).toEqual([
      {
        id: 'abcdef1234',
        version: '7',
        status: 'published',
        summary: 'Added the approval step',
        createdAt: '2026-11-30T10:00:00Z',
      },
    ]);
  });

  it('saves with the version it is based on and reads a conflict as one', async () => {
    const calls = installFetch((_path, init) =>
      init.method === 'PUT'
        ? Response.json(
            { error: { message: 'workflow was updated by another session', code: 'CONFLICT' } },
            { status: 409 },
          )
        : Response.json({
            data: {
              enabled: true,
              updatedAt: 'v2',
              issues: [{ severity: 'warning', message: 'No one has role x', nodeId: 'n1' }],
            },
          }),
    );
    const change = { name: 'Flow', version: 'v1', nodes: [], edges: [], view: { annotations: [] } };
    const err = await saveWorkflow('w1', change).catch((e: unknown) => e);
    expect(isVersionConflict(err)).toBe(true);
    expect(calls[0]?.path).toBe('/api/v1/workflow/tenants/t%201/workflows/w1');
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual(change);

    const toggled = await setWorkflowEnabled('w1', true, 'v1');
    expect(JSON.parse(String(calls[1]?.init.body))).toEqual({ enabled: true, version: 'v1' });
    expect(calls[1]?.path).toBe('/api/v1/workflow/tenants/t%201/workflows/w1/enabled');
    expect(toggled).toEqual({
      enabled: true,
      updatedAt: 'v2',
      issues: [{ severity: 'warning', message: 'No one has role x', nodeId: 'n1' }],
    });
  });

  // The server refuses a restore that does not name the draft it replaces.
  it('restores a revision against the version of the draft it replaces', async () => {
    const calls = installFetch(() => Response.json({ data: { id: 'w1' } }));
    await restoreWorkflowRevision('w1', 'rev 7', '2026-12-01T10:00:00Z');
    expect(calls[0]?.path).toBe(
      '/api/v1/workflow/tenants/t%201/workflows/w1/revisions/rev%207/restore-draft',
    );
    expect(calls[0]?.init.method).toBe('POST');
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual({ version: '2026-12-01T10:00:00Z' });
  });

  // A 422 names the steps it refused; a schedule error names only its field.
  it('reads the issues of a refused save, the schedule ones on the trigger', async () => {
    installFetch(() =>
      Response.json(
        {
          error: {
            code: 'validation_failed',
            message: 'invalid schedule "every day"',
            details: {
              issues: [
                { field: 'scheduleExpression', severity: 'error', message: 'invalid schedule' },
                { nodeId: 'n2', severity: 'error', message: 'Loop' },
              ],
            },
          },
        },
        { status: 422 },
      ),
    );
    const err = await saveWorkflow('w1', { name: 'F', version: 'v1', nodes: [], edges: [] }).catch(
      (e: unknown) => e,
    );
    expect(rejectedIssues(err, 'trigger_1')).toEqual([
      { severity: 'error', message: 'invalid schedule', nodeId: 'trigger_1' },
      { severity: 'error', message: 'Loop', nodeId: 'n2' },
    ]);
    expect(rejectedIssues(new Error('Offline'))).toBeNull();
  });
});
