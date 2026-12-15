import { useErpResource, type ErpResource } from './api/useErpResource';

export function usePlatformRead<T>(
  key: string | null,
  load: (signal: AbortSignal) => Promise<T>,
): ErpResource<T> {
  const read = useErpResource(key, load, { unscoped: true });
  const error = read.lastError ?? read.error;
  if (!error) return read;
  // Administrative controls must never target a snapshot that could not be revalidated.
  return { ...read, data: undefined, error, updatedAt: null };
}
