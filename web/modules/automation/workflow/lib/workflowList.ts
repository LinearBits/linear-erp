import { sameRecordType } from '@erp/components/automationIndex';
import { entityNoun } from '@erp/kit/entity';
import { sortRowsBy } from '@erp/kit/sort';
import { matchTerms } from '@erp/kit/termSearch';
import type { AutomationCatalog } from './automationCatalog';
import { recordTypeOfWorkflow } from './recordTags';
import { runPresentation } from './runs';
import { startWords } from './startEvents';
import { MANUAL_EVENT } from './stepKinds';
import type { WorkflowSummary } from './workflowApi';

/** A workflow as the list shows it: what starts it, and the record and app it is about. */
export interface WorkflowRow extends WorkflowSummary {
  readonly starts: string;
  /** Empty for a workflow about no kind of record, or about any. */
  readonly recordType: string;
  /** The app of the record or of the event; empty for neither, or while the apps are not known. */
  readonly module: string;
  /** A version of it waits for somebody to approve it. */
  readonly waits: boolean;
}

export function workflowRows(
  workflows: readonly WorkflowSummary[],
  catalog: Pick<AutomationCatalog, 'entities' | 'triggers'> | undefined,
  waiting: readonly { readonly workflowId: string }[] = [],
): readonly WorkflowRow[] {
  const waits = new Set(waiting.map(({ workflowId }) => workflowId));
  const moduleOfRecord = new Map(
    catalog?.entities.map((entity) => [entity.type.toLowerCase(), entity.module]),
  );
  const moduleOfEvent = new Map(
    catalog?.triggers.map((trigger) => [trigger.eventName, trigger.module]),
  );
  return workflows.map((workflow) => {
    const recordType = recordTypeOfWorkflow(workflow);
    return {
      ...workflow,
      recordType,
      starts: startWords({
        event: workflow.trigger || MANUAL_EVENT,
        entityType: workflow.triggerEntityType,
      }),
      module:
        moduleOfRecord.get(recordType.toLowerCase()) ?? moduleOfEvent.get(workflow.trigger) ?? '',
      waits: waits.has(workflow.id),
    };
  });
}

/** The workflow list's state filter: every workflow, those on, those off, those whose last run failed. */
export type WorkflowStateFilter = 'all' | 'on' | 'off' | 'failing';

export function lastRunFailed({ lastRun }: Pick<WorkflowSummary, 'lastRun'>): boolean {
  return lastRun !== undefined && runPresentation(lastRun.status).phase === 'failed';
}

function inState(row: WorkflowSummary, state: WorkflowStateFilter): boolean {
  switch (state) {
    case 'on':
      return row.enabled;
    case 'off':
      return !row.enabled;
    case 'failing':
      return lastRunFailed(row);
    default:
      return true;
  }
}

export function workflowStateCounts(
  rows: readonly WorkflowSummary[],
): Readonly<Record<WorkflowStateFilter, number>> {
  let on = 0;
  let failing = 0;
  for (const row of rows) {
    if (row.enabled) on += 1;
    if (lastRunFailed(row)) failing += 1;
  }
  return { all: rows.length, on, off: rows.length - on, failing };
}

export interface WorkflowFilter {
  readonly query: string;
  readonly state: WorkflowStateFilter;
  /** A module code; empty for every app. */
  readonly module: string;
  /** A kind of record; empty for every one. */
  readonly recordType: string;
}

/** The workflows a filter lets through; the search reads names, what starts them and what they are about. */
export function filterWorkflows(
  rows: readonly WorkflowRow[],
  { query, state, module, recordType }: WorkflowFilter,
): WorkflowRow[] {
  const matches = matchTerms(query);
  return rows.filter(
    (row) =>
      inState(row, state) &&
      (!module || row.module === module) &&
      (!recordType || sameRecordType(row.recordType, recordType)) &&
      matches(row.name, row.description, row.starts, entityNoun(row.recordType)),
  );
}

/** A client-side order of the workflow list: by name or by last change, either way. */
export type WorkflowSort = 'name' | '-name' | 'updatedAt' | '-updatedAt';

export const WORKFLOW_SORTS: readonly WorkflowSort[] = ['name', '-name', 'updatedAt', '-updatedAt'];

export function isWorkflowSort(value: string | undefined): value is WorkflowSort {
  return (WORKFLOW_SORTS as readonly (string | undefined)[]).includes(value);
}

const SORT_KEYS = {
  name: (row: WorkflowRow) => row.name,
  updatedAt: (row: WorkflowRow) => Date.parse(row.updatedAt),
};

/** The rows in `sort` order (an unreadable change time last); without a sort, the server's order. */
export function sortWorkflows(
  rows: readonly WorkflowRow[],
  sort: WorkflowSort | '',
): readonly WorkflowRow[] {
  return sortRowsBy(rows, sort || undefined, SORT_KEYS);
}
