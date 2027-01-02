import type { ErpEntityField, ErpEntitySurface, ErpTone } from '@erp/kit/entity';
import { filterOptions } from '@erp/kit/entityViews';
import { isCustomFieldKey } from '@erp-platform/api/customFields';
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

/** Maximum distinct values in a complete grouped answer. */
const MAX_GROUPS = 100;

/**
 * The total and the count per stored field value, in one request.
 * Null when that answer cannot stand in for exact filters: the
 * viewer's role may not read the column, or a stored value differs from an
 * option only by letter case or spacing.
 */
async function countByField(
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
