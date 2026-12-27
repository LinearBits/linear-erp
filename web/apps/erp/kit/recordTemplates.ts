import { resolveDynamicText, inferTemplateVariable } from '@linearbits/shared/templates';
import { isCustomFieldKey } from '@erp-platform/api/customFields';
import { isIsoDay, localIsoDay, monthEnd, monthStart } from './days';
import {
  formFields,
  formatFieldValue,
  titleFieldOf,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpRecord,
  type ErpStarterTemplate,
} from './entity';
import { UNIQUE_KEY } from './entityViews';
import type { FormDraft } from './formDraft';
import { rowsSpec } from './rows';
import { templateUse, type RecordValues } from './savedTemplates';

export type { RecordValues };

/** The company's day with the time on this device's clock. */
function companyClock(today: string): Date {
  const now = new Date();
  const at = new Date(`${today}T00:00`);
  at.setHours(now.getHours(), now.getMinutes());
  return at;
}

const SUNDAY = 0;

function resolveDeep(value: unknown, now: Date): unknown {
  if (typeof value === 'string') return resolveDynamicText(value, { now, weekStartsOn: SUNDAY });
  if (Array.isArray(value)) return value.map((item) => resolveDeep(item, now));
  if (value && typeof value === 'object') {
    return Object.fromEntries(
      Object.entries(value).map(([key, item]) => [key, resolveDeep(item, now)]),
    );
  }
  return value;
}

/** A template's values with its moving dates worked out for today. */
export function resolveRecordValues(
  values: RecordValues,
  today: string = localIsoDay(),
): RecordValues {
  return resolveDeep(values, companyClock(today)) as RecordValues;
}

/**
 * A template's own words for the fields that still show them, where those words
 * move: "Rent for {{@month}}" stays that, and not the month it was used in.
 */
export function movingWording(
  fields: readonly ErpEntityField[],
  values: RecordValues,
  base: FormDraft,
  draft: FormDraft,
): RecordValues {
  const resolved = resolveRecordValues(values);
  return Object.fromEntries(
    fields.flatMap(({ key }) => {
      const moves = JSON.stringify(values[key]) !== JSON.stringify(resolved[key]);
      return moves && draft[key] === base[key] ? [[key, values[key]] as const] : [];
    }),
  );
}

/** A starter's record, ready to send: a typed clock time becomes an instant. */
export function resolveStarterValues(
  surface: ErpEntitySurface,
  item: Pick<ErpStarterTemplate, 'payload'>,
  today?: string,
): Record<string, unknown> {
  const values: Record<string, unknown> = { ...resolveRecordValues(item.payload, today) };
  for (const field of surface.fields) {
    const value = values[field.key];
    if (field.type !== 'datetime' || typeof value !== 'string') continue;
    const at = new Date(isIsoDay(value) ? `${value}T09:00` : value);
    if (!Number.isNaN(at.getTime())) values[field.key] = at.toISOString();
  }
  return values;
}

const DAY_MS = 86_400_000;
const COMMON_SPANS = new Set([0, 1, 7, 14, 15, 30, 45, 60, 90, 180, 365]);

export interface MovingDay {
  readonly value: string;
  readonly label: string;
  /** Whether people usually mean this span, rather than a date that happens to be near. */
  readonly common: boolean;
}

/** A date as "30 days after you use it", so a template does not go stale. Null for a past day. */
export function movingDay(day: string, today: string = localIsoDay()): MovingDay | null {
  if (day === today) return { value: '@today', label: 'The day you use it', common: true };
  if (day === monthEnd(today))
    return { value: '@monthEnd', label: 'End of the month you use it', common: true };
  if (day === monthStart(today))
    return { value: '@monthStart', label: 'Start of the month you use it', common: true };
  const days = Math.round((Date.parse(day) - Date.parse(today)) / DAY_MS);
  if (!Number.isInteger(days) || days <= 0 || days > 3_650) return null;
  return {
    value: `@today+${days}d`,
    label: days === 1 ? 'The day after you use it' : `${days} days after you use it`,
    common: COMMON_SPANS.has(days),
  };
}

/** Who a record is about changes each time; what kind of record it is does not. */
const PARTY_ENTITIES = new Set([
  'Contact',
  'Customer',
  'Employee',
  'JobApplication',
  'Lead',
  'Opportunity',
  'User',
  'Vendor',
]);

export interface KeepableValue {
  readonly key: string;
  readonly label: string;
  readonly display: string;
  readonly keep: boolean;
  readonly value: unknown;
}

function isBlank(value: unknown): boolean {
  if (value === undefined || value === null || value === '') return true;
  return Array.isArray(value) && value.length === 0;
}

interface DisplayOptions {
  readonly refLabels?: ReadonlyMap<string, string> | undefined;
  readonly fallbackCurrency?: string | undefined;
}

/** How a template's own value reads: when its day comes, or what it says today. */
function displayOf(
  field: ErpEntityField,
  value: unknown,
  resolved: ErpRecord,
  today: string,
  options: DisplayOptions,
): string {
  const moving =
    field.type === 'date' && typeof value === 'string' && value.startsWith('@')
      ? movingDay(String(resolved[field.key]), today)
      : null;
  // "The first of next month" is six days away only today, so such a rule shows its date.
  const says = moving && (moving.value === value || value === '@tomorrow');
  return says ? moving.label : formatFieldValue(field, resolved, options);
}

/**
 * The values of `record` that can start another one, each with whether to keep
 * it by default: on for what repeats, off for names, numbers, people, addresses
 * and one-off dates. `defaults` leaves out what the form fills in by itself, and
 * `wording` holds what a template says for the values it still fills in.
 */
export function keepableValues(
  surface: ErpEntitySurface,
  record: ErpRecord,
  options: DisplayOptions & {
    readonly defaults?: RecordValues | undefined;
    readonly wording?: RecordValues | undefined;
    readonly today?: string | undefined;
  } = {},
): readonly KeepableValue[] {
  const today = options.today ?? localIsoDay();
  const title = titleFieldOf(surface);
  const out: KeepableValue[] = [];
  for (const field of formFields(surface, true)) {
    const value = record[field.key];
    const use = templateUse(surface, field);
    if (isBlank(value) || use === 'never') continue;
    if (field.type === 'boolean' && value !== true && field.defaultValue !== true) continue;
    const said = options.wording?.[field.key];
    if (said !== undefined) {
      out.push({
        key: field.key,
        label: field.label,
        display: displayOf(field, said, record, today, options),
        // Even a name repeats when it was written to move.
        keep: use === 'keep' && !UNIQUE_KEY.test(field.key),
        value: said,
      });
      continue;
    }
    if (options.defaults && options.defaults[field.key] === value) continue;
    const moving =
      field.type === 'date' && typeof value === 'string'
        ? movingDay(value.slice(0, 10), today)
        : null;
    const oneOff =
      use === 'offer' ||
      field.key === title ||
      UNIQUE_KEY.test(field.key) ||
      field.type === 'email' ||
      field.type === 'phone' ||
      field.type === 'datetime' ||
      // An amount of nothing is one nobody set.
      (field.type === 'money' && Number(value) === 0) ||
      (field.type === 'date' && !moving?.common) ||
      (field.type === 'ref' && PARTY_ENTITIES.has(field.refEntity ?? ''));
    out.push({
      key: field.key,
      label: field.label,
      display: moving?.label ?? formatFieldValue(field, record, options),
      keep: !oneOff,
      value: moving?.value ?? value,
    });
  }
  return out;
}

/** A saved template's own values, to choose again which ones it keeps. */
export function templateKeepables(
  surface: ErpEntitySurface,
  values: RecordValues,
  options: DisplayOptions & { readonly today?: string | undefined } = {},
): readonly KeepableValue[] {
  const today = options.today ?? localIsoDay();
  const resolved = resolveRecordValues(values, today) as ErpRecord;
  return surface.fields.flatMap((field) => {
    const value = values[field.key];
    if (isBlank(value) || templateUse(surface, field) === 'never') return [];
    return {
      key: field.key,
      label: field.label,
      display: displayOf(field, value, resolved, today, options),
      keep: true,
      value,
    };
  });
}

export function pickValues(
  values: readonly KeepableValue[],
  keys: readonly string[],
): Record<string, unknown> {
  const wanted = new Set(keys);
  return Object.fromEntries(
    values.filter((item) => wanted.has(item.key)).map((item) => [item.key, item.value]),
  );
}

export interface RecordFact {
  readonly key: string;
  readonly label: string;
  readonly display: string;
}

/** What a template fills in, for its card and its preview: what sets it apart first. */
export function recordFacts(
  surface: ErpEntitySurface,
  values: RecordValues,
  options: DisplayOptions & { readonly today?: string | undefined } = {},
): readonly RecordFact[] {
  const resolved = resolveRecordValues(values, options.today) as ErpRecord;
  const own: RecordFact[] = [];
  const usual: RecordFact[] = [];
  for (const field of surface.fields) {
    const value = resolved[field.key];
    if (isBlank(value)) continue;
    if (field.type === 'ref' && !options.refLabels?.has(String(value))) continue;
    const display = formatFieldValue(field, resolved, options);
    // What every new record has says nothing about this template, so it comes last.
    const list = String(field.defaultValue) === String(value) ? usual : own;
    if (display) list.push({ key: field.key, label: field.label, display });
  }
  return [...own, ...usual];
}

const PLACEHOLDER_TYPES = new Set(['text', 'longtext', 'email', 'phone', 'url']);

/** An example for an empty text field that names none, worked out from its label. */
export function fieldPlaceholder(field: ErpEntityField): string | undefined {
  if (field.placeholder) return field.placeholder;
  if (!PLACEHOLDER_TYPES.has(field.type) || rowsSpec(field) || isCustomFieldKey(field.key))
    return undefined;
  return inferTemplateVariable(field.key, field.label).placeholder;
}
