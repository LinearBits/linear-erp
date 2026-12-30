import { useMemo } from 'react';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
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
  readonly ready: boolean;
  readonly error: string | null;
  readonly reload: () => void;
} {
  const can = useErpCan();
  const read = useReviewResource<EntityPage>(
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
      ready: Boolean(read.data && !read.loading && !read.error && !read.lastError),
      error: read.error ?? read.lastError ?? null,
      reload: read.reload,
    };
  }, [read.data, read.loading, read.error, read.lastError, read.reload]);
}
