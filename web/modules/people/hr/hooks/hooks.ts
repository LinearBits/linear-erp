import { useCallback, useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { loadDepartments, loadLeaveTypes, loadStaff } from '../lib/data';
import { weekendDays } from '../lib/attendance';
import { patchParams } from '../lib/params';

/**
 * Cached reads the HR screens share. Keys start with `entity:<Entity>:`, so
 * a save on the Employees or Departments screen refreshes them too.
 */

export function useStaff() {
  return useErpResource('entity:Employee:hr-staff', loadStaff);
}

export function useDepartments() {
  const can = useErpCan();
  return useErpResource(
    can('department:view') ? 'entity:Department:hr-all' : null,
    loadDepartments,
  );
}

export function useLeaveTypeNames() {
  return useErpResource('entity:LeaveType:hr-names', loadLeaveTypes);
}

/** The company's weekend from its work week settings, as weekday indexes (0 is Sunday). */
export function useWeekend(): ReadonlySet<number> {
  const settings = useErpResource('fn:getHRSettings:', (signal) =>
    callErpFunction<{ readonly weekend_days?: readonly string[] }>('getHRSettings', {}, signal),
  );
  return useMemo(() => weekendDays(settings.data?.weekend_days), [settings.data]);
}

/**
 * The query string and a setter that patches it (`null` drops a key). Changes
 * replace the history entry; `{ push: true }` adds one for a step the back
 * button should undo (a tab, a view, a period).
 */
export function usePatchParams() {
  const [params, setParams] = useSearchParams();
  const patch = useCallback(
    (
      changes: Readonly<Record<string, string | null>>,
      how: { readonly push?: boolean | undefined } = {},
    ) => setParams((current) => patchParams(current, changes), { replace: how.push !== true }),
    [setParams],
  );
  return [params, patch] as const;
}
