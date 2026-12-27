import type { ErpEntityField } from '@erp/kit/entity';
import { WIDGET_PAGE_OPTIONS, type WidgetInstanceRecord } from './dashboardDesigner';

/**
 * What the widget builder's form holds, and how it becomes the `config` a
 * saved widget instance carries (and back again when an instance is edited).
 */
export interface WidgetSpec {
  readonly entity: string;
  readonly field: string;
  readonly agg: string;
  readonly dateField: string;
  readonly period: string;
  /** Comma separated, as typed. */
  readonly columns: string;
  /** The field an alert row is named by. */
  readonly titleField: string;
  readonly statusField: string;
  /** Comma separated, as typed. */
  readonly alertValues: string;
  /** A `WIDGET_PAGE_OPTIONS` key, for the navigation widgets. */
  readonly navPageKey: string;
  /** What a breakdown groups by; unset groups by status. */
  readonly groupBy?: string | undefined;
  /** Reads only the records whose `onlyField` is `onlyValue`; unset reads them all. */
  readonly onlyField?: string | undefined;
  readonly onlyValue?: string | undefined;
}

export const DEFAULT_WIDGET_SPEC: WidgetSpec = {
  entity: 'Sale',
  field: 'total',
  agg: 'sum',
  dateField: 'sale_date',
  period: '30d',
  columns: 'invoice_number,total,status',
  titleField: 'invoice_number',
  statusField: 'status',
  alertValues: 'overdue,cancelled,failed',
  navPageKey: 'Reports',
};

/** The date field a widget on `entity` starts with: a sale has its own, any other record the day it was created. */
export function defaultDateField(entity: string): string {
  return entity === 'Sale' ? 'sale_date' : 'created_at';
}

/** Fields a widget can add up or average. */
export const isMeasure = (field: ErpEntityField) =>
  ['money', 'number', 'integer', 'percent'].includes(field.type);

/**
 * `spec` moved to `entity`. A date field left at the old entity's default
 * follows to the new one's, and with `fields` (what the new entity has) a field
 * it does not have gives way to one it does.
 */
export function withEntity(
  spec: WidgetSpec,
  entity: string,
  fields: readonly ErpEntityField[] = [],
): WidgetSpec {
  const untouched = !spec.dateField.trim() || spec.dateField === defaultDateField(spec.entity);
  const dateField = untouched ? defaultDateField(entity) : spec.dateField;
  if (fields.length === 0) return { ...spec, entity, dateField };

  const has = (key: string) => fields.some((f) => f.key === key);
  const first = (test: (field: ErpEntityField) => boolean) => fields.find(test)?.key ?? '';
  const field = has(spec.field) ? spec.field : first((f) => f.type === 'money') || first(isMeasure);
  const columns = splitList(spec.columns).filter(has);
  const statusField = has(spec.statusField) ? spec.statusField : first((f) => f.type === 'enum');
  const statuses = fields.find((f) => f.key === statusField)?.options;
  const keepsOnly = spec.onlyField !== undefined && has(spec.onlyField);
  return {
    ...spec,
    entity,
    groupBy: spec.groupBy && has(spec.groupBy) ? spec.groupBy : undefined,
    onlyField: keepsOnly ? spec.onlyField : undefined,
    onlyValue: keepsOnly ? spec.onlyValue : undefined,
    dateField: has(dateField) ? dateField : defaultDateField(entity),
    field,
    agg: field ? spec.agg : 'count',
    columns: (columns.length > 0
      ? columns
      : fields
          .filter((f) => f.column !== false && f.type !== 'json')
          .slice(0, 3)
          .map((f) => f.key)
    ).join(','),
    titleField: has(spec.titleField) ? spec.titleField : first((f) => f.type === 'text'),
    statusField,
    alertValues: statuses
      ? splitList(spec.alertValues)
          .filter((value) => statuses.some((option) => option.value === value))
          .join(',')
      : spec.alertValues,
  };
}

/** "a, b,,c" → ["a", "b", "c"]. */
export function splitList(value: string): string[] {
  return value
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
}

/** A limit that names a field and not which records: saved like this it would read every one. */
export const isLimitUnset = (spec: WidgetSpec): boolean =>
  Boolean(spec.onlyField?.trim()) && !spec.onlyValue?.trim();

function onlyFilter(spec: WidgetSpec): { readonly filters?: Readonly<Record<string, string>> } {
  const field = spec.onlyField?.trim();
  const value = spec.onlyValue?.trim();
  return field && value ? { filters: { [field]: value } } : {};
}

/** The saved `config` for a widget of `widgetType` built from the form. */
export function buildWidgetConfig(widgetType: string, spec: WidgetSpec): Record<string, unknown> {
  const { entity, field, agg, period } = spec;
  const page = WIDGET_PAGE_OPTIONS.find((p) => p.key === spec.navPageKey) ?? WIDGET_PAGE_OPTIONS[0];
  switch (widgetType) {
    case 'quick-links':
      return { links: [{ label: page.label, page: page.key }] };
    case 'nav-cards':
      return {
        cards: [
          {
            label: page.label,
            page: page.key,
            description: `Open ${page.label}`,
          },
        ],
      };
    case 'chart-timeseries':
      return {
        entity,
        dateField: spec.dateField.trim() || defaultDateField(entity),
        valueField: field,
        agg,
        period,
        ...onlyFilter(spec),
      };
    case 'entity-list':
      return {
        entity,
        columns: splitList(spec.columns),
        limit: 10,
        sort: '-created_at',
        ...onlyFilter(spec),
      };
    case 'alert-list':
      return {
        entity,
        statusField: spec.statusField,
        ...(spec.titleField.trim() ? { titleField: spec.titleField.trim() } : {}),
        alert_values: splitList(spec.alertValues),
        limit: 10,
        ...onlyFilter(spec),
      };
    case 'kpi-grid':
      return {
        entity,
        period,
        // The server answers lean rows unless the config names the measured field.
        ...(agg === 'count' ? {} : { valueField: field }),
        ...onlyFilter(spec),
        metrics: [
          {
            label: 'Total',
            field,
            agg,
            format: agg === 'count' ? 'number' : 'currency',
          },
          {
            label: 'Records',
            field: '__count__',
            agg: 'count',
            format: 'number',
          },
        ],
      };
    default:
      return {
        entity,
        field: agg === 'count' ? '__count__' : field,
        agg,
        period,
        ...(widgetType === 'pivot-chart' && agg !== 'count' ? { valueField: field } : {}),
        ...(widgetType === 'pivot-chart' && spec.groupBy?.trim()
          ? { group_by: spec.groupBy.trim() }
          : {}),
        ...onlyFilter(spec),
      };
  }
}

const text = (value: unknown): string | undefined =>
  typeof value === 'string' && value ? value : undefined;

const joined = (value: unknown): string | undefined =>
  Array.isArray(value) ? value.join(',') : undefined;

function firstPage(value: unknown): string | undefined {
  if (!Array.isArray(value)) return undefined;
  const first: unknown = value[0];
  return typeof first === 'object' && first !== null
    ? text((first as Record<string, unknown>)['page'])
    : undefined;
}

/** A saved measure field; the count placeholder names no field. */
const measure = (value: unknown): string | undefined =>
  value === '__count__' ? undefined : text(value);

function firstMetric(value: unknown): Readonly<Record<string, unknown>> {
  const first: unknown = Array.isArray(value) ? value[0] : undefined;
  return typeof first === 'object' && first !== null ? (first as Record<string, unknown>) : {};
}

/** The one plain filter the form can show; anything more stays out of it. */
function singleFilter(config: Readonly<Record<string, unknown>>): readonly [string?, string?] {
  const filters = config['filters'];
  if (typeof filters !== 'object' || filters === null) return [];
  const [entry, ...more] = Object.entries(filters as Record<string, unknown>);
  const value = text(entry?.[1]);
  return entry && value && more.length === 0 ? [entry[0], value] : [];
}

/** The form for a saved widget's `config`, keeping `base` wherever the config says nothing. */
export function specFromConfig(
  config: Readonly<Record<string, unknown>>,
  base: WidgetSpec = DEFAULT_WIDGET_SPEC,
): WidgetSpec {
  const metric = firstMetric(config['metrics']);
  const entity = text(config['entity']) ?? base.entity;
  const [onlyField = base.onlyField, onlyValue = base.onlyValue] = singleFilter(config);
  return {
    entity,
    groupBy: text(config['group_by']) ?? base.groupBy,
    onlyField,
    onlyValue,
    field:
      measure(config['field']) ??
      text(config['valueField']) ??
      text(config['value_field']) ??
      measure(metric['field']) ??
      base.field,
    agg: text(config['agg']) ?? text(metric['agg']) ?? base.agg,
    dateField:
      text(config['dateField']) ??
      text(config['date_field']) ??
      (entity === base.entity ? base.dateField : defaultDateField(entity)),
    period: text(config['period']) ?? base.period,
    columns: joined(config['columns']) ?? base.columns,
    titleField: text(config['titleField']) ?? text(config['title_field']) ?? base.titleField,
    statusField: text(config['statusField']) ?? text(config['status_field']) ?? base.statusField,
    alertValues: joined(config['alert_values']) ?? base.alertValues,
    navPageKey: firstPage(config['links']) ?? firstPage(config['cards']) ?? base.navPageKey,
  };
}

/** Everything the widget builder's form holds. */
export interface WidgetDraft {
  readonly dashboardKey: string;
  readonly widgetType: string;
  readonly title: string;
  readonly spec: WidgetSpec;
  readonly drillDownPage: string;
  readonly defaultSize: string;
  readonly visibleDefault: boolean;
}

/** The form for a new widget of `widgetType` on the `dashboardKey` surface. */
export function newWidgetDraft(dashboardKey: string, widgetType: string): WidgetDraft {
  return {
    dashboardKey,
    widgetType,
    title: '',
    spec: DEFAULT_WIDGET_SPEC,
    drillDownPage: 'Reports',
    defaultSize: 'md',
    visibleDefault: true,
  };
}

/** The form for a saved widget, keeping `base` wherever the record says nothing. */
export function draftFromInstance(record: WidgetInstanceRecord, base: WidgetDraft): WidgetDraft {
  const drill = record.drill_down?.['page'];
  return {
    dashboardKey: record.dashboard_key || base.dashboardKey,
    widgetType: record.widget_type_key || 'kpi-metric',
    title: record.title || '',
    spec: specFromConfig(record.config ?? {}, base.spec),
    drillDownPage: typeof drill === 'string' && drill ? drill : base.drillDownPage,
    defaultSize: record.default_size || 'md',
    visibleDefault: Boolean(record.is_visible_default),
  };
}

/** The two forms would save the same widget: nothing was edited since `b`. */
export function sameDraft(a: WidgetDraft, b: WidgetDraft): boolean {
  const specKeys = Object.keys({ ...a.spec, ...b.spec }) as (keyof WidgetSpec)[];
  return (
    a.dashboardKey === b.dashboardKey &&
    a.widgetType === b.widgetType &&
    a.title === b.title &&
    a.drillDownPage === b.drillDownPage &&
    a.defaultSize === b.defaultSize &&
    a.visibleDefault === b.visibleDefault &&
    specKeys.every((key) => a.spec[key] === b.spec[key])
  );
}
