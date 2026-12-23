import { useCallback, useEffect, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
import { loadLineInfo, type LineInfo } from '../lib/countSheetLoad';
import type { SheetLines } from '../lib/countSession';

/**
 * Names, codes and bins of a sheet's lines. Lines others add are looked up as
 * they come, without reading the rest again.
 */
export function useLineInfo(warehouseId: string, lines: SheetLines) {
  const [info, setInfo] = useState<ReadonlyMap<string, LineInfo>>(new Map());
  const { queryClient } = useAppRuntime();
  const missing = useMemo(
    () => [...lines.values()].filter((line) => !info.has(line.key)),
    [lines, info],
  );
  const query = useQuery(
    {
      queryKey: ['erp', 'count-lines', warehouseId, missing.map((line) => line.key)],
      enabled: warehouseId !== '' && missing.length > 0,
      queryFn: ({ signal }) => loadLineInfo(warehouseId, missing, signal),
      ...LIVE_QUERY,
    },
    queryClient,
  );
  const found = query.data;
  useEffect(() => {
    if (found && found.size > 0) setInfo((known) => new Map([...known, ...found]));
  }, [found]);

  const { refetch } = query;
  const retry = useCallback(() => void refetch(), [refetch]);
  return { info, error: query.error, retry };
}
