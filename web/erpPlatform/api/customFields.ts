import type { EntityRecord } from '@linearbits/sdk';

/**
 * A company's own fields on its records. A record keeps them in one
 * `custom_fields` column; here each is a field of the record under
 * `custom_fields.<key>`, so lists, forms and exports handle it as any other.
 */

const COLUMN = 'custom_fields';
export const CUSTOM_FIELD_PREFIX = `${COLUMN}.`;

export type CustomFieldType = 'text' | 'number' | 'date' | 'yes_no' | 'choice';

export interface ErpCustomField {
  readonly id: string;
  /** Empty when every company of the workspace has the field. */
  readonly company_id: string;
  readonly entity: string;
  readonly key: string;
  readonly label: string;
  readonly type: CustomFieldType;
  readonly options: readonly string[];
  readonly help: string;
  readonly required: boolean;
  readonly in_list: boolean;
  readonly position: number;
  readonly retired: boolean;
}

export const isCustomFieldKey = (key: string): boolean => key.startsWith(CUSTOM_FIELD_PREFIX);

/** What the server sent, without entries this build does not understand. */
export function readCustomFields(value: unknown): readonly ErpCustomField[] {
  if (!Array.isArray(value)) return [];
  return (value as Record<string, unknown>[]).flatMap((field): ErpCustomField[] =>
    typeof field?.['key'] === 'string' && typeof field['entity'] === 'string'
      ? [
          {
            ...(field as unknown as ErpCustomField),
            company_id: String(field['company_id'] ?? ''),
            options: Array.isArray(field['options']) ? field['options'].map(String) : [],
          },
        ]
      : [],
  );
}

/** `{ custom_fields: { area } }` → `{ 'custom_fields.area' }`. */
export function spreadCustomFields(record: EntityRecord): EntityRecord {
  const values = record?.[COLUMN];
  if (!values || typeof values !== 'object' || Array.isArray(values)) return record;
  const { [COLUMN]: _stored, ...rest } = record;
  const out: Record<string, unknown> = rest;
  for (const [key, value] of Object.entries(values)) out[CUSTOM_FIELD_PREFIX + key] = value;
  return out as EntityRecord;
}

/** The other way round, for a save. */
export function gatherCustomFields(
  record: Readonly<Record<string, unknown>>,
): Record<string, unknown> {
  const keys = Object.keys(record).filter(isCustomFieldKey);
  if (keys.length === 0) return { ...record };
  const out: Record<string, unknown> = {};
  const values: Record<string, unknown> = {
    ...(record[COLUMN] as Record<string, unknown> | undefined),
  };
  for (const [key, value] of Object.entries(record)) {
    if (isCustomFieldKey(key)) values[key.slice(CUSTOM_FIELD_PREFIX.length)] = value;
    else out[key] = value;
  }
  out[COLUMN] = values;
  return out;
}

/** The columns to ask a list for: every custom field comes with the one column that holds them. */
export function customFieldColumns(
  fields: readonly string[] | undefined,
): readonly string[] | undefined {
  if (!fields?.some(isCustomFieldKey)) return fields;
  return [...new Set(fields.map((field) => (isCustomFieldKey(field) ? COLUMN : field)))];
}
