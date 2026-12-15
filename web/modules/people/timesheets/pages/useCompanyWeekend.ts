import { useMemo } from 'react';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { weekendDays } from '../lib/weekly';

/**
 * The company's weekend from its work week settings (`getHRSettings`), as
 * weekday indexes (0 is Sunday). Friday and Saturday, the server's default,
 * while the settings are unread and when the viewer's role cannot read them.
 */
export function useCompanyWeekend(): ReadonlySet<number> {
  const settings = useErpResource('fn:getHRSettings:', (signal) =>
    callErpFunction<{ readonly weekend_days?: readonly string[] }>('getHRSettings', {}, signal),
  );
  return useMemo(() => weekendDays(settings.data?.weekend_days), [settings.data]);
}
