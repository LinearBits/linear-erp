import type { PlatformModule } from '@linearbits/sdk';
import {
  titleFieldOf,
  type EntityField,
  type EntityFieldOption,
  type EntityRecord,
  type EntitySurface,
} from './entity';
import { isCustomFieldKey } from '@erp-platform/api/customFields';
import { isTypedFilter, isTypedFilterValue, typedFilterLabel } from './customFields';
import { isFilterable } from './filterFields';

/** URL key prefix for list filters: `?f.priority=high&f.customer_id=<id>`. */
export const FILTER_PARAM_PREFIX = 'f.';

export type ErpFilterValue = string | boolean;
export type ErpFilters = Readonly<Record<string, ErpFilterValue>>;

const FILTER_TYPES = new Set(['enum', 'boolean', 'ref']);

/**
 * Fields a list can filter on: enums, flags, references the server indexes for
 * this entity, and the company's own fields. The status field is left to the tabs when the
 * surface has them, and `baseFilter` keys are fixed by the screen.
 */
export function filterableFields(surface: EntitySurface): readonly EntityField[] {
  const statusKey = surface.statusField ?? 'status';
  const fixed = new Set(Object.keys(surface.baseFilter ?? {}));
  return surface.fields.filter(
    (field) =>
      (FILTER_TYPES.has(field.type) || isTypedFilter(field)) &&
      !fixed.has(field.key) &&
      !(field.key === statusKey && surface.statusTabs?.length) &&
      (field.type !== 'ref' || Boolean(field.refEntity)) &&
      (field.type !== 'enum' || (field.options?.length ?? 0) > 0) &&
      isFilterable(surface.entity, field.key),
  );
}

/** The valid filters in `params`; unknown keys and impossible values are dropped. */
export function readFilters(params: URLSearchParams, fields: readonly EntityField[]): ErpFilters {
  const out: Record<string, ErpFilterValue> = {};
  for (const field of fields) {
    const raw = params.get(`${FILTER_PARAM_PREFIX}${field.key}`);
    if (raw === null || raw === '') continue;
    if (field.type === 'boolean') {
      if (raw === 'true' || raw === 'false') out[field.key] = raw === 'true';
    } else if (field.type === 'enum') {
      if (field.options?.some((o) => o.value === raw)) out[field.key] = raw;
    } else if (isTypedFilter(field)) {
      if (isTypedFilterValue(field, raw)) out[field.key] = raw;
    } else {
      out[field.key] = raw;
    }
  }
  return out;
}

/** URL patch that sets (or clears with `null`) one filter. */
export function filterParam(
  key: string,
  value: ErpFilterValue | null,
): Record<string, string | null> {
  return {
    [`${FILTER_PARAM_PREFIX}${key}`]: value === null ? null : String(value),
  };
}

/** Option label for an enum/boolean filter value; refs are labelled by the caller. */
export function filterValueLabel(field: EntityField, value: ErpFilterValue): string {
  if (field.type === 'boolean') return value === true ? 'Yes' : 'No';
  if (isTypedFilter(field)) return typedFilterLabel(field, value);
  return field.options?.find((o) => o.value === value)?.label ?? String(value);
}

/** The options a filter menu offers for an enum or boolean field. */
export function filterOptions(field: EntityField): readonly EntityFieldOption[] {
  if (field.type === 'boolean') {
    return [
      { value: 'true', label: 'Yes', tone: 'good' },
      { value: 'false', label: 'No', tone: 'neutral' },
    ];
  }
  return field.options ?? [];
}

/** Per-row settings, limits and unit figures: their sum across rows means nothing. */
const NOT_SUMMED =
  /(^|_)(years?|order|sequence|priority|level|position|number|version|rates?|percent(age)?|sort|index|code|capacity|duration|factor|ratio|min(imum)?|max(imum)?|threshold|limit|cap|from|to|upto|price|unit|average|avg)(_|$)/;

/** A period setting ("trial_days", "renewal_months"), unlike days taken or used, which add up. */
const PERIOD_SETTING =
  /(^|_)(trial|lead_time|renewal|validity|grace|notice|terms?|interval|retention|expiry|cycle|period|billing|reminder|advance|cutoff)_(days|weeks|months)$/;

/** Columns whose values add up meaningfully across rows: money, amounts, quantities. */
export function summableFields(fields: readonly EntityField[]): readonly EntityField[] {
  return fields.filter(
    (field) =>
      (field.type === 'money' || field.type === 'number' || field.type === 'integer') &&
      !isCustomFieldKey(field.key) &&
      (/(^|_)total(_|$)/.test(field.key) ||
        (!NOT_SUMMED.test(field.key) && !PERIOD_SETTING.test(field.key))),
  );
}

export interface ColumnTotal {
  readonly key: string;
  /** Sum per currency for money (`''` when the row names none), one entry otherwise. */
  readonly sums: readonly {
    readonly currency: string;
    readonly value: number;
  }[];
}

function numeric(value: unknown): number | null {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  if (typeof value === 'string' && value.trim() !== '') {
    const n = Number(value);
    return Number.isFinite(n) ? n : null;
  }
  return null;
}

/** Sums of each summable column over `rows`; money is kept apart per currency. */
export function columnTotals(
  fields: readonly EntityField[],
  rows: readonly EntityRecord[],
  fallbackCurrency = '',
): readonly ColumnTotal[] {
  return summableFields(fields).flatMap((field) => {
    const sums = new Map<string, number>();
    let seen = false;
    for (const row of rows) {
      const n = numeric(row[field.key]);
      if (n === null) continue;
      seen = true;
      const currency =
        field.type === 'money'
          ? String(row[field.currencyField ?? 'currency'] ?? '')
              .trim()
              .toUpperCase() || fallbackCurrency
          : '';
      sums.set(currency, (sums.get(currency) ?? 0) + n);
    }
    if (!seen) return [];
    return [
      {
        key: field.key,
        sums: [...sums.entries()]
          .sort(([a], [b]) => a.localeCompare(b))
          .map(([currency, value]) => ({ currency, value })),
      },
    ];
  });
}

/** The enum field a board groups by, when the surface has a lifecycle status. */
export function boardField(surface: EntitySurface): EntityField | null {
  const key = surface.statusField ?? 'status';
  const field = surface.fields.find((f) => f.key === key);
  return field?.type === 'enum' && (field.options?.length ?? 0) > 1 ? field : null;
}

/**
 * Whether dragging a card between columns may save the status directly: only
 * when the form itself lets people change it (the server owns lifecycle
 * statuses that move through actions).
 */
export function boardMovesByEdit(surface: EntitySurface): boolean {
  const field = boardField(surface);
  return Boolean(
    field &&
    surface.allowEdit &&
    !field.readOnly &&
    field.form !== false &&
    field.form !== 'create',
  );
}

/** Up to `limit` fields a board card shows under its title. */
export function cardFields(surface: EntitySurface, limit = 3): readonly EntityField[] {
  const title = titleFieldOf(surface);
  const status = surface.statusField ?? 'status';
  const shown = surface.fields.filter(
    (f) =>
      f.column !== false &&
      f.key !== title &&
      f.key !== status &&
      f.type !== 'json' &&
      f.type !== 'longtext',
  );
  const rank = (f: EntityField) =>
    f.type === 'money'
      ? 0
      : f.type === 'ref'
        ? 1
        : f.type === 'date' || f.type === 'datetime'
          ? 2
          : 3;
  return [...shown].sort((a, b) => rank(a) - rank(b)).slice(0, limit);
}

export interface RelatedSurface {
  readonly module: PlatformModule;
  readonly surface: EntitySurface;
  /** The ref field on `surface` that points at the record. */
  readonly field: EntityField;
}

/**
 * Screens listing records that point at `entity` through a reference the
 * server can filter on: an invoice's customer, a payslip's employee.
 */
export function relatedSurfaces(
  entity: string,
  modules: readonly PlatformModule[],
): readonly RelatedSurface[] {
  const target = entity.toLowerCase();
  const out: RelatedSurface[] = [];
  for (const module of modules) {
    for (const surface of module.entities ?? []) {
      for (const field of surface.fields) {
        if (
          field.type === 'ref' &&
          field.refEntity?.toLowerCase() === target &&
          !(field.key in (surface.baseFilter ?? {})) &&
          isFilterable(surface.entity, field.key)
        ) {
          out.push({ module, surface, field });
          break;
        }
      }
    }
  }
  return out;
}

/** Values that must stay unique on a copy (codes, numbers, emails) are left blank. */
export const UNIQUE_KEY = /(^|_)(code|number|sku|barcode|email|slug|serial|token|key)(_|$)/;

/**
 * A new record's starting values copied from `record`: every form field
 * except unique identifiers, with "(copy)" after a text title.
 */
export function duplicateSeed(surface: EntitySurface, record: EntityRecord): EntityRecord {
  const title = titleFieldOf(surface);
  const seed: Record<string, unknown> = {};
  for (const field of surface.fields) {
    if (field.readOnly || field.form === false || UNIQUE_KEY.test(field.key)) continue;
    const value = record[field.key];
    if (value === undefined || value === null) continue;
    seed[field.key] =
      field.key === title && field.type === 'text' && typeof value === 'string'
        ? `${value} (copy)`
        : value;
  }
  return seed;
}

/** "3 hr. ago" / "in 2 days" within a week; moved to `@linearbits/sdk/ui`. */
export { relativeTime } from '@linearbits/sdk/ui';
