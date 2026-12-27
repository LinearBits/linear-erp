import { newWorkflowPath, workflowDesignerPath } from '@erp/components/automationPaths';
import { erpModulePath } from '@erp/erpPaths';

/** The run history, for one kind of record, one record, or one workflow. */
export function runsPath(
  only: {
    readonly record?: string | undefined;
    readonly id?: string | undefined;
    readonly workflow?: string | undefined;
    readonly status?: string | undefined;
  } = {},
): string {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries(only)) if (value) query.set(name, value);
  const search = query.toString();
  return `${erpModulePath('workflow', 'executions')}${search ? `?${search}` : ''}`;
}

/** The designer, opened on one step of the workflow. */
export const workflowStepPath = (workflowId: string, stepId: string): string =>
  `${workflowDesignerPath(workflowId)}?${new URLSearchParams({ step: stepId }).toString()}`;

/** Where a new workflow starts with its record and its event chosen; no record for an event about none. */
export const newWorkflowOnPath = (recordType: string, event: string): string =>
  `${newWorkflowPath(recordType || '1')}&${new URLSearchParams({ on: event }).toString()}`;

/** What acts by itself in every app, opened on one kind of record. */
export const connectionsPath = (recordType = ''): string =>
  `${erpModulePath('workflow', 'connections')}${
    recordType ? `?${new URLSearchParams({ record: recordType }).toString()}` : ''
  }`;
