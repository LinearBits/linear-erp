import type { RuleField } from '../lib/ruleFields';
import { cellText, cellValue, splitList, unquoted } from './cells';

/** What a rule is tried with, as it is typed: the text of a cell by the field's name. */
export type TypedValues = Readonly<Record<string, string>>;

const isDocument = (field: RuleField) => field.kind === 'data';
const isMany = (field: RuleField) => field.kind === 'list' || field.kind === 'roles';

/** The value a typed text stands for in `field`. Throws an `Error` that names the field. */
export function typedValue(field: RuleField, raw: string): unknown {
  const text = raw.trim();
  if (isDocument(field) || (isMany(field) && text.startsWith('['))) {
    try {
      return JSON.parse(text) as unknown;
    } catch (err) {
      throw new Error(`${field.label} is not written as JSON yet.`, { cause: err });
    }
  }
  if (isMany(field)) return splitList(text).map(unquoted);
  if (field.kind === 'number') {
    const value = cellValue(text);
    if (typeof value !== 'number') throw new Error(`${field.label} has to be a number.`);
    return value;
  }
  if (field.kind === 'yes_no') return text === 'true';
  return field.kind === 'any' ? cellValue(text) : unquoted(text);
}

/** `{ "customer.tier": "gold" }` as the rule gets it: `{ customer: { tier: "gold" } }`. */
function nested(entries: readonly (readonly [string, unknown])[]): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [path, value] of entries) {
    const parts = path.split('.');
    const last = parts.pop() ?? path;
    let at = out;
    for (const part of parts) {
      const inner = at[part];
      const next: Record<string, unknown> =
        inner !== null && typeof inner === 'object' && !Array.isArray(inner)
          ? { ...(inner as Record<string, unknown>) }
          : {};
      at[part] = next;
      at = next;
    }
    at[last] = value;
  }
  return out;
}

/** What was typed for `fields`, ready to send. A field left empty is not told to the rule. */
export function requestValues(
  fields: readonly RuleField[],
  typed: TypedValues,
): Record<string, unknown> {
  return nested(
    fields.flatMap((field) => {
      const raw = typed[field.path] ?? '';
      return raw.trim() === '' ? [] : [[field.path, typedValue(field, raw)] as const];
    }),
  );
}

/** The value at a dotted name. */
export function valueAt(values: Readonly<Record<string, unknown>>, path: string): unknown {
  return path
    .split('.')
    .reduce<unknown>(
      (at, part) =>
        at !== null && typeof at === 'object' ? (at as Record<string, unknown>)[part] : undefined,
      values,
    );
}

/** A value as the form shows it before anybody types. */
export const typedText = (field: RuleField, value: unknown): string =>
  value === undefined || value === null
    ? ''
    : isDocument(field)
      ? JSON.stringify(value, null, 2)
      : cellText(value);

/** The form filled in with a sample of what the rule is told. */
export const typedSample = (
  fields: readonly RuleField[],
  sample: Readonly<Record<string, unknown>>,
): TypedValues =>
  Object.fromEntries(
    fields
      .map((field) => [field.path, typedText(field, valueAt(sample, field.path))] as const)
      .filter(([, text]) => text !== ''),
  );

const isPlainObject = (value: unknown): value is Record<string, unknown> =>
  value !== null && typeof value === 'object' && !Array.isArray(value);

/** `{ customer: { tier: "gold" } }` as names and values: `customer.tier`, "gold". */
export function flatValues(
  values: Readonly<Record<string, unknown>>,
  prefix = '',
): readonly (readonly [path: string, value: unknown])[] {
  return Object.entries(values).flatMap(([name, value]) => {
    const path = prefix ? `${prefix}.${name}` : name;
    return isPlainObject(value) && Object.keys(value).length > 0
      ? flatValues(value, path)
      : [[path, value] as const];
  });
}
