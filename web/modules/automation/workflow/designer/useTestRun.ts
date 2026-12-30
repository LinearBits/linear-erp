import { useCallback, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { getRun, runKey, runPresentation, RUNS_KEY, startTestRun } from '../lib/runs';
import type { RunStart } from '../lib/runSubject';
import { errorMessage } from '../lib/workflowApi';
import { usePolling, WAITING_POLL_MS } from '../components/usePolling';

const TEST_POLL_MS = 1500;

/** The designer's latest test run: started on demand, polled while it moves, closed by the viewer. */
export function useTestRun(workflowId: string) {
  const toast = useToast();
  const [runId, setRunId] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
  const startingRef = useRef(false);
  const [now, setNow] = useState(() => Date.now());

  const resource = useReviewResource(runId ? runKey(runId) : null, (signal) =>
    getRun(runId ?? '', signal),
  );
  const run = runId ? resource.data : undefined;
  const presentation = run && runPresentation(run.status);
  const live = presentation?.live ?? runId !== null;
  const status = resource.lastErrorStatus ?? resource.errorStatus;
  const refused = status === 401 || status === 403 || status === 404 || status === 410;
  const { reload } = resource;
  const poll = useCallback(() => {
    setNow(Date.now());
    reload();
  }, [reload]);
  usePolling(
    runId !== null && live && !refused,
    poll,
    presentation?.phase === 'waiting' ? WAITING_POLL_MS : TEST_POLL_MS,
  );

  /**
   * Starts a run once `prepare` (saving first) says the saved version is
   * ready, for the record `sample` reads; whether it started.
   */
  const start = useCallback(
    async (prepare: () => Promise<boolean>, sample?: () => Promise<RunStart>): Promise<boolean> => {
      if (startingRef.current) return false;
      startingRef.current = true;
      setStarting(true);
      try {
        if (!(await prepare())) return false;
        const started = await (sample
          ? startTestRun(workflowId, await sample())
          : startTestRun(workflowId));
        invalidateErpResources(RUNS_KEY);
        setNow(Date.now());
        setRunId(started.id);
        return true;
      } catch (err) {
        toast.push(errorMessage(err, 'Could not start a test run.'), 'error');
        return false;
      } finally {
        startingRef.current = false;
        setStarting(false);
      }
    },
    [toast, workflowId],
  );

  const close = useCallback(() => setRunId(null), []);

  return {
    runId,
    run,
    error: resource.lastError ?? resource.error,
    loading: resource.loading,
    refresh: poll,
    now,
    starting,
    start,
    close,
  } as const;
}
