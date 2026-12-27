import { entityNoun, humanize } from '@erp/kit/entity';
import { CUSTOM_GROUP } from './fieldGroups';
import { objects, record, strings, text } from './value';

/** The fields of a record type (`GET /record-fields/{entityType}`), by the name people know them by. */

export const FIELD_KINDS = [
  'text',
  'number',
  'yes_no',
  'date',
  'datetime',
  'data',
  'record',
] as const;
export type FieldKind = (typeof FIELD_KINDS)[number];

/** A field somebody can choose: of a record, or of what a step answered. */
export interface FieldChoice {
  readonly name: string;
  readonly label: string;
  /** What it holds; absent when nobody declared it. */
  readonly kind?: FieldKind | undefined;
  /** The type of the record an id field points at. */
  readonly record?: string | undefined;
  /** The values the field takes, when they are a fixed set. */
  readonly options?: readonly string[] | undefined;
}

export interface RecordField extends FieldChoice {
  readonly kind: FieldKind;
}

export function isFieldKind(value: unknown): value is FieldKind {
  return (FIELD_KINDS as readonly unknown[]).includes(value);
}

/**
 * `customer_id` reads "Customer", `credit_limit` "Credit limit", `customer.tier`
 * "Customer, tier", and a field the company made itself by its own name alone.
 */
export function fieldText(name: string): string {
  const parts = name.replace(/_id$/, '').split('.');
  return humanize(
    parts.filter((part, i) => part !== CUSTOM_GROUP || i === parts.length - 1).join(', '),
  );
}

/** The same for an answer of a step: `record.credit_limit` and `output.tier` read "Credit limit" and "Tier". */
export const answerText = (path: string): string =>
  fieldText(path.replace(/^(?:record|output|data)\./, ''));

export function parseRecordFields(payload: unknown): RecordField[] {
  return objects<Record<string, unknown>>(record(payload)['fields']).flatMap((raw) => {
    const name = text(raw['name']).trim();
    // The fields the company made itself are listed one by one; this is all of them in one.
    if (!name || name === CUSTOM_GROUP) return [];
    const kind = raw['kind'];
    const target = text(raw['record']);
    const options = strings(raw['options']);
    return [
      {
        name,
        label: text(raw['label']).trim() || fieldText(name),
        kind: isFieldKind(kind) ? kind : 'text',
        ...(target ? { record: target } : {}),
        ...(options.length > 0 ? { options } : {}),
      },
    ];
  });
}

export function findField<T extends FieldChoice>(
  fields: readonly T[] | null | undefined,
  name: string,
): T | undefined {
  return fields?.find((field) => field.name === name);
}

/** What a stored value of a field reads as: a status in words, everything else as it is. */
export const optionText = (value: string): string => humanize(value);

/** Columns the ERP fills in itself; a step that writes a record is not offered them. */
const SELF_FILLED: ReadonlySet<string> = new Set([
  'id',
  'created_at',
  'updated_at',
  'created_by',
  'created_by_id',
  'updated_by',
  'updated_by_id',
  'version',
  'archived',
  'archived_at',
  'archived_by_id',
  'archive_reason',
  'voided',
  'voided_at',
  'voided_by_id',
]);

export const writableFields = (fields: readonly RecordField[]): readonly RecordField[] =>
  fields.filter((field) => !SELF_FILLED.has(field.name));

/** "a sales order", "an expense": a record type inside a sentence. */
export function aRecord(entityType: string): string {
  const noun = entityNoun(entityType);
  if (!noun) return 'a record';
  const vowel = /^[aeiou]/.test(noun) && !/^(user|unit|one)/.test(noun);
  return `${vowel ? 'an' : 'a'} ${noun}`;
}
