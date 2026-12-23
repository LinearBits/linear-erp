import {
  isCustomFieldKey,
  CUSTOM_FIELD_PREFIX,
  type ErpCustomField,
} from '@erp-platform/api/customFields';
import { tableFields, type ErpEntityField, type ErpEntitySurface } from './entity';
import { formatDate } from './format';

/** One of the company's own fields as a field of its record's screens. */
export function customEntityField(field: ErpCustomField): ErpEntityField {
  const base = {
    key: CUSTOM_FIELD_PREFIX + field.key,
    label: field.label,
    column: field.in_list,
    ...(field.required ? { required: true } : {}),
    ...(field.help ? { hint: field.help } : {}),
  };
  switch (field.type) {
    case 'number':
      return { ...base, type: 'number' };
    case 'date':
      return { ...base, type: 'date' };
    // A tick box cannot tell "no" from "not answered".
    case 'yes_no':
      return {
        ...base,
        type: 'enum',
        options: [
          { value: 'true', label: 'Yes', tone: 'good' },
          { value: 'false', label: 'No' },
        ],
      };
    case 'choice':
      return {
        ...base,
        type: 'enum',
        options: field.options.map((option) => ({ value: option, label: option })),
      };
    default:
      return { ...base, type: 'text' };
  }
}

/** The company's own fields of `entity`, in its order. */
export function customFieldsOf(
  fields: readonly ErpCustomField[] | undefined,
  entity: string,
): readonly ErpEntityField[] {
  return (fields ?? []).filter((f) => f.entity === entity && !f.retired).map(customEntityField);
}

/** `surface` with the company's own fields after its own ones. */
export function withCustomFields(
  surface: ErpEntitySurface,
  fields: readonly ErpCustomField[] | undefined,
): ErpEntitySurface {
  const own = customFieldsOf(fields, surface.entity);
  if (own.length === 0) return surface;
  // A list that names no columns shows its first ones: name them, so the new fields do not count.
  const named = surface.fields.some((f) => f.column !== undefined);
  const shown = new Set(named ? [] : tableFields(surface).map((f) => f.key));
  const declared = named
    ? surface.fields
    : surface.fields.map((f) => ({ ...f, column: shown.has(f.key) }));
  return { ...surface, fields: [...declared, ...own] };
}

/** The value of the choice a spreadsheet's cell names, by what it shows or holds. */
export function customChoiceOf(field: ErpEntityField, cell: string): string | undefined {
  const text = cell.trim().toLowerCase();
  return field.options?.find(
    (option) => option.label.toLowerCase() === text || option.value.toLowerCase() === text,
  )?.value;
}

/* ── Filters. In the address bar a text is what it contains, a number or a date is "from..to". ── */

const RANGE = '..';

export function rangeFilter(from: string, to: string): string {
  return from || to ? `${from}${RANGE}${to}` : '';
}

export function rangeOf(value: unknown): { readonly from: string; readonly to: string } {
  const text = typeof value === 'string' ? value : '';
  const at = text.indexOf(RANGE);
  return at < 0
    ? { from: text, to: text }
    : { from: text.slice(0, at), to: text.slice(at + RANGE.length) };
}

const isRangeType = (field: ErpEntityField) => field.type === 'number' || field.type === 'date';

/** Whether a list filters `field` by a typed text or a range instead of a choice. */
export function isTypedFilter(field: ErpEntityField): boolean {
  return isCustomFieldKey(field.key) && (field.type === 'text' || isRangeType(field));
}

/** Whether `raw` from the address bar can filter `field`. */
export function isTypedFilterValue(field: ErpEntityField, raw: string): boolean {
  if (!isRangeType(field)) return raw.trim() !== '';
  const { from, to } = rangeOf(raw);
  const valid = (text: string) =>
    text === '' ||
    (field.type === 'date' ? /^\d{4}-\d{2}-\d{2}$/.test(text) : Number.isFinite(Number(text)));
  return (from !== '' || to !== '') && valid(from) && valid(to);
}

/** The list's filters as the server reads them. */
export function serverFilters(
  filters: Readonly<Record<string, unknown>>,
  fields: readonly ErpEntityField[],
): Readonly<Record<string, unknown>> {
  const typed = fields.filter((f) => isTypedFilter(f) && filters[f.key] !== undefined);
  if (typed.length === 0) return filters;
  const out: Record<string, unknown> = { ...filters };
  for (const field of typed) {
    const value = String(filters[field.key]);
    if (field.type === 'text') {
      out[field.key] = { $contains: value };
      continue;
    }
    const { from, to } = rangeOf(value);
    const bound = (text: string) => (field.type === 'number' ? Number(text) : text);
    out[field.key] = {
      ...(from ? { $gte: bound(from) } : {}),
      ...(to ? { $lte: bound(to) } : {}),
    };
  }
  return out;
}

/** "3 to 10", "from 1 Mar 2026", or the text looked for. */
export function typedFilterLabel(field: ErpEntityField, value: unknown): string {
  if (!isRangeType(field)) return String(value);
  const { from, to } = rangeOf(value);
  const show = (text: string) => (field.type === 'date' ? formatDate(text) || text : text);
  if (from && from === to) return show(from);
  if (!to) return `from ${show(from)}`;
  if (!from) return `up to ${show(to)}`;
  return `${show(from)} to ${show(to)}`;
}
