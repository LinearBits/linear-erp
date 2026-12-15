import type { ErpEntitySurface, ErpTone } from '@erp/kit/entity';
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
 * Live counts for a surface: the total and one per status. Each count is a
 * one-row read, so a surface with four tabs costs five small requests,
 * cached and shared like every other read.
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
