import { useCallback, useEffect, useMemo, useState } from 'react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { loadLineInfo, type LineInfo } from '../lib/countSheetLoad';
import type { SheetLines } from '../lib/countSession';

/**
 * Names, codes and bins of a sheet's lines. Lines others add are looked up as
 * they come, without reading the rest again.
 */
export function useLineInfo(warehouseId: string, lines: SheetLines) {
  const [info, setInfo] = useState<ReadonlyMap<string, LineInfo>>(new Map());
  const missing = useMemo(
    () => [...lines.values()].filter((line) => !info.has(line.key)),
    [lines, info],
  );
  const missingKey = missing.map((line) => line.key).join(',');
  const query = useErpResource<ReadonlyMap<string, LineInfo>>(
    warehouseId !== '' && missing.length > 0
      ? `count-lines:${warehouseId}:${missingKey}`
      : null,
    (signal) => loadLineInfo(warehouseId, missing, signal),
  );
  const found = query.data;
  useEffect(() => {
    if (found && found.size > 0) setInfo((known) => new Map([...known, ...found]));
  }, [found]);

  const { reload } = query;
  const retry = useCallback(() => reload(), [reload]);
  return { info, error: query.error ? new Error(query.error) : null, retry };
}
