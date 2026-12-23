import { useRef } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';

export interface GuestRead<T> {
  readonly data: T | null;
  /** Why the newest read failed; null again as soon as another one starts. */
  readonly error: unknown;
  readonly retry: () => void;
  /** Shows what a change brought back; a read on its way no longer replaces it. */
  readonly put: (next: T) => void;
}

/** What a page opened by a link shows: read when it opens, and again on `retry`. */
export function useGuestRead<T>(
  key: readonly unknown[],
  read: (signal: AbortSignal) => Promise<T>,
): GuestRead<T> {
  const { queryClient } = useAppRuntime();
  const queryKey = ['erp', 'guest', ...key];
  const latest = useRef(read);
  latest.current = read;
  const query = useQuery(
    { queryKey, queryFn: ({ signal }) => latest.current(signal), ...LIVE_QUERY },
    queryClient,
  );
  return {
    data: query.data ?? null,
    error: query.isFetching ? null : query.error,
    retry: () => void query.refetch(),
    put: (next) => {
      void queryClient.cancelQueries({ queryKey, exact: true });
      queryClient.setQueryData<T>(queryKey, () => next);
    },
  };
}
