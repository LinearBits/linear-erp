import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from './useReviewResource';

/**
 * Whether an empty list never held a record, or holds archived ones only.
 * Lists leave archived records out, so this asks for those too. `scope` names
 * the list asking, and `filter` is the part of its own filter that is not the
 * viewer's choice (a surface's base filter, a fixed kind).
 */
export function useArchivedOnly(
  entity: string,
  empty: boolean,
  {
    scope = 'list',
    filter,
  }: {
    readonly scope?: string | undefined;
    readonly filter?: Readonly<Record<string, unknown>> | undefined;
  } = {},
) {
  const all = useReviewResource(
    empty ? `entity:${entity}:${scope}:ever${filter ? `:${JSON.stringify(filter)}` : ''}` : null,
    (signal) =>
      listEntities(entity, {
        page: 1,
        size: 1,
        filter: { ...filter, include_archived: true },
        fields: ['id'],
        signal,
      }),
  );
  const total = empty ? all.data?.total : undefined;
  return {
    neverUsed: total === 0,
    allArchived: (total ?? 0) > 0,
    /** The answer is on its way: hold the empty state, so neither wording flashes. */
    checking: empty && total === undefined && !all.error,
  };
}
