import { useCallback, useEffect, useRef, useState } from 'react';
import { loadLineInfo, type LineInfo } from '../lib/countSheetLoad';
import type { SheetLines } from '../lib/countSession';

/**
 * Names, codes and bins of a sheet's lines. Lines others add are looked up as
 * they come, without reading the rest again.
 */
export function useLineInfo(warehouseId: string, lines: SheetLines) {
  const [info, setInfo] = useState<ReadonlyMap<string, LineInfo>>(new Map());
  const [error, setError] = useState<Error | null>(null);
  const [tries, setTries] = useState(0);
  const known = useRef(info);

  useEffect(() => {
    if (!warehouseId) return undefined;
    const missing = [...lines.values()].filter((line) => !known.current.has(line.key));
    if (missing.length === 0) return undefined;
    const abort = new AbortController();
    loadLineInfo(warehouseId, missing, abort.signal).then(
      (found) => {
        if (abort.signal.aborted) return;
        known.current = new Map([...known.current, ...found]);
        setInfo(known.current);
        setError(null);
      },
      (err: unknown) => {
        if (!abort.signal.aborted) setError(err instanceof Error ? err : new Error('failed'));
      },
    );
    return () => abort.abort();
  }, [warehouseId, lines, tries]);

  const retry = useCallback(() => setTries((n) => n + 1), []);
  return { info, error, retry };
}
