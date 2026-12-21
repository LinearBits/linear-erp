import { useEffect } from 'react';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';

// A failed retry replaces lastErrorStatus but may still return the same refused snapshot.
const refusedSnapshots = new WeakSet<object>();

export function useReviewResource<T>(
  key: string | null,
  load: (signal: AbortSignal) => Promise<T>,
  options?: { readonly keepPrevious?: string | undefined },
): ErpResource<T> {
  const read = useErpResource(key, load, options);
  const status = read.lastErrorStatus ?? read.errorStatus;
  const refused = status === 401 || status === 403 || status === 404 || status === 410;
  const snapshot = read.data && typeof read.data === 'object' ? read.data : undefined;
  const error = read.lastError ?? read.error;
  useEffect(() => {
    if (snapshot && refused) refusedSnapshots.add(snapshot);
    else if (snapshot && !error) refusedSnapshots.delete(snapshot);
  }, [snapshot, refused, error]);
  if (!refused && !(error && snapshot && refusedSnapshots.has(snapshot))) return read;
  return {
    ...read,
    data: undefined,
    updatedAt: null,
    error,
    errorStatus: status,
  };
}
