import { callErpFunction, erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { readRuleAsker, type RuleAsker } from '@erp/components/automationRecord';
import type { AutomationChangeEvent } from '@erp/hooks/automationSync';
import {
  readLogicCatalog,
  readLogicTemplates,
  type LogicRule,
  type LogicTemplate,
} from './logicCatalog';
import { finiteNumber, objects, record, text } from './value';
import { revisionPeople, tenantPath, type WorkflowRevision } from './workflowApi';

/**
 * The calls behind the business rules (`/logic/{key}/…`, `/decision-tables/{id}/…`):
 * the catalog, decision tables, the steps around them, trying a rule out and
 * running it, checking, publishing, versions, starter templates, and the
 * company's rule switches. Readers are tolerant: a wrong shape reads as empty.
 */

export const LOGIC_KEY = 'workflow:logic:';
export const LOGIC_CATALOG_KEY = `${LOGIC_KEY}catalog`;
export const LOGIC_TEMPLATES_KEY = `${LOGIC_KEY}templates`;
export const DECISION_TABLES_ALL_KEY = `${LOGIC_KEY}decision-tables`;

/** For `useAutomationChangeSync` on a page about rules: reads them again when one changed elsewhere. */
export function refreshRules({ kind }: AutomationChangeEvent): void {
  if (kind === 'logic' || kind === 'decision_table' || kind === 'module') {
    invalidateErpResources(LOGIC_KEY);
  }
}

export const logicRevisionsKey = (ruleKey: string) => `${LOGIC_KEY}revisions:${ruleKey}`;
export const logicExecutionsKey = (ruleKey: string) => `${LOGIC_KEY}executions:${ruleKey}`;

export interface LogicExecutionRow {
  readonly id: string;
  readonly logicKey: string;
  readonly status: string;
  readonly input: unknown;
  readonly output: unknown;
  readonly error: string;
  readonly trace: unknown;
  readonly durationMs: number | null;
  readonly createdAt: string;
  /** The record it was asked about; empty when it was about none. */
  readonly entityType: string;
  readonly entityId: string;
  readonly askedBy: RuleAsker | null;
}

export interface DecisionTableColumn {
  readonly field: string;
  readonly name: string;
}

export interface CompanyDecisionTableSummary {
  readonly id: string;
  readonly logicKey: string;
  readonly name: string;
  readonly description: string;
  readonly draftStatus: string;
  readonly published: boolean;
  readonly hasUnpublishedChanges: boolean;
  readonly isCustom: boolean;
  readonly publishedRevisionId: string;
  readonly version: number | null;
  readonly inputs: readonly DecisionTableColumn[];
  readonly outputs: readonly DecisionTableColumn[];
  readonly updatedAt: string;
}

export interface LintIssue {
  readonly code: string;
  readonly severity: 'error' | 'warning';
  readonly table: string;
  readonly row: number;
  readonly message: string;
}

export interface ValidationCheck {
  readonly id: string;
  readonly label: string;
  readonly status: 'pass' | 'warn' | 'fail' | 'skip';
  readonly detail: string;
  readonly issues: readonly LintIssue[];
}

export interface ValidationReport {
  readonly valid: boolean;
  readonly checks: readonly ValidationCheck[];
  readonly issues: readonly LintIssue[];
}

/**
 * Where a table's draft stands against the copy production evaluates: the
 * same (`published`), edited since it was published (`changed`), or never
 * published (`draft`).
 */
export type DecisionTableState = 'published' | 'changed' | 'draft';

export interface DecisionTableRow {
  readonly id: string;
  readonly name: string;
  readonly content: unknown;
  readonly state: DecisionTableState;
  /** The stored version an update names, so a table changed elsewhere answers 409. */
  readonly version: number | null;
}

function tableState(row: Readonly<Record<string, unknown>>): DecisionTableState {
  if (text(row['publishedRevisionId']) === '') return 'draft';
  return text(row['draftStatus']) === 'published' ? 'published' : 'changed';
}

export type EvaluateMode = 'simulate' | 'execute';

const rulePath = (ruleKey: string, tail = '') =>
  tenantPath(`/logic/${encodeURIComponent(ruleKey)}${tail}`);
const tablePath = (tableId: string) =>
  tenantPath(`/decision-tables/${encodeURIComponent(tableId)}`);

/** A rule's decision tables, from `{ decisionTables: [...] }` or a bare list. */
export function parseDecisionTables(raw: unknown): DecisionTableRow[] {
  const list = Array.isArray(raw) ? raw : record(raw)['decisionTables'];
  return objects<Record<string, unknown>>(list).map((row) => ({
    id: text(row['id']),
    name: text(row['name']),
    content: row['content'],
    state: tableState(row),
    version: finiteNumber(row['version']),
  }));
}

function parseColumns(raw: unknown): DecisionTableColumn[] {
  return objects<Record<string, unknown>>(raw)
    .map((col) => ({ field: text(col['field']), name: text(col['name']) }))
    .filter((col) => col.field !== '');
}

/** Company-wide decision table summaries (`GET /decision-tables`) for workflow pickers. */
export function parseCompanyDecisionTables(raw: unknown): CompanyDecisionTableSummary[] {
  const list = Array.isArray(raw) ? raw : record(raw)['decisionTables'];
  return objects<Record<string, unknown>>(list)
    .map((row) => {
      const logicKey = text(row['logicKey']);
      return {
        id: text(row['id']),
        logicKey,
        name: text(row['name']) || logicKey,
        description: text(row['description']),
        draftStatus: text(row['draftStatus']) || 'draft',
        published: row['published'] === true,
        hasUnpublishedChanges: row['hasUnpublishedChanges'] === true,
        isCustom: row['isCustom'] === true || logicKey.startsWith('custom.'),
        publishedRevisionId: text(row['publishedRevisionId']),
        version: finiteNumber(row['version']),
        inputs: parseColumns(row['inputs']),
        outputs: parseColumns(row['outputs']),
        updatedAt: text(row['updatedAt']),
      };
    })
    .filter((row) => row.id !== '');
}

/** Parses `GET /logic/{key}/validate` including structured `LintTable` diagnostics. */
export function parseValidationReport(raw: unknown): ValidationReport {
  if (typeof raw === 'boolean') return { valid: raw, checks: [], issues: [] };
  const body = record(raw);
  const checks: ValidationCheck[] = objects<Record<string, unknown>>(body['checks']).map((c) => {
    const rawStatus = text(c['status']);
    const status: ValidationCheck['status'] =
      rawStatus === 'pass' || rawStatus === 'warn' || rawStatus === 'fail' || rawStatus === 'skip'
        ? rawStatus
        : 'pass';
    const issues: LintIssue[] = objects<Record<string, unknown>>(c['issues']).map((item) => ({
      code: text(item['code']),
      severity: text(item['severity']) === 'error' ? 'error' : 'warning',
      table: text(item['table']),
      row: finiteNumber(item['row']) ?? 0,
      message: text(item['message']),
    }));
    return {
      id: text(c['id']),
      label: text(c['label']),
      status,
      detail: text(c['detail']),
      issues,
    };
  });
  const issues = checks.flatMap((c) => c.issues);
  return { valid: body['valid'] !== false, checks, issues };
}

/** What was stored for a version when nobody said what they changed. */
const NOTHING_SAID: ReadonlySet<string> = new Set([
  'Submit logic bundle for approval',
  'Published from ERP Logic Studio',
  'Live restore requested from ERP Logic Studio',
]);

/** What somebody wrote about their change; empty when they wrote nothing. */
export const saidSummary = (summary: string): string => (NOTHING_SAID.has(summary) ? '' : summary);

/** A rule's revisions, from a bare list or `{ revisions: [...] }`. */
export function parseLogicRevisions(raw: unknown): WorkflowRevision[] {
  const list = Array.isArray(raw)
    ? objects<Record<string, unknown>>(raw)
    : objects<Record<string, unknown>>(record(raw)['revisions']);
  return list.map((rev) => {
    const id = text(rev['id']);
    const version = rev['version'] ?? rev['revisionNumber'];
    return {
      id,
      version:
        typeof version === 'number' || typeof version === 'string'
          ? String(version)
          : id.slice(0, 8),
      status: text(rev['status']) || 'revision',
      summary: saidSummary(
        text(rev['changeSummary']) || text(rev['change_summary']) || text(rev['summary']),
      ),
      createdAt: text(rev['createdAt']) || text(rev['created_at']),
      submittedBy: text(rev['createdById']) || undefined,
      ...revisionPeople(rev),
      rejectionReason: text(rev['rejectionReason']) || undefined,
      ...(rev['content'] !== undefined ? { content: rev['content'] } : {}),
    };
  });
}

/** Recent executions for one rule, from `{ executions: [...] }` or a bare list. */
export function parseLogicExecutions(raw: unknown): LogicExecutionRow[] {
  const list = Array.isArray(raw)
    ? objects<Record<string, unknown>>(raw)
    : objects<Record<string, unknown>>(record(raw)['executions']);
  return list
    .map((row) => ({
      id: text(row['id']),
      logicKey: text(row['logicKey']),
      status: text(row['status']) || 'completed',
      input: row['input'],
      output: row['output'],
      error: text(row['error']),
      trace: row['trace'],
      durationMs: finiteNumber(row['durationMs']),
      createdAt: text(row['createdAt']) || text(row['created_at']),
      entityType: text(row['entityType']),
      entityId: text(row['entityId']),
      askedBy: readRuleAsker(row['askedBy']),
    }))
    .filter((row) => row.id !== '');
}

export async function fetchLogicCatalog(signal?: AbortSignal): Promise<LogicRule[]> {
  return readLogicCatalog(unwrapData(await erpRequest(tenantPath('/logic/catalog'), { signal })));
}

export async function fetchLogicTemplates(signal?: AbortSignal): Promise<LogicTemplate[]> {
  return readLogicTemplates(
    unwrapData(await erpRequest(tenantPath('/logic/templates'), { signal })),
  );
}

export async function fetchCompanyDecisionTables(
  signal?: AbortSignal,
): Promise<CompanyDecisionTableSummary[]> {
  return parseCompanyDecisionTables(
    unwrapData<unknown>(await erpRequest(tenantPath('/decision-tables'), { signal })),
  );
}

export async function listLogicRevisions(
  ruleKey: string,
  signal?: AbortSignal,
): Promise<WorkflowRevision[]> {
  return parseLogicRevisions(
    unwrapData<unknown>(await erpRequest(rulePath(ruleKey, '/revisions'), { signal })),
  );
}

export async function listLogicExecutions(
  ruleKey: string,
  limit = 25,
  signal?: AbortSignal,
): Promise<LogicExecutionRow[]> {
  return parseLogicExecutions(
    unwrapData<unknown>(
      await erpRequest(rulePath(ruleKey, `/executions?limit=${limit}`), { signal }),
    ),
  );
}

/** `POST /logic/{key}/simulate` (what is saved, as a try) or `/execute` (what is in use, for real: the run is kept). */
export async function evaluateRule(
  ruleKey: string,
  mode: EvaluateMode,
  input: Record<string, unknown>,
): Promise<unknown> {
  return unwrapData<unknown>(
    await erpRequest(rulePath(ruleKey, `/${mode}`), {
      method: 'POST',
      body: { input },
      read: mode === 'simulate',
    }),
  );
}

/** `GET /logic/{key}/validate`: what would stop the saved rule from being published. */
export async function validateRule(ruleKey: string): Promise<ValidationReport> {
  return parseValidationReport(
    unwrapData<unknown>(await erpRequest(rulePath(ruleKey, '/validate'))),
  );
}

/**
 * Publishes the rule's draft. With the workspace's approval gate on, the
 * revision waits for a second reviewer instead of going live: `pending`.
 */
export async function publishRule(
  ruleKey: string,
  changeSummary = '',
): Promise<'published' | 'pending'> {
  const answer = record(
    unwrapData<unknown>(
      await erpRequest(rulePath(ruleKey, '/publish'), {
        method: 'POST',
        body: { changeSummary: changeSummary.trim() },
      }),
    ),
  );
  return text(record(answer['revision'])['status']) === 'pending_approval'
    ? 'pending'
    : 'published';
}

/** A table as stored by a save: its id and the version the next update names. */
export interface SavedDecisionTable {
  readonly id: string;
  readonly version: number | null;
}

/**
 * Updates the table when `tableId` is set, otherwise creates one. An update
 * sends the `version` it is based on: a table changed since answers 409
 * instead of being overwritten.
 */
export async function saveDecisionTable(
  ruleKey: string,
  tableId: string,
  name: string,
  content: unknown,
  version: number | null = null,
): Promise<SavedDecisionTable> {
  const saved = record(
    unwrapData<unknown>(
      tableId
        ? await erpRequest(tablePath(tableId), {
            method: 'PUT',
            body: { name, content, ...(version === null ? {} : { version }) },
          })
        : await erpRequest(rulePath(ruleKey, '/decision-tables'), {
            method: 'POST',
            body: { name, content },
          }),
    ),
  );
  return { id: text(saved['id']) || tableId, version: finiteNumber(saved['version']) };
}

/**
 * `PUT /logic/{key}/graph`: the steps of the rule's draft. `version` is the one
 * they were read with; steps changed since answer 409.
 */
export async function saveRuleSteps(
  ruleKey: string,
  graph: unknown,
  version: string,
): Promise<void> {
  await erpRequest(rulePath(ruleKey, '/graph'), { method: 'PUT', body: { graph, version } });
}

/** Puts the standard steps back into the draft, but for the ones to leave out. The rule's table stays. */
export async function restoreRuleSteps(
  ruleKey: string,
  leaveOut: readonly string[],
  version: string,
): Promise<void> {
  await erpRequest(rulePath(ruleKey, '/steps/reset'), {
    method: 'POST',
    body: { leaveOut, version },
  });
}

export async function deleteDecisionTable(tableId: string): Promise<void> {
  await erpRequest(tablePath(tableId), { method: 'DELETE' });
}

/**
 * `POST /logic/{key}/decision-tables/evaluate`: a decision document that is
 * not saved, evaluated with its trace (nothing is stored).
 */
export async function evaluateDecisionDraft(
  ruleKey: string,
  content: unknown,
  input: Record<string, unknown>,
): Promise<unknown> {
  return unwrapData<unknown>(
    await erpRequest(rulePath(ruleKey, '/decision-tables/evaluate'), {
      method: 'POST',
      body: { content, input },
      read: true,
    }),
  );
}

export async function restoreLogicRevision(ruleKey: string, revisionId: string): Promise<void> {
  await erpRequest(
    rulePath(ruleKey, `/revisions/${encodeURIComponent(revisionId)}/restore-draft`),
    { method: 'POST', body: {} },
  );
}

export async function requestLogicLiveRestore(
  ruleKey: string,
  revisionId: string,
  changeSummary: string,
): Promise<void> {
  await erpRequest(
    rulePath(ruleKey, `/revisions/${encodeURIComponent(revisionId)}/request-live-restore`),
    { method: 'POST', body: { changeSummary } },
  );
}

export async function installLogicTemplate(templateId: string): Promise<void> {
  await erpRequest(tenantPath(`/logic/templates/${encodeURIComponent(templateId)}/install`), {
    method: 'POST',
    body: {},
  });
}

/** `POST /logic/{key}/templates`: the rule's tables and definition under a name of their own. */
export async function saveLogicTemplate(
  ruleKey: string,
  name: string,
  description: string,
): Promise<void> {
  await erpRequest(rulePath(ruleKey, '/templates'), {
    method: 'POST',
    body: { name: name.trim(), description: description.trim(), tags: [] },
  });
}

/** `PATCH /logic/templates/{id}`: renames a company-saved rule template. */
export async function renameLogicTemplate(
  templateId: string,
  name: string,
  description?: string,
): Promise<void> {
  await erpRequest(tenantPath(`/logic/templates/${encodeURIComponent(templateId)}`), {
    method: 'PATCH',
    body: {
      name: name.trim(),
      ...(description !== undefined ? { description: description.trim() } : {}),
    },
  });
}

/** `DELETE /logic/templates/{id}`: deletes a company-saved rule template. */
export async function deleteLogicTemplate(templateId: string): Promise<void> {
  await erpRequest(tenantPath(`/logic/templates/${encodeURIComponent(templateId)}`), {
    method: 'DELETE',
  });
}

/** Has a rule asked, or not. `flag` is the setting its switch is kept in. */
export async function setRuleSwitch(flag: string, on: boolean): Promise<void> {
  await callErpFunction('setWorkflowRuleSwitches', { [flag]: on });
}
