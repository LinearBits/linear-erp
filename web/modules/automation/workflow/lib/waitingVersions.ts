import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { objects, record, text } from './value';
import { parseRevision, tenantPath, WORKFLOWS_KEY, type WorkflowRevision } from './workflowApi';

/** The version of a workflow that waits for a second person. What runs keeps running until then. */
export interface WaitingWorkflow {
  readonly workflowId: string;
  readonly name: string;
  readonly revision: WorkflowRevision;
}

export const WAITING_WORKFLOWS_KEY = `${WORKFLOWS_KEY}:waiting`;

/** `GET /workflows/revisions/pending`: of the workflows this person may open. */
export async function listWaitingWorkflows(signal?: AbortSignal): Promise<WaitingWorkflow[]> {
  const answer = record(
    unwrapData(await erpRequest(tenantPath('/workflows/revisions/pending'), { signal })),
  );
  return objects<Record<string, unknown>>(answer['revisions'])
    .map((raw) => ({
      workflowId: text(raw['resourceId']),
      name: text(record(raw['content'])['name']).trim() || 'Untitled workflow',
      revision: parseRevision(raw),
    }))
    .filter(({ workflowId, revision }) => workflowId !== '' && revision.id !== '');
}
