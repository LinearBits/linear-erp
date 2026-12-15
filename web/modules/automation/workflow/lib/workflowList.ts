import { sortRowsBy } from '@erp/kit/sort';
import { runPresentation } from './runs';
import type { WorkflowSummary } from './workflowApi';

/** The workflow list's state filter: every workflow, those on, those off, those whose last run failed. */
export type WorkflowStateFilter = 'all' | 'on' | 'off' | 'failing';

export function lastRunFailed(row: WorkflowSummary): boolean {
  return Boolean(row.lastRunStatus) && runPresentation(row.lastRunStatus).phase === 'failed';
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

/** Workflows in a state whose name or description contains the search. */
export function filterWorkflows(
  rows: readonly WorkflowSummary[],
  query: string,
  state: WorkflowStateFilter,
): WorkflowSummary[] {
  const needle = query.trim().toLowerCase();
  return rows.filter(
    (row) =>
      inState(row, state) &&
      (!needle || `${row.name} ${row.description}`.toLowerCase().includes(needle)),
  );
}

/** A client-side order of the workflow list: by name or by last change, either way. */
export type WorkflowSort = 'name' | '-name' | 'updatedAt' | '-updatedAt';

export const WORKFLOW_SORTS: readonly WorkflowSort[] = ['name', '-name', 'updatedAt', '-updatedAt'];

export function isWorkflowSort(value: string | undefined): value is WorkflowSort {
  return (WORKFLOW_SORTS as readonly (string | undefined)[]).includes(value);
}

const SORT_KEYS = {
  name: (row: WorkflowSummary) => row.name,
  updatedAt: (row: WorkflowSummary) => Date.parse(row.updatedAt),
};

/** The rows in `sort` order (an unreadable change time last); without a sort, the server's order. */
export function sortWorkflows(
  rows: readonly WorkflowSummary[],
  sort: WorkflowSort | '',
): readonly WorkflowSummary[] {
  return sortRowsBy(rows, sort || undefined, SORT_KEYS);
}
