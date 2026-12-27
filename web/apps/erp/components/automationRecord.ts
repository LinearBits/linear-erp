import { humanize } from '@erp/kit/entity';
import { callErpFunction, erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { currentSelection } from '@erp-platform/api/session';
import { recordDecisions, tenantWorkflowPath } from './automationIndex';
import {
  decisionWords,
  outcomeWords,
  ruleName,
  runWords,
  versionWords,
  type DecisionWording,
  type RunWording,
} from './automationWords';

/** What rules decided about one record, and which workflows ran for it. */

const text = (value: unknown): string => (typeof value === 'string' ? value : '');

function rowsOf(raw: unknown, field: string): Record<string, unknown>[] {
  const list = raw && typeof raw === 'object' ? (raw as Record<string, unknown>)[field] : null;
  return Array.isArray(list)
    ? list.filter((row): row is Record<string, unknown> => !!row && typeof row === 'object')
    : [];
}

/** One stored run of a rule about a record (`GET logic-executions`). */
export interface RuleRun {
  readonly id: string;
  readonly key: string;
  readonly title: string;
  readonly when: string;
  readonly status: string;
  readonly output: unknown;
  readonly error: string;
  readonly at: string;
}

/** How many decisions about a record are read: the latest. */
export const RULE_RUNS_READ = 50;

export async function fetchRuleRuns(
  entity: string,
  recordId: string,
  signal?: AbortSignal,
): Promise<RuleRun[]> {
  const path = tenantWorkflowPath('/logic-executions');
  if (!path) return [];
  let raw: unknown;
  try {
    raw = unwrapData<unknown>(
      await erpRequest(path, {
        query: { entityType: entity, entityId: recordId, limit: RULE_RUNS_READ },
        signal,
      }),
    );
  } catch (err) {
    // The one bad request this can be: a type of record no rule decides about.
    if (err instanceof ErpApiError && err.status === 400) return [];
    throw err;
  }
  return rowsOf(raw, 'decisions')
    .map((row) => ({
      id: text(row['id']),
      key: text(row['logicKey']),
      title: text(row['title']),
      when: text(row['when']),
      status: text(row['status']),
      output: row['output'],
      error: text(row['error']),
      at: text(row['createdAt']),
    }))
    .filter((run) => run.key !== '');
}

export interface RuleDecision extends DecisionWording {
  readonly id: string;
  readonly key: string;
  readonly title: string;
  /** Where one of the company's own rules stands. */
  readonly when: string;
  /** Whose version decided, for a decision the record itself stores. */
  readonly version: string;
  readonly revision: number;
  readonly at: string;
}

const RAN: DecisionWording = { label: 'Ran', tone: 'default', detail: '' };

/**
 * What rules decided about a record, newest first: the runs the server keeps,
 * then what the record itself stores of rules that left no run. The record
 * keeps one decision per rule, the latest.
 */
export function ruleDecisions(
  runs: readonly RuleRun[],
  record: unknown,
  entity: string,
  labelOf: (field: string) => string = humanize,
): RuleDecision[] {
  const stored = new Map(recordDecisions(record).map((decision) => [decision.key, decision]));
  const decided = runs.map((run): RuleDecision => {
    const kept = stored.get(run.key);
    stored.delete(run.key);
    // The server keeps the answers of the company's own rules only; what a
    // built-in rule answered is known from the record, or not at all.
    const answered = run.when !== '' || run.status === 'error' || !!run.output;
    return {
      ...(answered
        ? decisionWords(run, labelOf)
        : kept
          ? { ...outcomeWords(kept.outcome), detail: '' }
          : RAN),
      id: run.id || `${run.key}:${run.at}`,
      key: run.key,
      title: run.title || ruleName(run.key, entity),
      when: run.when,
      version: kept ? versionWords(kept.source, kept.revision) : '',
      revision: kept?.revision ?? 0,
      at: run.at,
    };
  });
  for (const kept of stored.values()) {
    decided.push({
      ...outcomeWords(kept.outcome),
      detail: '',
      id: kept.key,
      key: kept.key,
      title: ruleName(kept.key, entity),
      when: '',
      version: versionWords(kept.source, kept.revision),
      revision: kept.revision,
      at: '',
    });
  }
  return decided;
}

export interface RecordRun extends RunWording {
  readonly id: string;
  readonly name: string;
  readonly error: string;
  /** What the run was about, for a list of runs of many records. */
  readonly about: string;
  readonly at: string;
}

export interface RecordRuns {
  readonly latest: readonly RecordRun[];
  /** How many there are in all. */
  readonly total: number;
}

const WORKFLOW_RUNS_READ = 12;

/** The latest workflow runs about a record, or about any record of its type (`GET executions`). */
export async function fetchRecordRuns(
  entity: string,
  recordId: string | undefined,
  signal?: AbortSignal,
): Promise<RecordRuns> {
  const path = tenantWorkflowPath('/executions');
  if (!path) return { latest: [], total: 0 };
  const raw = unwrapData<{ readonly meta?: { readonly total?: unknown } } | null>(
    await erpRequest(path, {
      query: { entityType: entity, entityId: recordId, size: WORKFLOW_RUNS_READ },
      signal,
    }),
  );
  const latest = rowsOf(raw, 'executions')
    .map((row) => ({
      ...runWords(row['status']),
      id: text(row['id']),
      name: text(row['workflowName']) || 'Workflow',
      error: text(row['error']),
      about: text(row['entityName']),
      at: text(row['startedAt']) || text(row['createdAt']),
    }))
    .filter((run) => run.id !== '');
  return { latest, total: Math.max(Number(raw?.meta?.total) || 0, latest.length) };
}

/**
 * Starts a workflow for a record (`executeWorkflow` validates `tenant_id` and
 * `company_id` in its body). A request the server answered without queuing a
 * run rejects with the server's reason.
 */
export async function startWorkflow(
  workflowId: string,
  entity: string,
  recordId: string,
  companyId: string | undefined,
): Promise<void> {
  const sel = currentSelection();
  if (!sel || !companyId) throw new Error('Open a company workspace first.');
  const result = await callErpFunction<{ Queued?: unknown; Errors?: unknown } | null>(
    'executeWorkflow',
    {
      tenant_id: sel.tenantId,
      company_id: companyId,
      workflow_id: workflowId,
      entity_type: entity,
      entity_id: recordId,
    },
  );
  if (result?.Queued === false) {
    const reasons = Array.isArray(result.Errors) ? result.Errors.filter(Boolean) : [];
    throw new Error(reasons.length ? String(reasons[0]) : 'The workflow did not start.');
  }
}
