import {
  coerceFormValue,
  FieldValueError,
  inputValueOf,
  type ErpEntityField,
  type ErpRecord,
} from './entity';
import type { ErpFormDefaultContext } from './formDefaults';

/** What a form's inputs hold, by field. */
export type FormDraft = Record<string, string | boolean>;

export function initialDraft(
  fields: readonly ErpEntityField[],
  record: ErpRecord | null,
  seed: ErpRecord | null,
  defaultContext?: ErpFormDefaultContext,
): FormDraft {
  const draft: FormDraft = {};
  const isNew = record === null;
  for (const field of fields) {
    const value = record ? record[field.key] : seed?.[field.key];
    draft[field.key] =
      field.type === 'boolean'
        ? value === undefined || value === null
          ? isNew && field.defaultValue === true
          : value === true
        : inputValueOf(field, value, isNew, defaultContext);
  }
  return draft;
}

export interface AppliedTemplate {
  readonly draft: FormDraft;
  /** What the form would hold had nothing been typed: the next template is laid over this. */
  readonly base: FormDraft;
  /** Fields the template sets that already held something typed, which stayed. */
  readonly kept: readonly ErpEntityField[];
}

/**
 * Lay a template's `values` over a form. Whatever was typed since `base` stays;
 * a field the template does not name goes back to its starting value.
 */
export function applyTemplateValues({
  fields,
  initial,
  base,
  draft,
  values,
  defaultContext,
}: {
  readonly fields: readonly ErpEntityField[];
  readonly initial: FormDraft;
  readonly base: FormDraft;
  readonly draft: FormDraft;
  readonly values: Readonly<Record<string, unknown>>;
  readonly defaultContext?: ErpFormDefaultContext | undefined;
}): AppliedTemplate {
  const named = fields.filter(
    (field) => values[field.key] !== undefined && values[field.key] !== null,
  );
  const nextBase: FormDraft = {
    ...initial,
    ...initialDraft(named, null, values as ErpRecord, defaultContext),
  };
  const next: FormDraft = { ...nextBase };
  const kept: ErpEntityField[] = [];
  for (const field of fields) {
    const typed = draft[field.key];
    if (typed === undefined || typed === base[field.key]) continue;
    next[field.key] = typed;
    if (typed !== nextBase[field.key] && named.includes(field)) kept.push(field);
  }
  return { draft: next, base: nextBase, kept };
}

/** The draft as a record; a value that cannot be read yet is left out. */
export function draftRecord(
  fields: readonly ErpEntityField[],
  draft: FormDraft,
): Record<string, unknown> {
  const record: Record<string, unknown> = {};
  for (const field of fields) {
    const raw = draft[field.key];
    if (raw === undefined) continue;
    try {
      const value = coerceFormValue(field, raw);
      if (value !== null) record[field.key] = value;
    } catch (err) {
      if (!(err instanceof FieldValueError)) throw err;
    }
  }
  return record;
}
