import { humanize } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import type { RunStart } from './runSubject';
import { startWords } from './startEvents';
import { MANUAL_EVENT } from './stepKinds';
import type { BackendEdge, BackendNode } from './types';
import { finiteNumber, objects, record, text } from './value';
import { tenantPath } from './workflowApi';

/**
 * Workflow runs (`/executions` of the ERP workflow API): one record per run
 * with a step record per node it reached, plus the definition snapshot the run
 * executed. Statuses are the engine's raw values (`submitted`, `executing`,
 * `completed`, `error`, …); every screen reads them through `runPresentation`.
 */

type RunPhase =
  | 'queued'
  | 'running'
  | 'waiting'
  | 'succeeded'
  | 'failed'
  | 'cancelled'
  | 'skipped'
  | 'unknown';

export type RunTone = 'default' | 'accent' | 'good' | 'warn' | 'bad';

export interface RunPresentation {
  readonly phase: RunPhase;
  readonly label: string;
  readonly tone: RunTone;
  /** Still moving: poll it. */
  readonly live: boolean;
}

const PHASE_BY_STATUS: Readonly<Record<string, RunPhase>> = {
  pending: 'queued',
  idle: 'queued',
  submitted: 'queued',
  executing: 'running',
  paused: 'waiting',
  waiting: 'waiting',
  completed: 'succeeded',
  error: 'failed',
  exhausted: 'failed',
  cancelled: 'cancelled',
  skipped: 'skipped',
};

const PHASES: Readonly<Record<RunPhase, Omit<RunPresentation, 'phase'>>> = {
  queued: { label: 'Queued', tone: 'accent', live: true },
  running: { label: 'Running', tone: 'accent', live: true },
  waiting: { label: 'Waiting', tone: 'warn', live: true },
  succeeded: { label: 'Succeeded', tone: 'good', live: false },
  failed: { label: 'Failed', tone: 'bad', live: false },
  cancelled: { label: 'Cancelled', tone: 'default', live: false },
  skipped: { label: 'Skipped', tone: 'default', live: false },
  unknown: { label: 'Unknown', tone: 'default', live: false },
};

const normalized = (status: unknown) => text(status).trim().toLowerCase();

/** Reading the run failed for good: it is gone, or no longer the reader's to see. */
export function runUnreadable(err: unknown): boolean {
  return err instanceof ErpApiError && [403, 404, 410].includes(err.status);
}

export function runPresentation(status: unknown): RunPresentation {
  const phase = PHASE_BY_STATUS[normalized(status)] ?? 'unknown';
  return { phase, ...PHASES[phase] };
}

/** How one step of a run reads; a step the run has not reached yet is "Not started". */
export function stepPresentation(status: unknown): RunPresentation {
  const raw = normalized(status);
  if (raw === 'pending' || raw === '') {
    return { phase: 'queued', label: 'Not started', tone: 'default', live: true };
  }
  if (raw === 'completed') return { phase: 'succeeded', label: 'Done', tone: 'good', live: false };
  return runPresentation(raw);
}

/** The API retries only runs that ended in `error` or `cancelled`. */
export function canRetryRun(status: unknown): boolean {
  const raw = normalized(status);
  return raw === 'error' || raw === 'cancelled';
}

/** The API stops a run that is `submitted` or `executing`, and a parked one with what it waits for. */
export function canCancelRun(status: unknown): boolean {
  const raw = normalized(status);
  return raw === 'submitted' || raw === 'executing' || raw === 'waiting';
}

/** Status tabs of the run history; each sends the one raw status the engine stores for it. */
export const RUN_STATUS_TABS = [
  { value: '', label: 'All' },
  { value: 'executing', label: 'Running' },
  { value: 'waiting', label: 'Waiting' },
  { value: 'completed', label: 'Succeeded' },
  { value: 'error', label: 'Failed' },
  { value: 'cancelled', label: 'Cancelled' },
] as const;

export type RunStatusTab = (typeof RUN_STATUS_TABS)[number]['value'];

/**
 * What started a run: the person, the event, or the clock. `person` is their
 * name, empty when nobody signed in did or the viewer may not see who.
 */
export function runStarted(run: WorkflowRun, person: string): string {
  switch (run.mode) {
    case 'manual':
      return person || 'Started by hand';
    case 'test':
      return person ? `${person}, as a test` : 'A test';
    case 'retry':
      return person ? `${person}, as a retry` : 'A retry';
    case 'schedule':
      return 'On a schedule';
    case 'webhook':
      return 'Another system';
    case 'event':
      return run.trigger && run.trigger !== MANUAL_EVENT
        ? startWords({ event: run.trigger, entityType: run.entityType })
        : 'A change in the ERP';
    default:
      return run.mode ? humanize(run.mode) : '';
  }
}

const SKIP_REASONS: Readonly<Record<string, string>> = {
  branch_not_taken: 'The branch it is on was not taken',
  upstream_failed: 'A step before it failed',
  upstream_skipped: 'A step before it was skipped',
  run_timed_out: 'The run timed out before this step',
  run_cancelled: 'The run was cancelled before this step',
  run_aborted: 'The run stopped before this step',
  run_waiting: 'Runs when the waiting run resumes',
};

export function skipReasonLabel(reason: string): string {
  return SKIP_REASONS[reason] ?? (reason ? humanize(reason) : '');
}

// ── Records ─────────────────────────────────────────────────────────────────

/** Something a step got through that its author should know: a field it read was not there. */
export interface StepWarning {
  readonly code: string;
  /** The input of the step that was left blank. */
  readonly input: string;
  /** What it read, as template text without its braces. */
  readonly read: string;
}

export interface RunStepRecord {
  readonly nodeId: string;
  readonly status: string;
  readonly error: string;
  /** Why the step failed, as the engine names it; empty for a step that did not. */
  readonly errorCode: string;
  readonly errorParams: Readonly<Record<string, unknown>>;
  readonly skipReason: string;
  readonly attempt: number;
  readonly inputs: Readonly<Record<string, unknown>> | null;
  readonly outputs: Readonly<Record<string, unknown>> | null;
  readonly startedAt: string;
  readonly endedAt: string;
  readonly durationMs: number | null;
  readonly itemCount: number;
  readonly warnings: readonly StepWarning[];
  readonly reusedFrom: string;
}

export interface WorkflowRun {
  readonly id: string;
  readonly workflowId: string;
  readonly workflowName: string;
  readonly status: string;
  readonly error: string;
  readonly mode: string;
  readonly retryOf: string;
  readonly startedAt: string;
  readonly endedAt: string;
  readonly createdAt: string;
  /** The record the run is about; empty when it is about none. */
  readonly entityType: string;
  readonly entityId: string;
  readonly entityName: string;
  /** What starts its workflow: an event, `manual`, `scheduled`. */
  readonly trigger: string;
  /** The id of the person who started it; empty for an automatic run. */
  readonly startedBy: string;
  readonly parameters: Readonly<Record<string, unknown>> | null;
  /** Why step data was withheld from this reader; empty when nothing was. */
  readonly dataHidden: string;
  /** List rows carry no steps; `GET /executions/{id}` does. */
  readonly steps: readonly RunStepRecord[];
  readonly definition: readonly BackendNode[];
  readonly definitionEdges?: readonly BackendEdge[] | undefined;
}

function nonEmpty(value: unknown): Readonly<Record<string, unknown>> | null {
  const row = record(value);
  return Object.keys(row).length > 0 ? row : null;
}

function parseStep(value: Record<string, unknown>): RunStepRecord | null {
  const nodeId = text(value['nodeId']);
  if (!nodeId) return null;
  const items = value['items'];
  return {
    nodeId,
    status: normalized(value['status']) || 'pending',
    error: text(value['error']),
    errorCode: text(value['errorCode']),
    errorParams: record(value['errorParams']),
    skipReason: text(value['skipReason']),
    attempt: finiteNumber(value['attempt']) ?? 0,
    inputs: nonEmpty(value['inputs']),
    outputs: nonEmpty(value['outputs']),
    startedAt: text(value['startedAt']),
    endedAt: text(value['endedAt']),
    durationMs: finiteNumber(value['durationMs']),
    itemCount: Array.isArray(items) ? items.length : 0,
    warnings: objects<Record<string, unknown>>(value['warnings']).map((warning) => ({
      code: text(warning['code']),
      input: text(warning['input']),
      read: text(warning['expression']) || text(warning['path']),
    })),
    reusedFrom: text(value['reusedFrom']),
  };
}

/** One run as the API answers it; null without an id or a status. */
export function parseRun(value: unknown): WorkflowRun | null {
  const row = record(value);
  const id = text(row['id']);
  const status = normalized(row['status']);
  if (!id || !status) return null;
  return {
    id,
    workflowId: text(row['workflowId']),
    workflowName: text(row['workflowName']),
    status,
    error: text(row['error']),
    mode: normalized(row['mode']),
    retryOf: text(row['retryOf']),
    startedAt: text(row['startedAt']),
    endedAt: text(row['endedAt']),
    createdAt: text(row['createdAt']),
    entityType: text(row['entityType']),
    entityId: text(row['entityId']),
    entityName: text(row['entityName']),
    trigger: text(row['workflowTrigger']),
    startedBy: text(row['startedBy']),
    parameters: nonEmpty(row['parameters']),
    dataHidden:
      text(row['dataHiddenReason']) ||
      (text(row['dataHidden']) ? 'Some step data was withheld from you.' : ''),
    steps: objects<Record<string, unknown>>(row['nodeExecutions'])
      .map(parseStep)
      .filter((step): step is RunStepRecord => step !== null),
    definition: objects<BackendNode>(record(row['workflowDefinition'])['nodes']).filter(
      (node) => text(node.id) !== '',
    ),
    definitionEdges: objects<BackendEdge>(record(row['workflowDefinition'])['edges']).filter(
      (edge) => text(edge.source) !== '' && text(edge.target) !== '',
    ),
  };
}

/** The API stops counting runs here: a total at the cap means "at least". */
const RUN_COUNT_CAP = 10_000;

export interface RunPage {
  readonly runs: readonly WorkflowRun[];
  /** Matching runs on the server; -1 when not counted. */
  readonly total: number;
  readonly page: number;
  readonly size: number;
}

export function parseRunPage(
  payload: unknown,
  requested: { readonly page: number; readonly size: number },
): RunPage {
  const body = record(payload);
  const meta = record(body['meta']);
  const runs = objects<unknown>(body['executions'])
    .map(parseRun)
    .filter((run): run is WorkflowRun => run !== null);
  const total = finiteNumber(meta['total']);
  return {
    runs,
    total: total === null ? runs.length : Math.floor(total),
    page: finiteNumber(meta['page']) ?? requested.page,
    size: finiteNumber(meta['size']) ?? requested.size,
  };
}

/** Pages the pager offers; past an uncounted or capped total, a full page has a next. */
export function runPageCount(page: RunPage): number {
  const full = page.size > 0 && page.runs.length >= page.size;
  const counted = page.total >= 0 && page.size > 0 ? Math.ceil(page.total / page.size) : 0;
  const open = (page.total < 0 || page.total >= RUN_COUNT_CAP) && full ? page.page + 1 : page.page;
  return Math.max(1, counted, open);
}

/** "1,204 runs", "10,000+ runs"; empty when the server did not count. */
export function runCountLabel(total: number): string {
  if (total < 0) return '';
  return total >= RUN_COUNT_CAP ? `${formatCount(RUN_COUNT_CAP)}+ runs` : countOf(total, 'run');
}

/** A missing page after a capped or uncounted result only proves the previous page existed. */
export function pageBeforeEmpty(result: RunPage): number {
  if (result.total < 0 || result.total >= RUN_COUNT_CAP) return Math.max(1, result.page - 1);
  return Math.max(1, Math.ceil(result.total / result.size));
}

export function modeLabel(mode: string): string {
  switch (mode) {
    case 'event':
      return 'ERP event';
    case 'manual':
      return 'By hand';
    case 'retry':
      return 'Retry';
    case 'test':
      return 'Test';
    case 'schedule':
      return 'Schedule';
    case 'webhook':
      return 'Webhook';
    default:
      return humanize(mode);
  }
}

// ── API ─────────────────────────────────────────────────────────────────────

export const RUNS_KEY = 'workflow:runs:';

export interface RunListFilter {
  readonly status: RunStatusTab;
  readonly workflowId: string;
  /** Runs about records of this type; empty for every run. */
  readonly entityType: string;
  /** One record of `entityType`; empty for all of them. */
  readonly entityId: string;
  /** One-based. */
  readonly page: number;
  readonly size: number;
  readonly includeTest: boolean;
}

export function runListKey(filter: RunListFilter): string {
  const { status, workflowId, entityType, entityId, page, size, includeTest } = filter;
  return `${RUNS_KEY}list:${[status, workflowId, entityType, entityId, page, size, includeTest ? 1 : 0].join('|')}`;
}

export const runKey = (id: string) => `${RUNS_KEY}run:${id}`;

const runPath = (id: string, tail = '') =>
  tenantPath(`/executions/${encodeURIComponent(id)}${tail}`);

function requireRun(value: unknown): WorkflowRun {
  const run = parseRun(unwrapData(value));
  if (!run) throw new ErpApiError('The server returned no run.', 0);
  return run;
}

/** `GET /executions`: one page of run history, newest first; test runs only when asked. */
export async function listRuns(filter: RunListFilter, signal?: AbortSignal): Promise<RunPage> {
  const payload = await erpRequest(tenantPath('/executions'), {
    query: {
      page: filter.page,
      size: filter.size,
      status: filter.status,
      workflowId: filter.workflowId,
      entityType: filter.entityType,
      entityId: filter.entityType && filter.entityId,
      includeTest: filter.includeTest ? 1 : undefined,
    },
    signal,
  });
  return parseRunPage(unwrapData(payload), filter);
}

/** `GET /executions/{id}`: the run with its steps and definition snapshot. */
export async function getRun(id: string, signal?: AbortSignal): Promise<WorkflowRun> {
  return requireRun(await erpRequest(runPath(id), { signal }));
}

/**
 * `POST /executions/{id}/retry`: a new run with the original input. From the
 * failed step it keeps the steps that completed; the API answers 409 when it
 * cannot (the run came from an ERP event, or the workflow changed since).
 */
export async function retryRun(id: string, from: 'start' | 'failed'): Promise<WorkflowRun> {
  return requireRun(
    await erpRequest(runPath(id, '/retry'), {
      method: 'POST',
      ...(from === 'failed' ? { body: { from: 'failed' } } : {}),
    }),
  );
}

/** `POST /executions/{id}/cancel`; false when the run had already finished. */
export async function cancelRun(id: string): Promise<boolean> {
  const answer = record(unwrapData(await erpRequest(runPath(id, '/cancel'), { method: 'POST' })));
  return answer['cancelled'] === true;
}

const executePath = (workflowId: string, tail = '') =>
  tenantPath(`/workflows/${encodeURIComponent(workflowId)}/execute${tail}`);

/**
 * `POST /workflows/{id}/execute/dev`: a test run of the saved draft, on or
 * off. It stays out of the run history unless test runs are asked for.
 */
export async function startTestRun(workflowId: string, start: RunStart = {}): Promise<WorkflowRun> {
  return requireRun(
    await erpRequest(executePath(workflowId, '/dev'), { method: 'POST', body: start }),
  );
}

/** `POST /workflows/{id}/execute`: a real run of a workflow that is on. */
export async function startRun(workflowId: string, start: RunStart = {}): Promise<WorkflowRun> {
  return requireRun(await erpRequest(executePath(workflowId), { method: 'POST', body: start }));
}
