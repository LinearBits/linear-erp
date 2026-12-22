import { erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { currentSelection } from '@erp-platform/api/session';
import type { BackendEdge, BackendGraph, BackendNode } from './types';
import { objects, record, text } from './value';

/**
 * The ERP workflow API (`backend/erp/internal/modules/workflow/adapters`):
 * every route is under `/api/v1/workflow/tenants/{tenantId}` and answers in
 * the `{ data }` envelope. Writes send `version` (the `updatedAt` they are
 * based on); a workflow changed since answers 409.
 */

export interface WorkflowIssue {
  readonly nodeId?: string | undefined;
  readonly severity: string;
  readonly message: string;
}

export interface WorkflowSummary {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly enabled: boolean;
  readonly status?: string | undefined;
  readonly publishedRevisionId?: string | undefined;
  readonly trigger: string;
  readonly updatedAt: string;
  readonly canChange: boolean;
  /** Owners and workflow managers share; an editor collaborator changes but does not share. */
  readonly canShare: boolean;
  readonly lastRunStatus?: string | undefined;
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
  }));
}

function parseWorkflowSummary(value: unknown): WorkflowSummary | null {
  const row = record(value);
  const id = text(row['id']);
  if (!id) return null;
  const lastRun = record(row['lastRun']);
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
    updatedAt: text(row['updatedAt']),
    canChange: row['canChange'] !== false,
    canShare: row['canShare'] !== false,
    ...(text(lastRun['status']) ? { lastRunStatus: text(lastRun['status']) } : {}),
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
export async function createWorkflow(name: string, graph: BackendGraph): Promise<WorkflowDocument> {
  const body = {
    name,
    description: '',
    kind: 'workflow',
    trigger: 'manual',
    runtime: 'worker',
    nodes: graph.nodes,
    edges: graph.edges,
    ...(graph.view ? { view: graph.view } : {}),
  };
  return parseWorkflowDocument(
    unwrapData(await erpRequest(tenantPath('/workflows'), { method: 'POST', body })),
  );
}

/** `PUT /workflows/{id}`: the trigger column follows the graph on the server. */
export async function saveWorkflow(
  id: string,
  change: { readonly name: string; readonly version: string } & BackendGraph,
): Promise<WorkflowDocument> {
  const body = {
    name: change.name,
    version: change.version,
    nodes: change.nodes,
    edges: change.edges,
    ...(change.view ? { view: change.view } : {}),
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

export async function deleteWorkflow(id: string): Promise<void> {
  await erpRequest(workflowPath(id), { method: 'DELETE' });
}

export interface WorkflowRevision {
  readonly id: string;
  readonly version: string;
  readonly status: string;
  readonly summary: string;
  readonly createdAt: string;
  readonly content?: unknown;
}

export async function listWorkflowRevisions(
  id: string,
  signal?: AbortSignal,
): Promise<WorkflowRevision[]> {
  const raw = unwrapData<unknown>(await erpRequest(workflowPath(id, '/revisions'), { signal }));
  const list = Array.isArray(raw)
    ? (raw as Record<string, unknown>[])
    : objects<Record<string, unknown>>(record(raw)['revisions']);
  return list.map((r) => ({
    id: text(r['id']),
    version: String(r['version'] ?? r['revisionNumber'] ?? text(r['id']).slice(0, 8)),
    status: text(r['status']) || 'saved',
    summary:
      text(r['changeSummary']) ||
      text(r['change_summary']) ||
      text(r['summary']) ||
      'Saved workflow version',
    createdAt: text(r['created_at']) || text(r['createdAt']),
  }));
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
