import { apiUrl } from '@linearbits/shared/api/request';
import { erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { currentSelection } from '@erp-platform/api/session';
import type { BackendEdge, BackendGraph, BackendNode } from './types';
import { finiteNumber, objects, record, strings, text } from './value';

/**
 * The ERP workflow API (`backend/erp/internal/modules/workflow/adapters`):
 * every route is under `/api/v1/workflow/tenants/{tenantId}` and answers in
 * the `{ data }` envelope. Writes send `version` (the `updatedAt` they are
 * based on); a workflow changed since answers 409.
 */

export interface WorkflowIssue {
  readonly nodeId?: string | undefined;
  readonly severity: string;
  /** What is wrong, as a code the server keeps stable. */
  readonly code?: string | undefined;
  /** The setting of the step it is about. */
  readonly field?: string | undefined;
  readonly params?: Readonly<Record<string, unknown>> | undefined;
  readonly message: string;
}

/** The latest run of a workflow; `test` for one started from the designer. */
export interface LastRun {
  readonly id: string;
  readonly status: string;
  readonly at: string;
  readonly test: boolean;
}

export interface WorkflowSummary {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly enabled: boolean;
  readonly status?: string | undefined;
  readonly publishedRevisionId?: string | undefined;
  readonly trigger: string;
  /** The kind of record an event that every kind of record sends is narrowed to. */
  readonly triggerEntityType: string;
  readonly tags: readonly string[];
  readonly updatedAt: string;
  readonly canChange: boolean;
  /** Owners and workflow managers share; an editor collaborator changes but does not share. */
  readonly canShare: boolean;
  readonly ownerName: string;
  readonly lastRun?: LastRun | undefined;
  /** Its runs of the last seven days. */
  readonly recent: { readonly runs: number; readonly failed: number };
}

export interface WorkflowDocument extends BackendGraph {
  readonly id: string;
  readonly name: string;
  readonly enabled: boolean;
  /** RFC 3339 with microseconds; the version the next write sends. */
  readonly updatedAt: string;
  readonly draftStatus: string;
  readonly publishedRevisionId: string;
  readonly publishedRevisionNumber: number;
  readonly hasUnpublishedChanges: boolean;
  readonly pendingRevisionId: string;
  readonly canChange: boolean;
  readonly tags: readonly string[];
  readonly issues: readonly WorkflowIssue[];
}

/** `/api/v1/workflow/tenants/{tenantId}<path>` for the open workspace. */
export function tenantPath(path: string): string {
  const selection = currentSelection();
  if (!selection) throw new ErpApiError('Open an ERP workspace first.', 401);
  return `/api/v1/workflow/tenants/${encodeURIComponent(selection.tenantId)}${path}`;
}

const workflowPath = (id: string, tail = '') =>
  tenantPath(`/workflows/${encodeURIComponent(id)}${tail}`);

function parseIssues(value: unknown): WorkflowIssue[] {
  return objects<Record<string, unknown>>(value).map((issue) => ({
    severity: text(issue['severity']) || 'warning',
    message: text(issue['message']) || text(issue['code']) || 'Check this step',
    ...(text(issue['nodeId']) ? { nodeId: text(issue['nodeId']) } : {}),
    ...(text(issue['code']) ? { code: text(issue['code']) } : {}),
    ...(text(issue['field']) ? { field: text(issue['field']) } : {}),
    ...(issue['params'] ? { params: record(issue['params']) } : {}),
  }));
}

function parseLastRun(value: unknown): LastRun | undefined {
  const run = record(value);
  const status = text(run['status']);
  if (!status) return undefined;
  return {
    id: text(run['id']),
    status,
    at: text(run['startedAt']) || text(run['createdAt']),
    test: text(run['mode']) === 'test',
  };
}

function parseWorkflowSummary(value: unknown): WorkflowSummary | null {
  const row = record(value);
  const id = text(row['id']);
  if (!id) return null;
  const lastRun = parseLastRun(row['lastRun']);
  const recent = record(row['runStats']);
  return {
    id,
    name: text(row['name']) || 'Untitled workflow',
    description: text(row['description']),
    enabled: row['enabled'] === true,
    ...(text(row['status']) ? { status: text(row['status']) } : {}),
    ...(text(row['publishedRevisionId'])
      ? { publishedRevisionId: text(row['publishedRevisionId']) }
      : {}),
    trigger: text(row['trigger']),
    triggerEntityType: text(row['triggerEntityType']),
    tags: strings(row['tags']),
    updatedAt: text(row['updatedAt']),
    canChange: row['canChange'] !== false,
    canShare: row['canShare'] !== false,
    ownerName: text(row['ownerName']),
    ...(lastRun ? { lastRun } : {}),
    recent: {
      runs: finiteNumber(recent['runs']) ?? 0,
      failed: finiteNumber(recent['failed']) ?? 0,
    },
  };
}

export function parseWorkflowDocument(value: unknown): WorkflowDocument {
  const row = record(value);
  const id = text(row['id']);
  if (!id) throw new ErpApiError('The server returned no workflow.', 0);
  const view = record(row['view']);
  return {
    id,
    name: text(row['name']),
    enabled: row['enabled'] === true,
    updatedAt: text(row['updatedAt']),
    draftStatus: text(row['draftStatus']) || text(row['status']) || 'draft',
    publishedRevisionId: text(row['publishedRevisionId']),
    publishedRevisionNumber:
      typeof row['publishedRevisionNumber'] === 'number' ? row['publishedRevisionNumber'] : 0,
    hasUnpublishedChanges: row['hasUnpublishedChanges'] === true,
    pendingRevisionId: text(row['pendingRevisionId']),
    canChange: row['canChange'] !== false,
    tags: strings(row['tags']),
    nodes: objects<BackendNode>(row['nodes']),
    edges: objects<BackendEdge>(row['edges']),
    ...(Object.keys(view).length > 0 ? { view } : {}),
    issues: parseIssues(row['issues']),
  };
}

/** `GET /canvas/documents?kind=workflow`: automations only, newest first. */
export async function listWorkflows(signal?: AbortSignal): Promise<WorkflowSummary[]> {
  const page = record(
    unwrapData(
      await erpRequest(tenantPath('/canvas/documents'), { query: { kind: 'workflow' }, signal }),
    ),
  );
  return objects<unknown>(page['documents'])
    .map(parseWorkflowSummary)
    .filter((row): row is WorkflowSummary => row !== null)
    .sort((a, b) => (Date.parse(b.updatedAt) || 0) - (Date.parse(a.updatedAt) || 0));
}

export async function getWorkflow(id: string, signal?: AbortSignal): Promise<WorkflowDocument> {
  return parseWorkflowDocument(unwrapData(await erpRequest(workflowPath(id), { signal })));
}

/** `POST /workflows`; a new workflow starts disabled. */
export async function createWorkflow(
  name: string,
  graph: BackendGraph,
  tags: readonly string[] = [],
): Promise<WorkflowDocument> {
  const body = {
    name,
    description: '',
    kind: 'workflow',
    trigger: 'manual',
    runtime: 'worker',
    nodes: graph.nodes,
    edges: graph.edges,
    ...(graph.view ? { view: graph.view } : {}),
    ...(tags.length > 0 ? { tags } : {}),
  };
  return parseWorkflowDocument(
    unwrapData(await erpRequest(tenantPath('/workflows'), { method: 'POST', body })),
  );
}

/** `PUT /workflows/{id}`: the trigger column follows the graph on the server; tags left out stay. */
export async function saveWorkflow(
  id: string,
  change: {
    readonly name: string;
    readonly version: string;
    readonly tags?: readonly string[] | undefined;
  } & BackendGraph,
): Promise<WorkflowDocument> {
  const body = {
    name: change.name,
    version: change.version,
    nodes: change.nodes,
    edges: change.edges,
    ...(change.view ? { view: change.view } : {}),
    ...(change.tags ? { tags: change.tags } : {}),
  };
  return parseWorkflowDocument(
    unwrapData(await erpRequest(workflowPath(id), { method: 'PUT', body })),
  );
}

/** `PATCH /workflows/{id}/enabled`; switching on also reports what will keep it from working. */
export async function setWorkflowEnabled(
  id: string,
  enabled: boolean,
  version: string,
): Promise<{ enabled: boolean; updatedAt: string; issues: WorkflowIssue[] }> {
  const answer = record(
    unwrapData(
      await erpRequest(workflowPath(id, '/enabled'), {
        method: 'PATCH',
        body: { enabled, version },
      }),
    ),
  );
  return {
    enabled: answer['enabled'] === true,
    updatedAt: text(answer['updatedAt']),
    issues: parseIssues(answer['issues']),
  };
}

/** Where another system posts to start a workflow: a call is known by its signature, not by a sign-in. */
export function callAddress(id: string): string {
  const tenantId = encodeURIComponent(currentSelection()?.tenantId ?? '');
  const path = `/api/v1/public/workflow/trigger/${tenantId}/workflows/${encodeURIComponent(id)}`;
  return new URL(apiUrl(path), window.location.origin).href;
}

/** `POST /workflows/{id}/webhook-secret`: a new signing secret, told this once; the one before stops working. */
export async function issueCallSecret(id: string): Promise<string> {
  const answer = record(
    unwrapData(await erpRequest(workflowPath(id, '/webhook-secret'), { method: 'POST', body: {} })),
  );
  const secret = text(answer['secret']);
  if (!secret) throw new ErpApiError('The server returned no secret.', 0);
  return secret;
}

export interface SchedulePreview {
  /** The zone whose clock it goes by: the company's where the schedule names none. */
  readonly timezone: string;
  readonly runs: readonly string[];
}

/** `POST /workflows/schedule/preview`: when a schedule comes round next, as the scheduler counts it. */
export async function previewSchedule(
  cron: string,
  timezone: string,
  signal?: AbortSignal,
): Promise<SchedulePreview> {
  const answer = record(
    unwrapData(
      await erpRequest(tenantPath('/workflows/schedule/preview'), {
        method: 'POST',
        body: { scheduleExpression: cron, count: 3, ...(timezone ? { timezone } : {}) },
        signal,
      }),
    ),
  );
  return { timezone: text(answer['timezone']), runs: strings(answer['nextRuns']) };
}

export async function deleteWorkflow(id: string): Promise<void> {
  await erpRequest(workflowPath(id), { method: 'DELETE' });
}

export interface WorkflowRevision {
  readonly id: string;
  readonly version: string;
  readonly status: string;
  readonly summary: string;
  readonly createdAt: string;
  /** Who sent it, by id. */
  readonly submittedBy?: string | undefined;
  /** What people call them. */
  readonly submittedByName?: string | undefined;
  /** Whoever sent it closed it again before anybody decided. */
  readonly takenBack?: boolean | undefined;
  /** Who else approved it or sent it back. */
  readonly decidedByName?: string | undefined;
  /** Why it was sent back. */
  readonly rejectionReason?: string | undefined;
  /** What it keeps of the workflow: its name, description, steps and wires. */
  readonly content?: unknown;
}

export const PENDING_STATUS = 'pending_approval';

/** Who sent a version and who decided about it, as the server names them. */
export function revisionPeople(
  raw: Readonly<Record<string, unknown>>,
): Pick<WorkflowRevision, 'submittedBy' | 'submittedByName' | 'takenBack' | 'decidedByName'> {
  const sender = text(raw['submittedById']);
  const rejecter = text(raw['rejectedById']);
  const decider = rejecter || text(raw['approvedById']);
  const deciderName = text(raw[rejecter ? 'rejectedByName' : 'approvedByName']);
  return {
    ...(sender ? { submittedBy: sender } : {}),
    ...(text(raw['submittedByName']) ? { submittedByName: text(raw['submittedByName']) } : {}),
    ...(rejecter && rejecter === sender ? { takenBack: true } : {}),
    ...(deciderName && decider !== sender ? { decidedByName: deciderName } : {}),
  };
}

export function parseRevision(r: Readonly<Record<string, unknown>>): WorkflowRevision {
  return {
    id: text(r['id']),
    version: String(r['version'] ?? r['revisionNumber'] ?? text(r['id']).slice(0, 8)),
    status: text(r['status']) || 'saved',
    summary:
      text(r['changeSummary']) ||
      text(r['change_summary']) ||
      text(r['summary']) ||
      'Saved workflow version',
    createdAt: text(r['created_at']) || text(r['createdAt']),
    ...revisionPeople(r),
    ...(text(r['rejectionReason']) ? { rejectionReason: text(r['rejectionReason']) } : {}),
    content: r['content'],
  };
}

export const revisionsKey = (workflowId: string): string => `workflow:revisions:${workflowId}`;

export async function listWorkflowRevisions(
  id: string,
  signal?: AbortSignal,
): Promise<WorkflowRevision[]> {
  const raw = unwrapData<unknown>(await erpRequest(workflowPath(id, '/revisions'), { signal }));
  const list = Array.isArray(raw)
    ? (raw as Record<string, unknown>[])
    : objects<Record<string, unknown>>(record(raw)['revisions']);
  return list.map(parseRevision);
}

export type RevisionVerdict = 'approve' | 'reject' | 'withdraw';

/**
 * Approves the version that waits, which makes it the one that runs and answers
 * the workflow; or sends it back, or takes it back for whoever sent it.
 */
export async function decideWorkflowRevision(
  workflowId: string,
  revisionId: string,
  verdict: RevisionVerdict,
  reason = '',
): Promise<WorkflowDocument | null> {
  const answer = unwrapData(
    await erpRequest(
      workflowPath(workflowId, `/revisions/${encodeURIComponent(revisionId)}/${verdict}`),
      { method: 'POST', body: verdict === 'reject' ? { reason: reason.trim() } : {} },
    ),
  );
  return verdict === 'approve' ? parseWorkflowDocument(answer) : null;
}

/** Restores a revision into the draft; `version` is the updatedAt of the draft it replaces. */
export async function restoreWorkflowRevision(
  workflowId: string,
  revisionId: string,
  version: string,
): Promise<void> {
  await erpRequest(
    workflowPath(workflowId, `/revisions/${encodeURIComponent(revisionId)}/restore-draft`),
    { method: 'POST', body: { version } },
  );
}

export function isVersionConflict(err: unknown): boolean {
  return err instanceof ErpApiError && err.status === 409;
}

/** Whether two answers are about the same stored version: one of them may tell its moment in another time zone. */
export const sameVersion = (one: string, other: string): boolean =>
  one === other || Date.parse(one) === Date.parse(other);

/** Trigger settings the server reports by field, without the step's id. */
const TRIGGER_FIELDS: ReadonlySet<string> = new Set(['scheduleExpression', 'timezone']);

/**
 * The issues of a definition the server refused to save (422
 * `validation_failed`, `details.issues`), or null for any other failure. An
 * issue about the schedule names no step: it is the trigger's.
 */
export function rejectedIssues(err: unknown, triggerNodeId?: string): WorkflowIssue[] | null {
  if (!(err instanceof ErpApiError) || err.status !== 422) return null;
  const raw = objects<Record<string, unknown>>(record(err.details)['issues']);
  if (raw.length === 0) return null;
  return parseIssues(
    raw.map((issue) =>
      !text(issue['nodeId']) && triggerNodeId && TRIGGER_FIELDS.has(text(issue['field']))
        ? { ...issue, nodeId: triggerNodeId }
        : issue,
    ),
  );
}

export function errorMessage(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

export const WORKFLOWS_KEY = 'workflow:documents';
