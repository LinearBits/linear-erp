import { useCallback } from 'react';
import { useErpBootstrap } from '@erp/hooks/useErpSession';

/**
 * Whether the workspace runs any of the backend modules; a bootstrap that is
 * still loading or lists none counts every module as on.
 */
export function useModuleOn(): (codes: readonly string[]) => boolean {
  const enabled = useErpBootstrap().data?.enabledModules;
  return useCallback(
    (codes: readonly string[]) =>
      !enabled || enabled.size === 0 || codes.some((code) => enabled.has(code)),
    [enabled],
  );
}
