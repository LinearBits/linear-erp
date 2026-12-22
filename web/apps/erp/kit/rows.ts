import type { EntityField, EntityRecord } from '@linearbits/sdk';
import { fieldDayOf } from './days';

/**
 * `json` fields with a `rows` spec: a stored list of objects (spend tiers, benefits,
 * approval stages) edited as rows of the kit's own inputs. A row draft holds
 * each sub-field as typed (text, or a checkbox flag) beside any other keys of
 * the stored item, so values the editor does not show survive a save.
 */

/** How a `json` field's list of objects is edited as rows (`EntityField.rows`). */
export type EntityRows = NonNullable<EntityField['rows']>;
export type EntityRowField = EntityRows['fields'][number];

export type RowDraft = Readonly<Record<string, unknown>>;

export interface RowProblems {
  /** Sub-field key → what to do about it. */
  readonly fields: Readonly<Record<string, string>>;
  /** The row's own rule (`rows.check`), once its fields are filled in. */
  readonly row: string | null;
}

export interface RowsCheck {
  readonly rows: readonly (RowProblems | null)[];
  /** Too few or too many rows. */
  readonly list: string | null;
  /** The first problem as a sentence ("Tier 2: enter percent off."). */
  readonly message: string | null;
  /** What the API stores, when nothing is wrong. */
  readonly value: readonly unknown[] | null;
}

export function rowsSpec(field: EntityField): EntityRows | null {
  return field.type === 'json' && field.rows && field.rows.fields.length > 0 ? field.rows : null;
}

/** "Spend from" inside a sentence, keeping acronyms ("SLA hours"). */
function inSentence(label: string): string {
  return label
    .split(' ')
    .map((word) => (/^[A-Z][A-Z0-9]/.test(word) ? word : word.toLowerCase()))
    .join(' ');
}

function capitalized(text: string): string {
  return text ? text[0]!.toUpperCase() + text.slice(1) : text;
}

export function rowsNoun(spec: EntityRows, plural = false): string {
  return plural ? `${spec.noun}s` : spec.noun;
}

/** The row's name on screen and in messages: "Tier 2". */
export function rowName(spec: EntityRows, index: number): string {
  return `${capitalized(spec.noun)} ${index + 1}`;
}

/** A stored list: an array, or its JSON text. Anything else reads as no rows. */
export function storedItems(value: unknown): readonly unknown[] {
  if (Array.isArray(value)) return value;
  if (typeof value === 'string' && value.trim().startsWith('[')) {
    try {
      const parsed: unknown = JSON.parse(value);
      return Array.isArray(parsed) ? parsed : [];
    } catch {
      return [];
    }
  }
  return [];
}

function isPlainObject(value: unknown): value is EntityRecord {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function asTyped(sub: EntityField, value: unknown): string | boolean {
  if (sub.type === 'boolean') return value === true || value === 'true';
  if (value === null || value === undefined) return '';
  if (sub.type === 'date' && typeof value === 'string')
    return fieldDayOf(value) ?? value.slice(0, 10);
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

/** A stored item as a row draft: through `toRow`, else its own keys (a bare value fills the first field). */
export function rowFromItem(spec: EntityRows, item: unknown): RowDraft {
  const first = spec.fields[0]!.key;
  const row: EntityRecord = spec.toRow
    ? spec.toRow(item)
    : isPlainObject(item) && !spec.scalar
      ? item
      : { [first]: item };
  const draft: Record<string, unknown> = { ...row };
  for (const sub of spec.fields) draft[sub.key] = asTyped(sub, row[sub.key]);
  return draft;
}

/** A new row: each sub-field's default, else empty. */
export function blankRow(spec: EntityRows): RowDraft {
  const draft: Record<string, unknown> = {};
  for (const sub of spec.fields) draft[sub.key] = asTyped(sub, sub.defaultValue);
  return draft;
}

/** The stored value (or a new record's default) as row drafts. */
export function rowsFromValue(field: EntityField, value: unknown): readonly RowDraft[] {
  const spec = rowsSpec(field);
  if (!spec) return [];
  return storedItems(value).map((item) => rowFromItem(spec, item));
}

/** The form's draft of a rows field: its row drafts as JSON text, so equal drafts compare equal. */
export function rowsDraftText(field: EntityField, value: unknown): string {
  return JSON.stringify(rowsFromValue(field, value));
}

export function parseRowsDraft(text: string): readonly RowDraft[] {
  const parsed = storedItems(text);
  return parsed.filter(isPlainObject);
}

/** The sub-fields a row shows, checks and saves. */
export function visibleRowFields(spec: EntityRows, row: RowDraft): readonly EntityRowField[] {
  return spec.fields.filter((sub) => !sub.when || sub.when(row));
}

type Typed = { readonly value: unknown } | { readonly problem: string };

function typedValue(sub: EntityField, raw: unknown, only: boolean): Typed {
  if (sub.type === 'boolean') return { value: raw === true || raw === 'true' };
  const text = typeof raw === 'string' ? raw.trim() : raw == null ? '' : String(raw);
  const name = inSentence(sub.label);
  if (text === '') {
    if (!sub.required) return { value: null };
    if (only) return { problem: 'Fill this in or remove it.' };
    return {
      problem: `${sub.type === 'enum' || sub.type === 'ref' ? 'Choose' : 'Enter'} ${name}.`,
    };
  }
  switch (sub.type) {
    case 'number':
    case 'money':
    case 'percent': {
      const n = Number(text);
      return Number.isFinite(n) ? { value: n } : { problem: `Enter ${name} as a number.` };
    }
    case 'integer': {
      const n = Number(text);
      return Number.isInteger(n) ? { value: n } : { problem: `Enter ${name} as a whole number.` };
    }
    case 'enum':
      return sub.options?.some((o) => o.value === text)
        ? { value: text }
        : { problem: `Choose ${name}.` };
    default:
      return { value: text };
  }
}

/** A row's typed values: its visible sub-fields typed, its other keys as stored. */
function typedRow(
  spec: EntityRows,
  row: RowDraft,
): { readonly typed: EntityRecord; readonly fields: Record<string, string> } {
  const own = new Set(spec.fields.map((sub) => sub.key));
  const typed: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(row)) if (!own.has(key)) typed[key] = value;
  const fields: Record<string, string> = {};
  for (const sub of visibleRowFields(spec, row)) {
    const result = typedValue(sub, row[sub.key], spec.fields.length === 1);
    if ('problem' in result) fields[sub.key] = result.problem;
    else typed[sub.key] = result.value;
  }
  return { typed, fields };
}

function lowerFirst(text: string): string {
  return /^[A-Z][a-z]/.test(text) ? text[0]!.toLowerCase() + text.slice(1) : text;
}

/** Every row's problems, the list's, and the value to save when there are none. */
export function checkRows(field: EntityField, rows: readonly RowDraft[]): RowsCheck {
  const spec = rowsSpec(field);
  if (!spec) return { rows: [], list: null, message: null, value: [] };
  const typed = rows.map((row) => typedRow(spec, row));
  const all = typed.map((t) => t.typed);
  const problems = typed.map(({ typed: values, fields }, index): RowProblems | null => {
    const row =
      Object.keys(fields).length === 0 ? (spec.check?.(values, index, all) ?? null) : null;
    return Object.keys(fields).length > 0 || row ? { fields, row } : null;
  });
  const min = Math.max(spec.min ?? 0, field.required ? 1 : 0);
  const list =
    rows.length < min
      ? `Add at least ${min === 1 ? 'one' : min} ${rowsNoun(spec, min !== 1)}.`
      : spec.max !== undefined && rows.length > spec.max
        ? `Keep at most ${spec.max} ${rowsNoun(spec, spec.max !== 1)}.`
        : null;
  const firstBad = problems.findIndex((p) => p !== null);
  const bad = firstBad >= 0 ? problems[firstBad]! : null;
  const message =
    list ??
    (bad
      ? `${rowName(spec, firstBad)}: ${lowerFirst(Object.values(bad.fields)[0] ?? bad.row ?? '')}`
      : null);
  const first = spec.fields[0]!.key;
  const value = message
    ? null
    : all.map((row) => (spec.toItem ? spec.toItem(row) : spec.scalar ? row[first] : row));
  return { rows: problems, list, message, value };
}
