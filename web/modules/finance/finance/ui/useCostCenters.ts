import { useMemo } from 'react';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { costCenterRefs, type CostCenterRef } from '../lib/costCenterOptions';

const NONE: readonly CostCenterRef[] = [];

/**
 * The company's cost centers for a form's picker. Empty for a company that has
 * none, or a role that may not read them: the form then leaves the choice out.
 */
export function useCostCenters(wanted = true): {
  readonly centers: readonly CostCenterRef[];
  readonly labelOf: (id: string) => string;
  /** The list was read: no centers then means the company has none. */
  readonly known: boolean;
} {
  const can = useErpCan();
  const read = useErpResource<EntityPage>(
    wanted && can('costcenter:view') ? 'entity:CostCenter:finance-picker' : null,
    (signal) =>
      listEntities('CostCenter', {
        sort: 'code',
        size: 500,
        fields: ['code', 'name', 'kind', 'status'],
        signal,
      }),
  );
  return useMemo(() => {
    const centers = read.data ? costCenterRefs(read.data.items) : NONE;
    const names = new Map(centers.map((c) => [c.id, c.name]));
    return {
      centers,
      labelOf: (id) => names.get(id) ?? (id ? 'Unknown cost center' : ''),
      known: read.data !== undefined,
    };
  }, [read.data]);
}
