import { useCallback, useEffect, useState } from 'react';
import { ErpApiError } from '@erp-platform/api/http';
import { ensureReactFlowCssLoaded } from '@/styles/ensureWorkspaceCss';
import { errorMessage, getWorkflow, type WorkflowDocument } from '../lib/workflowApi';

type DocumentLoad =
  | { readonly status: 'loading' }
  | { readonly status: 'missing' }
  | { readonly status: 'error'; readonly message: string }
  | { readonly status: 'ready'; readonly doc: WorkflowDocument };

const LOADING = { status: 'loading' } as const;

export function useWorkflowDocument(workflowId: string, epoch: number) {
  const [attempt, setAttempt] = useState(0);
  const key = JSON.stringify([workflowId, epoch, attempt]);
  const [snapshot, setSnapshot] = useState<{ readonly key: string; readonly load: DocumentLoad }>({
    key,
    load: LOADING,
  });
  const reload = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    setSnapshot({ key, load: LOADING });
    if (!workflowId || epoch === 0) return;
    const controller = new AbortController();
    Promise.all([getWorkflow(workflowId, controller.signal), ensureReactFlowCssLoaded()]).then(
      ([doc]) => {
        if (!controller.signal.aborted) setSnapshot({ key, load: { status: 'ready', doc } });
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const load: DocumentLoad =
          err instanceof ErpApiError && err.status === 404
            ? { status: 'missing' }
            : { status: 'error', message: errorMessage(err, 'Could not open this workflow.') };
        setSnapshot({ key, load });
      },
    );
    return () => controller.abort();
  }, [workflowId, epoch, key]);

  return { load: snapshot.key === key ? snapshot.load : LOADING, attempt, reload };
}
