import { describe, expect, it } from 'vitest';
import type { WorkflowSummary } from './workflowApi';
import {
  filterWorkflows,
  isWorkflowSort,
  lastRunFailed,
  sortWorkflows,
  workflowStateCounts,
} from './workflowList';

const row = (patch: Partial<WorkflowSummary> & Pick<WorkflowSummary, 'id'>): WorkflowSummary => ({
  name: patch.id,
  description: '',
  enabled: false,
  trigger: 'manual',
  updatedAt: '',
  canChange: true,
  canShare: true,
  ...patch,
});

const rows = [
  row({ id: 'invoice-reminders', enabled: true, lastRunStatus: 'completed' }),
  row({ id: 'stock-alerts', enabled: true, lastRunStatus: 'error', description: 'Warehouse' }),
  row({ id: 'payroll-close', lastRunStatus: 'exhausted' }),
  row({ id: 'welcome-mail' }),
];

describe('lastRunFailed', () => {
  it('is true only for a failed last run', () => {
    expect(rows.map(lastRunFailed)).toEqual([false, true, true, false]);
  });
});

describe('workflowStateCounts', () => {
  it('counts every state', () => {
    expect(workflowStateCounts(rows)).toEqual({ all: 4, on: 2, off: 2, failing: 2 });
    expect(workflowStateCounts([])).toEqual({ all: 0, on: 0, off: 0, failing: 0 });
  });
});

describe('filterWorkflows', () => {
  const ids = (list: readonly WorkflowSummary[]) => list.map((r) => r.id);

  it('narrows by state', () => {
    expect(ids(filterWorkflows(rows, '', 'all'))).toHaveLength(4);
    expect(ids(filterWorkflows(rows, '', 'on'))).toEqual(['invoice-reminders', 'stock-alerts']);
    expect(ids(filterWorkflows(rows, '', 'off'))).toEqual(['payroll-close', 'welcome-mail']);
    expect(ids(filterWorkflows(rows, '', 'failing'))).toEqual(['stock-alerts', 'payroll-close']);
    expect(ids(filterWorkflows(rows, 'warehouse  STOCK', 'failing'))).toEqual(['stock-alerts']);
    expect(ids(filterWorkflows(rows, 'warehouse  STOCK', 'off'))).toEqual([]);
  });

  it('searches name and description, case-insensitively, within the state', () => {
    expect(ids(filterWorkflows(rows, '  WAREHOUSE ', 'all'))).toEqual(['stock-alerts']);
    expect(ids(filterWorkflows(rows, 'payroll', 'on'))).toEqual([]);
  });
});

describe('sorting the workflow list', () => {
  const dated = [
    row({ id: 'b', name: 'Beta 10', updatedAt: '2026-11-02T00:00:00Z' }),
    row({ id: 'a', name: 'alpha', updatedAt: '2026-11-03T00:00:00Z' }),
    row({ id: 'c', name: 'Beta 9', updatedAt: '2026-11-01T00:00:00Z' }),
  ];
  const ids = (list: readonly WorkflowSummary[]) => list.map((w) => w.id);

  it('keeps the server order without a sort', () => {
    expect(sortWorkflows(dated, '')).toBe(dated);
  });

  it('orders names alphabetically, ignoring case and reading numbers as numbers', () => {
    expect(ids(sortWorkflows(dated, 'name'))).toEqual(['a', 'c', 'b']);
    expect(ids(sortWorkflows(dated, '-name'))).toEqual(['b', 'c', 'a']);
  });

  it('orders by the last change', () => {
    expect(ids(sortWorkflows(dated, 'updatedAt'))).toEqual(['c', 'b', 'a']);
    expect(ids(sortWorkflows(dated, '-updatedAt'))).toEqual(['a', 'b', 'c']);
  });

  it('puts a workflow without a readable change time last, either way', () => {
    const undated = [row({ id: 'x', updatedAt: '' }), ...dated];
    expect(ids(sortWorkflows(undated, 'updatedAt'))).toEqual(['c', 'b', 'a', 'x']);
    expect(ids(sortWorkflows(undated, '-updatedAt'))).toEqual(['a', 'b', 'c', 'x']);
  });

  it('knows which sorts exist', () => {
    expect(isWorkflowSort('-name')).toBe(true);
    expect(isWorkflowSort('trigger')).toBe(false);
    expect(isWorkflowSort(undefined)).toBe(false);
  });
});
