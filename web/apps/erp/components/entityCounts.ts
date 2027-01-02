import type { ErpEntityField, ErpEntitySurface, ErpTone } from '@erp/kit/entity';
import { filterOptions } from '@erp/kit/entityViews';
import { countByField, countWhere } from '@erp/kit/groupedCounts';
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
 * (`countByField`). Cached and shared like every other read.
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
        const grouped = await countByField(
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

/** What the list's other filters and search are, so option counts match the rows. */
export interface FilterCountScope {
  readonly entity: string;
  readonly filter: Readonly<Record<string, unknown>>;
  readonly q: string;
  readonly searchFields?: readonly string[] | undefined;
}

const FILTER_BATCH_SIZE = 4;

export function useOptionCounts(field: ErpEntityField | null, scope: FilterCountScope | undefined) {
  const values =
    field && scope && (field.type === 'enum' || field.type === 'boolean')
      ? filterOptions(field).map((option) => option.value)
      : [];
  const base =
    field && scope && values.length
      ? Object.fromEntries(Object.entries(scope.filter).filter(([key]) => key !== field.key))
      : null;
  const key =
    field && scope && base
      ? `entity:${scope.entity}:filter-counts:${field.key}:${JSON.stringify([field.type, values, base, scope.searchFields, scope.q])}`
      : null;
  return useErpResource<Readonly<Record<string, number>>>(key, async (signal) => {
    if (!field || !scope || !base) return {};
    const { entity, q, searchFields } = scope;
    if (values.length > 1) {
      const grouped = await countByField(entity, field.key, values, base, q, searchFields, signal);
      if (grouped) return grouped.counts;
    }
    const entries: [string, number][] = [];
    for (let i = 0; i < values.length; i += FILTER_BATCH_SIZE) {
      signal.throwIfAborted();
      const batch = values.slice(i, i + FILTER_BATCH_SIZE);
      const counts = await Promise.all(
        batch.map((value) =>
          countWhere(
            entity,
            { ...base, [field.key]: field.type === 'boolean' ? value === 'true' : value },
            q,
            searchFields,
            signal,
          ),
        ),
      );
      batch.forEach((value, index) => entries.push([value, counts[index]!]));
    }
    return Object.fromEntries(entries);
  });
}
