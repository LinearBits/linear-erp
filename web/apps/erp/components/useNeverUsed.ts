import type { ErpEntitySurface } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from './useReviewResource';

/** Whether an empty list never held a record. Lists leave archived records out, so this asks for those too. */
export function useNeverUsed(surface: ErpEntitySurface, prefix: string, empty: boolean) {
  const all = useReviewResource(empty ? `${prefix}${surface.id}:ever` : null, (signal) =>
    listEntities(surface.entity, {
      page: 1,
      size: 1,
      filter: { ...surface.baseFilter, include_archived: true },
      signal,
    }),
  );
  const total = empty ? all.data?.total : undefined;
  return { neverUsed: total === 0, allArchived: (total ?? 0) > 0, checking: empty && all.loading };
}
