import { useCallback, useEffect, useMemo, useState } from 'react';
import { downloadBlob } from '@/lib/utils/downloadBlob';
import type { UuidVersion } from './uuid-core';
import { formatBulkLine, mintBulk, type BulkOptions } from './uuid-snippets';

export const BULK_VERSIONS: UuidVersion[] = ['v1', 'v4', 'v6', 'v7'];

/**
 * The bulk card's batch: how many, in which shape, re-minted whenever the
 * count, the version or the regenerate tick changes. Deterministic versions
 * mint v4 in bulk.
 */
export function useBulkMint(version: UuidVersion, mounted: boolean) {
  const [bulkCount, setBulkCount] = useState(100);
  const [bulkOptions, setBulkOptions] = useState<BulkOptions>({
    upper: false,
    hyphens: true,
    braces: false,
    quotes: false,
  });
  const [bulkList, setBulkList] = useState<string[]>([]);
  const [bulkTick, setBulkTick] = useState(0);

  const bulkVersion: UuidVersion = BULK_VERSIONS.includes(version) ? version : 'v4';

  useEffect(() => {
    if (!mounted) return;
    const regenerate = () => setBulkList(mintBulk(bulkVersion, bulkCount));
    regenerate();
  }, [mounted, bulkVersion, bulkCount, bulkTick]);

  const bulkLines = useMemo(
    () => bulkList.map((entry) => formatBulkLine(entry, bulkOptions)),
    [bulkList, bulkOptions],
  );

  const toggleOption = useCallback((key: keyof BulkOptions) => {
    setBulkOptions((previous) => ({ ...previous, [key]: !previous[key] }));
  }, []);

  const regenerate = useCallback(() => setBulkTick((value) => value + 1), []);

  const downloadBulk = useCallback(
    (kind: 'txt' | 'csv' | 'json') => {
      const stamp = new Date().toISOString().slice(0, 10);
      let payload: string;
      let mime: string;
      if (kind === 'csv') {
        payload = [
          'index,uuid',
          ...bulkLines.map((line, index) => `${index + 1},${line.replace(/"/g, '')}`),
        ].join('\n');
        mime = 'text/csv;charset=utf-8';
      } else if (kind === 'json') {
        payload = JSON.stringify(
          bulkList.map((entry) => formatBulkLine(entry, { ...bulkOptions, quotes: false })),
          null,
          2,
        );
        mime = 'application/json;charset=utf-8';
      } else {
        payload = bulkLines.join('\n');
        mime = 'text/plain;charset=utf-8';
      }
      downloadBlob(
        `uuidforge-${bulkVersion}-${bulkList.length}-${stamp}.${kind}`,
        new Blob([payload], { type: mime }),
      );
    },
    [bulkLines, bulkList, bulkOptions, bulkVersion],
  );

  return {
    bulkCount,
    setBulkCount,
    bulkOptions,
    toggleOption,
    bulkList,
    bulkLines,
    bulkVersion,
    regenerate,
    downloadBulk,
  };
}
