import { useCallback, useId, useState } from 'react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpApiError } from '@erp-platform/api/http';
import { ensureReactFlowCssLoaded } from '@/shell/erpHostSeam';
import { errorMessage, getWorkflow, type WorkflowDocument } from '../lib/workflowApi';

type DocumentLoad =
  | { readonly status: 'loading' }
  | { readonly status: 'missing' }
  | { readonly status: 'error'; readonly message: string }
  | { readonly status: 'ready'; readonly doc: WorkflowDocument };

const LOADING = { status: 'loading' } as const;

export function useWorkflowDocument(workflowId: string, epoch: number) {
  const mountId = useId();
  const [attempt, setAttempt] = useState(0);
  const enabled = Boolean(workflowId) && epoch > 0;
  const resource = useErpResource<WorkflowDocument>(
    enabled ? `workflow:document:${workflowId}:${epoch}:${mountId}:${attempt}` : null,
    (signal) =>
      Promise.all([getWorkflow(workflowId, signal), ensureReactFlowCssLoaded()]).then(
        ([doc]) => doc,
      ),
  );
  const reload = useCallback(() => setAttempt((n) => n + 1), []);

  let load: DocumentLoad = LOADING;
  if (enabled && resource.data !== undefined && !resource.loading) {
    load = { status: 'ready', doc: resource.data };
  } else if (enabled && resource.error !== null) {
    load =
      resource.errorStatus === 404
        ? { status: 'missing' }
        : {
            status: 'error',
            message: errorMessage(
              new ErpApiError(resource.error, resource.errorStatus ?? 0),
              'Could not open this workflow.',
            ),
          };
  }

  return { load, attempt, reload };
}
