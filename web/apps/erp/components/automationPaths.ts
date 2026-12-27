import { erpModulePath } from '@erp/erpPaths';

/** Where a rule opens in the Rules Studio, on one of its tabs. */
export function ruleStudioPath(
  key: string,
  tab?: 'tables' | 'simulator' | 'revisions' | 'executions',
): string {
  const query = new URLSearchParams({ rule: key });
  if (tab) query.set('tab', tab);
  return `${erpModulePath('workflow', 'logic-studio')}?${query.toString()}`;
}

/** Where the Rules Studio starts a rule of the company's own, before a place from `fetchRulePlaces`. */
export const newRulePath = (placeKey: string): string =>
  `${erpModulePath('workflow', 'logic-studio')}?${new URLSearchParams({ new: placeKey }).toString()}`;

/** Where a workflow opens in its designer. */
export const workflowDesignerPath = (id: string): string =>
  erpModulePath('workflow', `canvas/${encodeURIComponent(id)}`);

/** Where a new workflow about records of `entity` starts. */
export const newWorkflowPath = (entity: string): string =>
  `${erpModulePath('workflow')}?${new URLSearchParams({ new: entity }).toString()}`;

/** The runs about every record of `entity`, or about one of them. */
export function workflowRunsPath(entity: string, recordId?: string): string {
  const query = new URLSearchParams({ record: entity });
  if (recordId) query.set('id', recordId);
  return `${erpModulePath('workflow', 'executions')}?${query.toString()}`;
}

/** Where a run opens, step by step. */
export const workflowRunPath = (runId: string): string =>
  erpModulePath('workflow', `executions/${encodeURIComponent(runId)}`);
