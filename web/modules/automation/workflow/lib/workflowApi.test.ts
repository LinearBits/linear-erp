// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import {
  createWorkflow,
  decideWorkflowRevision,
  errorMessage,
  isVersionConflict,
  parseWorkflowDocument,
  sameVersion,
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

describe('the version of a workflow', () => {
  it('is the same moment, in whichever time zone the server tells it', () => {
    const saved = '2026-12-27T09:00:00.123456Z';
    expect(sameVersion(saved, saved)).toBe(true);
    expect(sameVersion(saved, '2026-12-27T11:00:00.123456+02:00')).toBe(true);
    expect(sameVersion(saved, '2026-12-27T09:00:00.456Z')).toBe(false);
    expect(sameVersion('', '')).toBe(true);
    expect(sameVersion(saved, '')).toBe(false);
  });
});

describe('a stored workflow', () => {
  it('is off, without changes and free to edit unless the server says otherwise', () => {
    const plain = parseWorkflowDocument({ id: 'w', name: 'Thanks', status: 'published' });
    expect(plain).toMatchObject({
      enabled: false,
      hasUnpublishedChanges: false,
      canChange: true,
      draftStatus: 'published',
      publishedRevisionNumber: 0,
    });
    expect(plain).not.toHaveProperty('view');
    const told = parseWorkflowDocument({
      id: 'w',
      enabled: true,
      hasUnpublishedChanges: true,
      canChange: false,
      view: { x: 1 },
      issues: [{ code: 'cycle' }, {}],
    });
    expect(told).toMatchObject({
      enabled: true,
      hasUnpublishedChanges: true,
      canChange: false,
      draftStatus: 'draft',
      view: { x: 1 },
      issues: [
        { severity: 'warning', code: 'cycle', message: 'cycle' },
        { severity: 'warning', message: 'Check this step' },
      ],
    });
    expect(() => parseWorkflowDocument({})).toThrow('The server returned no workflow.');
  });

  it('tells a conflict and a refused version from any other failure', () => {
    const issues = { issues: [{ code: 'cycle' }] };
    expect(isVersionConflict(new ErpApiError('taken', 409))).toBe(true);
    expect(isVersionConflict(new ErpApiError('gone', 404))).toBe(false);
    expect(isVersionConflict(new Error('offline'))).toBe(false);
    expect(rejectedIssues(new ErpApiError('no', 422, 'validation_failed', issues))).toHaveLength(1);
    expect(rejectedIssues(new ErpApiError('no', 500, 'internal', issues))).toBeNull();
    expect(rejectedIssues(new ErpApiError('no', 422, 'validation_failed'))).toBeNull();
    expect(rejectedIssues(new Error('offline'))).toBeNull();
    expect(errorMessage(new Error('offline'), 'Not saved.')).toBe('offline');
    expect(errorMessage(new Error(''), 'Not saved.')).toBe('Not saved.');
    expect(errorMessage('offline', 'Not saved.')).toBe('Not saved.');
  });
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
              trigger: 'entity.created',
              triggerEntityType: 'SalesOrder',
              tags: ['entity:SalesOrder', 7],
              ownerName: 'Sara',
              lastRun: {
                id: 'run-1',
                status: 'error',
                mode: 'test',
                createdAt: '2026-02-01T08:00:00Z',
              },
              runStats: { runs: 4, succeeded: 3, failed: 1 },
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
    expect(rows.map((r) => [r.id, r.enabled, r.canChange, r.canShare])).toEqual([
      ['b', false, true, false],
      ['a', true, true, true],
    ]);
    expect(rows[0]).toMatchObject({
      trigger: 'entity.created',
      triggerEntityType: 'SalesOrder',
      tags: ['entity:SalesOrder'],
      ownerName: 'Sara',
      lastRun: { id: 'run-1', status: 'error', at: '2026-02-01T08:00:00Z', test: true },
      recent: { runs: 4, failed: 1 },
    });
    expect(rows[1]).toMatchObject({ tags: [], ownerName: '', recent: { runs: 0, failed: 0 } });
    expect(rows[1]?.lastRun).toBeUndefined();
  });

  it('creates a workflow with the record it is for, and leaves the tags out of one for none', async () => {
    const calls = installFetch(() => Response.json({ data: { id: 'w9' } }, { status: 201 }));
    await createWorkflow('Follow up', { nodes: [], edges: [] }, ['entity:SalesOrder']);
    await createWorkflow('Nightly', { nodes: [], edges: [] });
    const [first, second] = calls.map((call) => JSON.parse(String(call.init.body)));
    expect(first).toMatchObject({ name: 'Follow up', tags: ['entity:SalesOrder'] });
    expect(second).not.toHaveProperty('tags');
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

  it('reads who sent a version and why it was sent back', async () => {
    installFetch(() =>
      Response.json({
        data: {
          revisions: [
            {
              id: 'r3',
              revisionNumber: 3,
              status: 'rejected',
              submittedById: 'user-2',
              rejectionReason: 'The limit is too high',
            },
          ],
        },
      }),
    );
    expect(await listWorkflowRevisions('w1')).toMatchObject([
      { id: 'r3', submittedBy: 'user-2', rejectionReason: 'The limit is too high' },
    ]);
  });

  it('names who else decided about a version, and knows one that was taken back', async () => {
    const sent = { status: 'rejected', submittedById: 'u1', submittedByName: 'Mona Adel' };
    installFetch(() =>
      Response.json({
        data: {
          revisions: [
            { ...sent, id: 'a', rejectedById: 'u2', rejectedByName: 'Omar Said' },
            { ...sent, id: 'b', rejectedById: 'u1', rejectedByName: 'Mona Adel' },
            {
              ...sent,
              id: 'c',
              status: 'published',
              approvedById: 'u2',
              approvedByName: 'Omar Said',
            },
            {
              ...sent,
              id: 'd',
              status: 'published',
              approvedById: 'u1',
              approvedByName: 'Mona Adel',
            },
          ],
        },
      }),
    );
    const said = (await listWorkflowRevisions('w1')).map((version) => [
      version.submittedByName,
      version.decidedByName,
      version.takenBack,
    ]);
    expect(said).toEqual([
      ['Mona Adel', 'Omar Said', undefined],
      ['Mona Adel', undefined, true],
      ['Mona Adel', 'Omar Said', undefined],
      ['Mona Adel', undefined, undefined],
    ]);
  });

  it('approves a version that waits, sends it back with the reason, or takes it back', async () => {
    const calls = installFetch((path) =>
      Response.json({ data: path.endsWith('/approve') ? { id: 'w 1', enabled: true } : {} }),
    );
    expect(await decideWorkflowRevision('w 1', 'r/3', 'approve', 'ignored')).toMatchObject({
      id: 'w 1',
      enabled: true,
    });
    expect(
      await decideWorkflowRevision('w 1', 'r/3', 'reject', ' The limit is too high '),
    ).toBeNull();
    expect(await decideWorkflowRevision('w 1', 'r/3', 'withdraw')).toBeNull();
    expect(calls.map((call) => [call.path, call.init.method, String(call.init.body)])).toEqual([
      ['/api/v1/workflow/tenants/t%201/workflows/w%201/revisions/r%2F3/approve', 'POST', '{}'],
      [
        '/api/v1/workflow/tenants/t%201/workflows/w%201/revisions/r%2F3/reject',
        'POST',
        '{"reason":"The limit is too high"}',
      ],
      ['/api/v1/workflow/tenants/t%201/workflows/w%201/revisions/r%2F3/withdraw', 'POST', '{}'],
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
    await saveWorkflow('w1', { ...change, tags: [] }).catch(() => undefined);
    expect(JSON.parse(String(calls[1]?.init.body))).toEqual({ ...change, tags: [] });

    const toggled = await setWorkflowEnabled('w1', true, 'v1');
    expect(JSON.parse(String(calls[2]?.init.body))).toEqual({ enabled: true, version: 'v1' });
    expect(calls[2]?.path).toBe('/api/v1/workflow/tenants/t%201/workflows/w1/enabled');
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
                {
                  nodeId: 'n2',
                  severity: 'error',
                  code: 'delay_too_long',
                  message: 'Too long',
                  params: { maxMs: 60000 },
                },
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
      {
        severity: 'error',
        message: 'invalid schedule',
        nodeId: 'trigger_1',
        field: 'scheduleExpression',
      },
      {
        severity: 'error',
        message: 'Too long',
        nodeId: 'n2',
        code: 'delay_too_long',
        params: { maxMs: 60000 },
      },
    ]);
    expect(rejectedIssues(new Error('Offline'))).toBeNull();
  });
});
