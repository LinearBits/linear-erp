import { isCustomFieldKey } from '@erp-platform/api/customFields';
import { ErpApiError } from '@erp-platform/api/http';
import { listEntities } from '@erp-platform/api/client';

/** How many records match `filter`; the list endpoint counts exactly. */
export async function countWhere(
  entity: string,
  filter: Readonly<Record<string, unknown>>,
  q: string,
  searchFields: readonly string[] | undefined,
  signal: AbortSignal,
): Promise<number> {
  const page = await listEntities(entity, {
    page: 1,
    size: 1,
    q,
    searchFields,
    filter,
    fields: ['id'],
    signal,
  });
  return page.total;
}

/** Maximum distinct values in a complete grouped answer. */
const MAX_GROUPS = 100;

/**
 * The total and the count per stored field value, in one request.
 * Null when that answer cannot stand in for exact filters: the
 * viewer's role may not read the column, or a stored value differs from an
 * option only by letter case or spacing.
 */
export async function countByField(
  entity: string,
  field: string,
  values: readonly string[],
  filter: Readonly<Record<string, unknown>>,
  q: string,
  searchFields: readonly string[] | undefined,
  signal: AbortSignal,
): Promise<{ readonly total: number; readonly counts: Readonly<Record<string, number>> } | null> {
  if (isCustomFieldKey(field) || values.some((value) => !value || value === 'Ungrouped'))
    return null;
  const page = await listEntities(entity, {
    page: 1,
    size: MAX_GROUPS,
    q,
    searchFields,
    filter,
    groupBy: field,
    signal,
  }).catch((err: unknown) => {
    if (err instanceof ErpApiError && err.status === 403) return null;
    throw err;
  });
  const counts = page?.groupCounts;
  if (!counts || Object.values(counts).reduce((sum, n) => sum + n, 0) !== page.total) return null;
  const known = new Set(values);
  const loose = new Set(values.map((value) => value.trim().toLowerCase()));
  const mismatch = Object.keys(counts).some(
    (key) => !known.has(key) && loose.has(key.trim().toLowerCase()),
  );
  if (mismatch) return null;
  return {
    total: page.total,
    counts: Object.fromEntries(
      values.map((value) => [value, Object.hasOwn(counts, value) ? counts[value]! : 0]),
    ),
  };
}

export async function countStatuses<S extends string>(
  entity: string,
  statuses: readonly S[],
  signal: AbortSignal,
) {
  const grouped = await countByField(entity, 'status', statuses, {}, '', undefined, signal);
  if (grouped) return { total: grouped.total, counts: grouped.counts as Record<S, number> };
  signal.throwIfAborted();
  const entries = await Promise.all(
    statuses.map(
      async (status) =>
        [status, await countWhere(entity, { status }, '', undefined, signal)] as const,
    ),
  );
  // Counts of known statuses cannot account for records without a status.
  return { total: null, counts: Object.fromEntries(entries) as Record<S, number> };
}
