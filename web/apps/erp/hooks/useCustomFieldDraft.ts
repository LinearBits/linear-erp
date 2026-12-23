import { useState } from 'react';
import { CUSTOM_FIELD_PREFIX } from '@erp-platform/api/customFields';
import { coerceFormValue, type ErpEntityField } from '@erp/kit/entity';
import { useCustomFields } from './useRoleView';

export interface CustomFieldDraft {
  /** The fields the viewer may fill in. */
  readonly fields: readonly ErpEntityField[];
  readonly draft: Readonly<Record<string, string>>;
  readonly dirty: boolean;
  readonly set: (key: string, value: string) => void;
  readonly reset: () => void;
  /** What is missing, for a form the browser does not check. */
  readonly problems: () => readonly string[];
  /** What a new record is saved with; nothing when the company has no such fields. */
  readonly values: () => { readonly custom_fields?: Readonly<Record<string, unknown>> };
}

/**
 * The company's own fields of a record a screen of its own creates (an order, a
 * bill). `change` is for a form that changes many records at once: a blank
 * field leaves theirs as it is. `start` holds the values of the record a new one
 * is copied from, by field key.
 */
export function useCustomFieldDraft(
  entity: string,
  {
    change = false,
    start = {},
  }: { readonly change?: boolean; readonly start?: Readonly<Record<string, string>> } = {},
): CustomFieldDraft {
  const fields = useCustomFields(entity)
    .filter((field) => !field.readOnly)
    .map((field) => (change ? { ...field, required: false } : field));
  // A page that switches what it creates (an order, an invoice) starts afresh.
  const [held, setHeld] = useState<{ entity: string; draft: Readonly<Record<string, string>> }>({
    entity,
    draft: start,
  });
  const draft = held.entity === entity ? held.draft : {};
  return {
    fields,
    draft,
    dirty: fields.some((field) => Boolean(draft[field.key]?.trim())),
    set: (key, value) =>
      setHeld((now) => ({
        entity,
        draft: { ...(now.entity === entity ? now.draft : {}), [key]: value },
      })),
    reset: () => setHeld({ entity, draft: start }),
    problems: () =>
      fields
        .filter((field) => field.required && !draft[field.key]?.trim())
        .map((field) => `Fill in ${field.label}.`),
    values: () => {
      const filled = fields.flatMap((field) => {
        const value = coerceFormValue(field, draft[field.key] ?? '');
        return value === null ? [] : [[field.key.slice(CUSTOM_FIELD_PREFIX.length), value]];
      });
      // Named even when empty, so the server asks for the ones that are required.
      return fields.length === 0 || (change && filled.length === 0)
        ? {}
        : { custom_fields: Object.fromEntries(filled) as Record<string, unknown> };
    },
  };
}
