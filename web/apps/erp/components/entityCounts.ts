import type { ErpEntitySurface, ErpTone } from '@erp/kit/entity';
import { ErpApiError } from '@erp-platform/api/http';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

interface StatusCount {
  readonly value: string;
  readonly label: string;
  readonly tone: ErpTone;
  readonly count: number;
}

export interface SurfaceCounts {
  readonly total: number;
  /** One entry per status tab (or per status option when the surface has none), in order. */
  readonly statuses: readonly StatusCount[];
}

/** How many records match `filter`; the list endpoint counts exactly. */
async function countWhere(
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

/** Distinct status values one grouped answer may list; a column with more is counted per tab. */
const MAX_STATUS_VALUES = 100;

/**
 * The total and the count per stored value of `statusKey`, in one request.
 * Null when that answer cannot stand in for a filtered count per tab: the
 * viewer's role may not read the column, or a stored value differs from a
 * tab's only by letter case or spacing.
 */
async function countByStatus(
  entity: string,
  statusKey: string,
  values: readonly string[],
  filter: Readonly<Record<string, unknown>>,
  q: string,
  searchFields: readonly string[] | undefined,
  signal: AbortSignal,
): Promise<{ readonly total: number; readonly counts: Readonly<Record<string, number>> } | null> {
  const page = await listEntities(entity, {
    page: 1,
    size: MAX_STATUS_VALUES,
    q,
    searchFields,
    filter,
    groupBy: statusKey,
    signal,
  }).catch((err: unknown) => {
    if (err instanceof ErpApiError && err.status === 403) return null;
    throw err;
  });
  const counts = page?.groupCounts;
  if (!counts) return null;
  const known = new Set(values);
  const loose = new Set(values.map((value) => value.trim().toLowerCase()));
  const mismatch = Object.keys(counts).some(
    (key) => !known.has(key) && loose.has(key.trim().toLowerCase()),
  );
  return mismatch ? null : { total: page.total, counts };
}

/** Statuses worth counting: the surface's tabs, else every option of its status field (≤ 8). */
function countedStatuses(surface: ErpEntitySurface) {
  const statusKey = surface.statusField ?? 'status';
  const options = surface.fields.find((f) => f.key === statusKey)?.options ?? [];
  const values = surface.statusTabs?.length
    ? surface.statusTabs
    : options.length <= 8
      ? options.map((o) => o.value)
      : [];
  return {
    statusKey,
    statuses: values.flatMap((value) => {
      const option = options.find((o) => o.value === value);
      return option ? [{ value, label: option.label, tone: option.tone ?? 'neutral' }] : [];
    }),
  };
}

/**
 * Live counts for a surface: the total and one per status, read together in
 * one grouped request, or as one small request each where that cannot answer
 * (`countByStatus`). Cached and shared like every other read.
 */
export function useSurfaceCounts(
  surface: ErpEntitySurface,
  {
    q = '',
    enabled = true,
    filters,
  }: {
    readonly q?: string;
    readonly enabled?: boolean;
    /** The list's own filters (`?f.<key>=`), so tab counts match the rows. */
    readonly filters?: Readonly<Record<string, unknown>> | undefined;
  } = {},
) {
  const { statusKey, statuses: options } = countedStatuses(surface);
  const base = { ...filters, ...surface.baseFilter };
  const fixedStatus = base[statusKey];
  const statuses = fixedStatus === undefined || typeof fixedStatus === 'string' ? options : [];
  return useErpResource<SurfaceCounts>(
    enabled
      ? `entity:${surface.entity}:${surface.id}:counts:${JSON.stringify(base)}:${statuses.map((s) => s.value).join(',')}:${q}`
      : null,
    async (signal) => {
      if (fixedStatus === undefined && statuses.length > 0) {
        const grouped = await countByStatus(
          surface.entity,
          statusKey,
          statuses.map((status) => status.value),
          base,
          q,
          surface.searchFields,
          signal,
        );
        if (grouped) {
          return {
            total: grouped.total,
            statuses: statuses.map((status) => ({
              ...status,
              count: grouped.counts[status.value] ?? 0,
            })),
          };
        }
      }
      const totalRequest = countWhere(surface.entity, base, q, surface.searchFields, signal);
      const [total, ...each] = await Promise.all([
        totalRequest,
        ...statuses.map((status) =>
          fixedStatus !== undefined
            ? fixedStatus === status.value
              ? totalRequest
              : 0
            : countWhere(
                surface.entity,
                { ...base, [statusKey]: status.value },
                q,
                surface.searchFields,
                signal,
              ),
        ),
      ]);
      return {
        total: total ?? 0,
        statuses: statuses.map((status, index) => ({ ...status, count: each[index] ?? 0 })),
      };
    },
  );
}
