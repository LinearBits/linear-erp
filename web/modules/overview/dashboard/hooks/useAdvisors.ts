import { useMemo } from 'react';
import { localIsoDay } from '@erp/kit/days';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import {
  ADVISOR_CHECKS,
  runAdvisorChecks,
  type AdvisorCheck,
  type AdvisorRun,
} from '../lib/advisorChecks';

export interface AdvisorsState extends ErpResource<AdvisorRun> {
  /** The checks this viewer's modules and permissions allow. */
  readonly checks: readonly AdvisorCheck[];
  /** The workspace has not answered yet, so the checks are not known. */
  readonly pending: boolean;
}

/** Runs the advisor checks the open workspace and the viewer's role allow. */
export function useAdvisors(enabled = true): AdvisorsState {
  const bootstrap = useErpBootstrap();
  const can = useErpCan();
  const currency = useErpCurrency();
  const today = localIsoDay();
  const enabledModules = bootstrap.data?.enabledModules;
  const checks = useMemo(() => {
    if (!enabledModules) return [];
    const on = (code: string) => enabledModules.size === 0 || enabledModules.has(code);
    return ADVISOR_CHECKS.filter((check) => check.backendModules.some(on) && can(check.permission));
  }, [enabledModules, can]);
  const key =
    enabled && enabledModules && checks.length > 0
      ? `dashboard:advisors:${today}:${checks.map((c) => c.id).join(',')}`
      : null;
  const resource = useErpResource(key, (signal) =>
    runAdvisorChecks(checks, { today, currency, signal }),
  );
  return { ...resource, checks, pending: !enabledModules && !bootstrap.error };
}
