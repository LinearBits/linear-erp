import { useCallback } from 'react';
import { useQueryParam } from '@erp/hooks/useQueryParam';

/**
 * A paged list's one-based `?page=` (1 when missing or unreadable) and its
 * setter, which replaces the history entry and drops the param on page one.
 */
export function usePageParam(): readonly [number, (page: number) => void] {
  const [raw, setRaw] = useQueryParam<string>('page', '1');
  const page = Math.max(1, Number.parseInt(raw, 10) || 1);
  const setPage = useCallback((next: number) => setRaw(String(next)), [setRaw]);
  return [page, setPage] as const;
}
