import { useCallback, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import {
  getRun,
  runKey,
  runPresentation,
  runUnreadable,
  RUNS_KEY,
  startTestRun,
} from '../lib/runs';
import { errorMessage } from '../lib/workflowApi';
import { usePolling } from '../components/usePolling';

const TEST_POLL_MS = 1500;

/** The designer's latest test run: started on demand, polled while it moves, closed by the viewer. */
export function useTestRun(workflowId: string) {
  const toast = useToast();
  const [runId, setRunId] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
  const [now, setNow] = useState(() => Date.now());

  const resource = useErpResource(runId ? runKey(runId) : null, (signal) =>
    getRun(runId ?? '', signal),
  );
  const run = runId ? resource.data : undefined;
  const live = run ? runPresentation(run.status).live : runId !== null;
  const { reload } = resource;
  const poll = useCallback(() => {
    setNow(Date.now());
    reload();
  }, [reload]);
  usePolling(runId !== null && live && !runUnreadable(resource.error), poll, TEST_POLL_MS);

  /** Starts a run once `prepare` (saving first) says the saved version is ready. */
  const start = useCallback(
    async (prepare: () => Promise<boolean>) => {
      setStarting(true);
      try {
        if (!(await prepare())) return;
        const started = await startTestRun(workflowId);
        invalidateErpResources(RUNS_KEY);
        setNow(Date.now());
        setRunId(started.id);
      } catch (err) {
        toast.push(errorMessage(err, 'Could not start a test run.'), 'error');
      } finally {
        setStarting(false);
      }
    },
    [toast, workflowId],
  );

  const close = useCallback(() => setRunId(null), []);

  return { runId, run, error: resource.error, now, starting, start, close } as const;
}
