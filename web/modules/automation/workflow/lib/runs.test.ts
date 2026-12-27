// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import {
  buildRunSteps,
  elapsedMs,
  failedStepId,
  formatDuration,
  runDurationMs,
  summarizeRunSteps,
} from './runTimeline';
import {
  cancelRun,
  canCancelRun,
  canRetryRun,
  listRuns,
  parseRun,
  parseRunPage,
  retryRun,
  runCountLabel,
  runListKey,
  runPageCount,
  runPresentation,
  runStarted,
  runUnreadable,
  skipReasonLabel,
  startRun,
  startTestRun,
  stepPresentation,
  type WorkflowRun,
} from './runs';

const RUN = {
  id: 'run-1',
  workflowId: 'wf-1',
  workflowName: 'Invoice reminders',
  status: 'error',
  error: 'step send failed',
  mode: 'manual',
  startedAt: '2026-11-01T10:00:00Z',
  endedAt: '2026-11-01T10:00:04.200Z',
  createdAt: '2026-11-01T09:59:59Z',
  parameters: { invoiceId: 'inv-9' },
  nodeExecutions: [
    {
      nodeId: 'trigger',
      status: 'completed',
      outputs: { entity: { id: 'inv-9' } },
      durationMs: 3,
    },
    {
      nodeId: 'send',
      status: 'error',
      error: 'mail server refused',
      attempt: 2,
      inputs: { to: 'a@b.test' },
      startedAt: '2026-11-01T10:00:01Z',
      endedAt: '2026-11-01T10:00:04Z',
      errorCode: 'required_input_missing',
      errorParams: { input: 'to' },
      warnings: [{ code: 'missing_field', input: 'subject', expression: 'entity.email' }],
    },
    { status: 'completed' },
  ],
  workflowDefinition: {
    nodes: [
      { id: 'trigger', type: 'receive-manual-trigger', name: 'Start', position: { x: 0, y: 0 } },
      { id: 'send', type: 'unknown-sender', name: 'Send reminder', position: { x: 300, y: 0 } },
      { id: 'after', type: 'unknown-step', name: 'Log it', position: { x: 600, y: 0 } },
    ],
  },
};

function run(overrides: Record<string, unknown> = {}): WorkflowRun {
  const parsed = parseRun({ ...RUN, ...overrides });
  if (!parsed) throw new Error('fixture did not parse');
  return parsed;
}

describe('run presentation', () => {
  it('tells a run that is gone for good from a read that may succeed next time', () => {
    expect(runUnreadable(new ErpApiError('gone', 404))).toBe(true);
    expect(runUnreadable(new ErpApiError('hidden', 403))).toBe(true);
    expect(runUnreadable(new ErpApiError('busy', 503))).toBe(false);
    expect(runUnreadable(new ErpApiError('offline', 0))).toBe(false);
    expect(runUnreadable(new Error('network'))).toBe(false);
    expect(runUnreadable(undefined)).toBe(false);
  });

  it('maps every raw engine status to a phase with a label and tone', () => {
    expect(runPresentation('completed')).toMatchObject({ phase: 'succeeded', tone: 'good' });
    expect(runPresentation('ERROR')).toMatchObject({ phase: 'failed', tone: 'bad', live: false });
    expect(runPresentation('exhausted').phase).toBe('failed');
    expect(runPresentation('submitted')).toMatchObject({ phase: 'queued', live: true });
    expect(runPresentation('executing')).toMatchObject({ label: 'Running', live: true });
    expect(runPresentation('paused').phase).toBe('waiting');
    expect(runPresentation('nonsense')).toMatchObject({ phase: 'unknown', live: false });
    const live = [
      'submitted',
      'executing',
      'waiting',
      'completed',
      'error',
      'cancelled',
      'skipped',
    ];
    expect(live.filter((status) => runPresentation(status).live)).toEqual(live.slice(0, 3));
  });

  it('reads a step that has not started as not started, and a finished one as done', () => {
    expect(stepPresentation('pending')).toMatchObject({ label: 'Not started', live: true });
    expect(stepPresentation(undefined).label).toBe('Not started');
    expect(stepPresentation('completed')).toMatchObject({
      label: 'Done',
      tone: 'good',
      live: false,
    });
    expect(stepPresentation('error').label).toBe('Failed');
  });

  it('offers retry and cancel only where the API accepts them', () => {
    expect(['error', 'cancelled', 'completed', 'executing'].map(canRetryRun)).toEqual([
      true,
      true,
      false,
      false,
    ]);
    expect(['submitted', 'executing', 'waiting', 'error'].map(canCancelRun)).toEqual([
      true,
      true,
      true,
      false,
    ]);
  });

  it('says who or what started a run', () => {
    const started = (mode: string, person = '', extra: Record<string, unknown> = {}) =>
      runStarted(run({ mode, ...extra }), person);
    expect(started('manual', 'Sara')).toBe('Sara');
    expect(started('manual')).toBe('Started by hand');
    expect(started('test', 'Sara')).toBe('Sara, as a test');
    expect(started('test')).toBe('A test');
    expect(started('retry', 'Sara')).toBe('Sara, as a retry');
    expect(started('schedule')).toBe('On a schedule');
    expect(started('webhook')).toBe('Another system');
    expect(started('event', '', { workflowTrigger: 'invoice.paid' })).toBe(
      'When an invoice is paid',
    );
    expect(
      started('event', '', { workflowTrigger: 'entity.created', entityType: 'SalesOrder' }),
    ).toBe('When a sales order is created');
    expect(started('event')).toBe('A change in the ERP');
    expect(started('bot_message')).toBe('Bot message');
    expect(started('')).toBe('');
  });

  it('says why a step did not run', () => {
    expect(skipReasonLabel('branch_not_taken')).toBe('The branch it is on was not taken');
    expect(skipReasonLabel('new_reason')).toBe('New reason');
  });
});

describe('run records', () => {
  it('parses a run with its steps, dropping steps without a node id', () => {
    const parsed = run();
    expect(parsed).toMatchObject({
      id: 'run-1',
      workflowName: 'Invoice reminders',
      status: 'error',
      mode: 'manual',
      parameters: { invoiceId: 'inv-9' },
      dataHidden: '',
    });
    expect(parsed.steps.map((s) => s.nodeId)).toEqual(['trigger', 'send']);
    expect(parsed.steps[1]).toMatchObject({
      attempt: 2,
      error: 'mail server refused',
      errorCode: 'required_input_missing',
      errorParams: { input: 'to' },
      warnings: [{ code: 'missing_field', input: 'subject', read: 'entity.email' }],
    });
    expect(parsed.steps[0]).toMatchObject({ inputs: null, errorCode: '', errorParams: {} });
  });

  it('reads the record a run is about and what starts its workflow', () => {
    expect(
      run({
        entityType: 'Invoice',
        entityId: 'inv-9',
        entityName: 'INV-9',
        workflowTrigger: 'invoice.overdue',
      }),
    ).toMatchObject({
      entityType: 'Invoice',
      entityId: 'inv-9',
      entityName: 'INV-9',
      trigger: 'invoice.overdue',
    });
    expect(run()).toMatchObject({ entityType: '', entityId: '', trigger: '' });
  });

  it('rejects rows without an id or a status', () => {
    expect(parseRun({ id: 'x' })).toBeNull();
    expect(parseRun({ status: 'completed' })).toBeNull();
    expect(parseRun(null)).toBeNull();
  });

  it('says why step data is hidden', () => {
    expect(run({ dataHidden: 'pay', dataHiddenReason: 'Pay fields are hidden.' }).dataHidden).toBe(
      'Pay fields are hidden.',
    );
    expect(run({ dataHidden: 'record' }).dataHidden).not.toBe('');
  });

  it('reads a page with its count, and pages past an uncounted or capped total', () => {
    const page = parseRunPage(
      { executions: [RUN, { id: 'bad' }], meta: { total: 51, page: 2, size: 25 } },
      { page: 1, size: 25 },
    );
    expect(page).toMatchObject({ total: 51, page: 2, size: 25 });
    expect(page.runs).toHaveLength(1);
    expect(runPageCount(page)).toBe(3);

    const full = Array.from({ length: 2 }, (_, i) => ({ ...RUN, id: `r${i}` }));
    const uncounted = parseRunPage(
      { executions: full, meta: { total: -1, page: 4, size: 2 } },
      { page: 4, size: 2 },
    );
    expect(runPageCount(uncounted)).toBe(5);
    const capped = parseRunPage(
      { executions: full, meta: { total: 10_000, page: 5000, size: 2 } },
      { page: 5000, size: 2 },
    );
    expect(runPageCount(capped)).toBe(5001);
    expect(runPageCount(parseRunPage({}, { page: 1, size: 25 }))).toBe(1);
  });

  it('counts runs in words', () => {
    expect(runCountLabel(1)).toBe('1 run');
    expect(runCountLabel(1204)).toMatch(/^1.204 runs$/);
    expect(runCountLabel(10_000)).toMatch(/\+ runs$/);
    expect(runCountLabel(-1)).toBe('');
  });

  it('keys each list by everything it filters on', () => {
    const base = {
      status: '' as const,
      workflowId: '',
      entityType: '',
      entityId: '',
      page: 1,
      size: 25,
      includeTest: false,
    };
    const others = [
      { includeTest: true },
      { status: 'error' as const },
      { workflowId: 'wf-1' },
      { entityType: 'Invoice' },
      { entityType: 'Invoice', entityId: 'inv-9' },
      { page: 2 },
    ];
    const keys = [base, ...others.map((other) => ({ ...base, ...other }))].map(runListKey);
    expect(new Set(keys).size).toBe(keys.length);
    expect(keys.every((key) => key.startsWith('workflow:runs:'))).toBe(true);
  });
});

describe('timing', () => {
  it('measures a finished run, and a live one up to now', () => {
    expect(runDurationMs(run())).toBe(4200);
    const live = run({ status: 'executing', endedAt: '' });
    expect(runDurationMs(live, Date.parse('2026-11-01T10:01:00Z'))).toBe(60_000);
    expect(runDurationMs(live)).toBeNull();
    expect(elapsedMs('', '2026-11-01T10:00:00Z')).toBeNull();
    expect(elapsedMs('2026-11-01T10:00:05Z', '2026-11-01T10:00:00Z')).toBe(0);
  });

  it('formats durations from milliseconds to days', () => {
    expect(formatDuration(null)).toBe('');
    expect(formatDuration(240)).toBe('240 ms');
    expect(formatDuration(4200)).toMatch(/^4.2 s$/);
    expect(formatDuration(42_000)).toBe('42 s');
    expect(formatDuration(192_000)).toBe('3 min 12 s');
    expect(formatDuration(180_000)).toBe('3 min');
    expect(formatDuration(7_500_000)).toBe('2 h 5 min');
    expect(formatDuration(273_600_000)).toBe('3 d 4 h');
  });
});

describe('step timeline', () => {
  it('lists reported steps in run order, then the steps the run never reached', () => {
    const steps = buildRunSteps(run());
    expect(steps.map((s) => [s.nodeId, s.reported])).toEqual([
      ['trigger', true],
      ['send', true],
      ['after', false],
    ]);
    expect(steps[1]).toMatchObject({ title: 'Send reminder', kind: 'logic', durationMs: 3000 });
    expect(steps[0]?.durationMs).toBe(3);
    expect(steps[2]?.record).toBeNull();
  });

  it('numbers a node id that repeats so each row keeps its key', () => {
    const repeated = run({
      nodeExecutions: [
        { nodeId: 'send', status: 'error' },
        { nodeId: 'send', status: 'completed' },
      ],
    });
    expect(buildRunSteps(repeated).map((s) => s.key)).toEqual([
      'send',
      'send#2',
      'trigger',
      'after',
    ]);
  });

  it('names a step without a definition by its id', () => {
    const bare = run({
      workflowDefinition: null,
      nodeExecutions: [{ nodeId: 'n1', status: 'completed' }],
    });
    expect(buildRunSteps(bare)).toMatchObject([{ title: 'n1', kind: 'logic' }]);
  });

  it('summarizes done and failed steps and finds the failed one', () => {
    const parsed = run();
    expect(summarizeRunSteps(buildRunSteps(parsed))).toEqual({ total: 3, done: 1, failed: 1 });
    expect(failedStepId(parsed)).toBe('send');
    expect(failedStepId(run({ status: 'completed', nodeExecutions: [] }))).toBeUndefined();
  });
});

describe('runs API', () => {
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
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user');
  });

  afterEach(() => {
    vi.restoreAllMocks();
    resetErpSessionForTests();
  });

  it('lists runs with the filters as query parameters', async () => {
    const calls = installFetch(() =>
      Response.json({ data: { executions: [RUN], meta: { total: 1, page: 1, size: 25 } } }),
    );
    const page = await listRuns({
      status: 'error',
      workflowId: 'wf-1',
      entityType: 'Invoice',
      entityId: 'inv-9',
      page: 1,
      size: 25,
      includeTest: true,
    });
    expect(page.runs[0]?.id).toBe('run-1');
    expect(calls[0]?.path).toBe(
      '/api/v1/workflow/tenants/t1/executions?page=1&size=25&status=error&workflowId=wf-1&entityType=Invoice&entityId=inv-9&includeTest=1',
    );
  });

  // The API refuses an id without the kind of record it belongs to.
  it('leaves the id of a record out when nobody said which kind it is', async () => {
    const calls = installFetch(() => Response.json({ data: { executions: [], meta: {} } }));
    await listRuns({
      status: '',
      workflowId: '',
      entityType: '',
      entityId: 'inv-9',
      page: 1,
      size: 25,
      includeTest: false,
    });
    expect(calls[0]?.path).toBe('/api/v1/workflow/tenants/t1/executions?page=1&size=25');
  });

  it('retries from the start without a body, and from the failed step with one', async () => {
    const calls = installFetch(() =>
      Response.json({ data: { ...RUN, id: 'run-2', status: 'submitted' } }, { status: 202 }),
    );
    expect((await retryRun('run-1', 'start')).id).toBe('run-2');
    await retryRun('run-1', 'failed');
    expect(calls[0]).toMatchObject({ path: '/api/v1/workflow/tenants/t1/executions/run-1/retry' });
    expect(calls[0]?.init.body).toBeUndefined();
    expect(JSON.parse(String(calls[1]?.init.body))).toEqual({ from: 'failed' });
  });

  it('cancels a run and starts a test run of the saved draft', async () => {
    const calls = installFetch((path) =>
      path.endsWith('/cancel')
        ? Response.json({ data: { cancelled: false } })
        : Response.json(
            { data: { id: 'run-3', status: 'submitted', mode: 'test' } },
            { status: 202 },
          ),
    );
    expect(await cancelRun('run-1')).toBe(false);
    const started = await startTestRun('wf 1');
    expect(started).toMatchObject({ id: 'run-3', mode: 'test' });
    expect(calls[1]?.path).toBe('/api/v1/workflow/tenants/t1/workflows/wf%201/execute/dev');
  });

  it('starts a real run for the record it is about', async () => {
    const calls = installFetch(() =>
      Response.json({ data: { id: 'run-4', status: 'submitted' } }, { status: 202 }),
    );
    await startRun('wf 1', { entityType: 'Invoice', entityId: 'inv-9' });
    expect(calls[0]?.path).toBe('/api/v1/workflow/tenants/t1/workflows/wf%201/execute');
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual({
      entityType: 'Invoice',
      entityId: 'inv-9',
    });
  });

  it('fails a test run start that names no run', async () => {
    installFetch(() => Response.json({ data: {} }, { status: 202 }));
    await expect(startTestRun('wf-1')).rejects.toThrow('The server returned no run.');
  });
});
