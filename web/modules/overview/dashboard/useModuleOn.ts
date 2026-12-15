import { useCallback } from 'react';
import { useErpBootstrap } from '@erp/hooks/useErpSession';

/** Is any of these backend modules on? A workspace that lists none counts every module as on. */
export function useModuleOn(): (codes: readonly string[]) => boolean {
  const enabled = useErpBootstrap().data?.enabledModules;
  return useCallback(
    (codes: readonly string[]) =>
      !enabled || enabled.size === 0 || codes.some((code) => enabled.has(code)),
    [enabled],
  );
}
