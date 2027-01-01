import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  coerceFormValue,
  FieldValueError,
  formFields,
  inputValueOf,
  isQuickCreateField,
  nounInSentence,
  titleFieldOf,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { applyTemplateValues, draftRecord, initialDraft, type FormDraft } from '@erp/kit/formDraft';
import {
  fieldPlaceholder,
  recordFacts,
  resolveRecordValues,
  type RecordValues,
} from '@erp/kit/recordTemplates';
import { createEntity } from '@erp-platform/api/client';
import { createRetryKey } from '@erp/kit/retryKey';
import { isCustomFieldKey } from '@erp-platform/api/customFields';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useRoleSurface } from '@erp/hooks/useRoleView';
import { EntityFormTemplates } from './EntityFormTemplates';
import { ErpFormError, focusFirstInvalid } from './ErpFormError';
import { SelectOrCustomInput } from './SelectOrCustomInput';
import { Sheet, SheetCancel } from './Sheet';
import type { RecordTemplate } from './useRecordTemplates';

const MAX_INLINE_FIELDS = 6;

/**
 * Picks the compact subset of create fields suitable for inline creation inside
 * a `RefPicker` (all required simple fields plus the primary title/name field,
 * excluding nested `ref` or `rows` fields to avoid recursive pickers).
 */
export function selectInlineCreateFields(surface: ErpEntitySurface): readonly ErpEntityField[] {
  const titleKey = titleFieldOf(surface);
  const eligible = formFields(surface, true).filter(isQuickCreateField);
  const required = eligible.filter((f) => f.required || f.key === titleKey);
  if (required.length >= MAX_INLINE_FIELDS) return required;
  const pickedKeys = new Set(required.map((f) => f.key));
  const extras = eligible
    .filter((f) => !pickedKeys.has(f.key))
    .slice(0, Math.max(0, 3 - required.length));
  return [...required, ...extras];
}

/**
 * Compact nested creation sheet launched directly from `RefPicker` ("+ New …")
 * so users can create a missing Customer, Vendor, Category, or Warehouse
 * without leaving or losing their parent form (ported from archived
 * `InlineCreateDialog`).
 */
export function InlineCreateSheet({
  open,
  surface,
  initialQuery,
  baseFilter,
  onClose,
  onCreated,
}: {
  readonly open: boolean;
  readonly surface: ErpEntitySurface;
  readonly initialQuery?: string | undefined;
  readonly baseFilter?: Readonly<Record<string, string | number | boolean>> | undefined;
  readonly onClose: () => void;
  readonly onCreated: (record: ErpRecord) => void;
}) {
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const shown = useRoleSurface(surface);
  const fields = useMemo(() => selectInlineCreateFields(shown), [shown]);
  const titleKey = titleFieldOf(surface);

  const buildInitial = (): FormDraft => {
    const out: FormDraft = {};
    for (const field of fields) {
      if (field.type === 'boolean') {
        out[field.key] = field.defaultValue === true;
      } else if (field.key === titleKey && initialQuery?.trim()) {
        out[field.key] = initialQuery.trim();
      } else {
        out[field.key] = inputValueOf(field, undefined, true);
      }
    }
    return out;
  };

  const [initial, setInitial] = useState<FormDraft>(buildInitial);
  const [draft, setDraft] = useState(initial);
  // The words searched for count as typed, so a template cannot replace them.
  const untyped = (values: FormDraft): FormDraft =>
    initialQuery?.trim() ? { ...values, [titleKey]: '' } : values;
  const [base, setBase] = useState(() => untyped(initial));
  const [template, setTemplate] = useState<RecordTemplate | null>(null);
  const [kept, setKept] = useState<readonly ErpEntityField[]>([]);
  /** What the template sets on fields this short form leaves out. */
  const [beyond, setBeyond] = useState<RecordValues>({});
  const [saving, setSaving] = useState(false);
  const submittingRef = useRef(false);
  const [createKey] = useState(createRetryKey);
  const wasOpenRef = useRef(false);
  const lastEntityRef = useRef(surface.entity);
  const [error, setError] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<{ key: string; message: string } | null>(null);

  useEffect(() => {
    if (open && (!wasOpenRef.current || lastEntityRef.current !== surface.entity)) {
      const next = buildInitial();
      setInitial(next);
      setDraft(next);
      setBase(untyped(next));
      setTemplate(null);
      setKept([]);
      setBeyond({});
      setError(null);
      setFieldError(null);
      createKey.settle();
    }
    wasOpenRef.current = open;
    lastEntityRef.current = surface.entity;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, surface.entity, initialQuery]);

  useEffect(() => {
    if (fieldError) focusFirstInvalid(formRef.current);
  }, [fieldError]);

  const applyTemplate = (next: RecordTemplate | null) => {
    const values = next ? resolveRecordValues(next.payload) : {};
    const applied = applyTemplateValues({ fields, initial, base, draft, values });
    const shownKeys = new Set(fields.map((field) => field.key));
    const more = formFields(shown, true).filter(
      ({ key }) => !shownKeys.has(key) && values[key] !== undefined && values[key] !== null,
    );
    setTemplate(next);
    setBase(applied.base);
    setDraft(applied.draft);
    setKept(applied.kept);
    // Read as the full form would, so a clock time is sent as the same instant from both.
    setBeyond(draftRecord(more, initialDraft(more, null, values as ErpRecord)));
  };
  const beyondRows = useMemo(() => [beyond], [beyond]);
  const alsoSets = recordFacts(shown, beyond, {
    refLabels: useRefLabels(shown.fields, beyondRows),
  });

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    // React carries a submit through the sheet's portal to the form the picker
    // sits in, which would save that form as well.
    event.stopPropagation();
    if (submittingRef.current || saving) return;
    const payload: Record<string, unknown> = { ...beyond, ...surface.baseFilter, ...baseFilter };
    if (shown.fields.some((field) => isCustomFieldKey(field.key))) payload['custom_fields'] = {};
    try {
      for (const field of fields) {
        const raw = draft[field.key];
        if (raw === undefined || (!field.required && raw === '')) continue;
        payload[field.key] = coerceFormValue(field, raw);
      }
    } catch (err) {
      if (err instanceof FieldValueError) {
        setFieldError({ key: err.field.key, message: err.message });
        return;
      }
      setError(err instanceof Error ? err.message : 'Check the values and try again.');
      return;
    }

    submittingRef.current = true;
    setSaving(true);
    setError(null);
    setFieldError(null);
    try {
      const created = await createEntity(
        surface.entity,
        payload,
        createKey.keyFor(JSON.stringify(payload)),
      );
      createKey.settle();
      invalidateErpResources(`entity:${surface.entity}:`);
      toast.push(`${surface.noun} created`, 'success');
      onCreated(created);
      onClose();
    } catch (err) {
      createKey.settle(err);
      setError(
        err instanceof Error ? err.message : `Could not create ${nounInSentence(surface.noun)}.`,
      );
    } finally {
      submittingRef.current = false;
      setSaving(false);
    }
  };

  return (
    <Sheet
      open={open}
      size="lg"
      onClose={onClose}
      dirty={Object.keys(draft).some((key) => draft[key] !== initial[key])}
      busy={saving}
      title={`New ${nounInSentence(surface.noun)}`}
      subtitle="Create and select without leaving this form"
      footer={
        <>
          <SheetCancel />
          <Btn variant="primary" type="submit" form={formId} loading={saving}>
            {saving ? 'Creating…' : `Create ${nounInSentence(surface.noun)}`}
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        ref={formRef}
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <EntityFormTemplates
          surface={shown}
          activeId={template?.id ?? null}
          kept={kept}
          onPick={applyTemplate}
          onReplaceKept={() => {
            setDraft((prev) => ({
              ...prev,
              ...Object.fromEntries(kept.map((field) => [field.key, base[field.key] ?? ''])),
            }));
            setKept([]);
          }}
        />
        {alsoSets.length > 0 && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            Also sets {alsoSets.map((fact) => `${fact.label}: ${fact.display}`).join(', ')}.
          </p>
        )}
        {fields.map((field) => {
          const val = draft[field.key] ?? (field.type === 'boolean' ? false : '');
          const errMsg = fieldError?.key === field.key ? fieldError.message : undefined;
          const setVal = (next: string | boolean) => {
            setFieldError((curr) => (curr?.key === field.key ? null : curr));
            setDraft((prev) => ({ ...prev, [field.key]: next }));
          };
          return (
            <Field
              key={field.key}
              label={field.label}
              required={field.required === true}
              {...(field.hint ? { hint: field.hint } : {})}
              {...(errMsg ? { error: errMsg } : {})}
            >
              {field.type === 'boolean' ? (
                <label className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={val === true}
                    onChange={(e) => setVal(e.target.checked)}
                    className="size-4 accent-[var(--accent)]"
                  />
                  <span>{val === true ? 'Yes' : 'No'}</span>
                </label>
              ) : field.type === 'enum' || (field.options && field.options.length > 0) ? (
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  required={field.required === true}
                  value={String(val)}
                  onChange={(e) => setVal(e.target.value)}
                >
                  {field.required ? (
                    <option value="" disabled hidden>
                      Choose…
                    </option>
                  ) : (
                    <option value="">—</option>
                  )}
                  {field.options
                    ?.filter((opt) => opt.selectable !== false)
                    .map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                </select>
              ) : field.suggestions && field.suggestions.length > 0 ? (
                <SelectOrCustomInput
                  name={field.key}
                  value={String(val)}
                  suggestions={field.suggestions}
                  required={field.required === true}
                  placeholder={field.placeholder}
                  onChange={setVal}
                />
              ) : field.type === 'longtext' ? (
                <TextArea
                  rows={3}
                  required={field.required === true}
                  value={String(val)}
                  placeholder={fieldPlaceholder(field)}
                  onChange={(e) => setVal(e.target.value)}
                />
              ) : (
                <TextInput
                  type={
                    field.type === 'email'
                      ? 'email'
                      : field.type === 'phone'
                        ? 'tel'
                        : field.type === 'date'
                          ? 'date'
                          : field.type === 'number' ||
                              field.type === 'integer' ||
                              field.type === 'money' ||
                              field.type === 'percent'
                            ? 'number'
                            : 'text'
                  }
                  step={
                    field.type === 'number' || field.type === 'money' || field.type === 'percent'
                      ? 'any'
                      : undefined
                  }
                  required={field.required === true}
                  value={String(val)}
                  placeholder={fieldPlaceholder(field)}
                  onChange={(e) => setVal(e.target.value)}
                />
              )}
            </Field>
          );
        })}
      </form>
    </Sheet>
  );
}
