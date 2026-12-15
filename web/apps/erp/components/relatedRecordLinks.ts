import { erpModulePath } from '@erp/erpPaths';
import { FILTER_PARAM_PREFIX, type RelatedSurface } from '@erp/kit/entityViews';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from './useReviewResource';

export function relatedListPath({ module, surface, field }: RelatedSurface, id: string): string {
  const params = new URLSearchParams({ [`${FILTER_PARAM_PREFIX}${field.key}`]: id });
  if (surface.statusTabs?.length) params.set('status', 'all');
  return `${erpModulePath(module.id, surface.id)}?${params.toString()}`;
}

export function useRelatedCount({ surface, field }: RelatedSurface, id: string) {
  return useReviewResource(
    `entity:${surface.entity}:related:${surface.id}:${field.key}:${id}`,
    async (signal) =>
      (
        await listEntities(surface.entity, {
          page: 1,
          size: 1,
          filter: { ...surface.baseFilter, [field.key]: id },
          fields: ['id'],
          signal,
        })
      ).total,
  );
}
