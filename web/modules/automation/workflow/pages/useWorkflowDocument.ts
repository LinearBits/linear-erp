import { useCallback, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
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
  const { queryClient } = useAppRuntime();
  const [attempt, setAttempt] = useState(0);
  const enabled = Boolean(workflowId) && epoch > 0;
  const query = useQuery(
    {
      queryKey: ['erp', 'workflow', 'document', workflowId, epoch, attempt],
      queryFn: ({ signal }) =>
        Promise.all([getWorkflow(workflowId, signal), ensureReactFlowCssLoaded()]).then(
          ([doc]) => doc,
        ),
      enabled,
      ...LIVE_QUERY,
    },
    queryClient,
  );
  const reload = useCallback(() => setAttempt((n) => n + 1), []);

  let load: DocumentLoad = LOADING;
  if (enabled && query.isSuccess) {
    load = { status: 'ready', doc: query.data };
  } else if (enabled && query.isError) {
    const err = query.error;
    load =
      err instanceof ErpApiError && err.status === 404
        ? { status: 'missing' }
        : { status: 'error', message: errorMessage(err, 'Could not open this workflow.') };
  }

  return { load, attempt, reload };
}
