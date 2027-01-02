import { useEffect, useRef, useState } from 'react';
import {
  invalidateErpResources,
  useErpResource,
  type ErpResource,
} from '@erp-platform/api/useErpResource';
import { isWorking, moveImport, readImport, type ImportRun, type ImportStep } from './importRun';

const POLL_MS = 1500;

export interface ImportRunHandle {
  readonly resource: ErpResource<ImportRun>;
  readonly run: ImportRun | undefined;
  readonly busy: ImportStep | null;
  readonly error: string | null;
  readonly move: (step: ImportStep) => Promise<void>;
}

/**
 * One import the server runs, read again while it works. When it stops, the
 * lists it changed are read again too.
 */
export function useImportRun(id: string | null): ImportRunHandle {
  const resource = useErpResource(id ? `import-run:${id}` : null, (signal) =>
    readImport(id ?? '', signal),
  );
  const run = resource.data;
  const [busy, setBusy] = useState<ImportStep | null>(null);
  const [error, setError] = useState<string | null>(null);
  const working = run !== undefined && isWorking(run);
  const { reload } = resource;

  useEffect(() => {
    if (!working) return undefined;
    const timer = window.setInterval(reload, POLL_MS);
    return () => window.clearInterval(timer);
  }, [working, reload]);

  const wasWorking = useRef(false);
  const entity = run?.entity;
  useEffect(() => {
    if (wasWorking.current && !working && entity) {
      invalidateErpResources(`entity:${entity}:`);
      invalidateErpResources('entity:ImportHistory:');
    }
    wasWorking.current = working;
  }, [working, entity]);

  const busyRef = useRef(false);
  const move = async (step: ImportStep) => {
    if (!id || busyRef.current) return;
    busyRef.current = true;
    setBusy(step);
    setError(null);
    try {
      await moveImport(step, id);
      wasWorking.current = true;
      invalidateErpResources('entity:ImportHistory:');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'That did not work.');
    } finally {
      busyRef.current = false;
      setBusy(null);
      reload();
    }
  };

  return { resource, run, busy, error, move };
}
