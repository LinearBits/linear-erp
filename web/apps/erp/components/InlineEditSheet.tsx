import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Skeleton,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  coerceFormValue,
  FieldValueError,
  formFields,
  inputValueOf,
  isFieldEditable,
  isQuickCreateField,
  nounInSentence,
  pickRecordLabel,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import type { FormDraft } from '@erp/kit/formDraft';
import { fieldPlaceholder } from '@erp/kit/recordTemplates';
import { getEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useRoleSurface } from '@erp/hooks/useRoleView';
import { LoadFailed } from './CommerceBlocks';
import { ErpFormError, focusFirstInvalid } from './ErpFormError';
import { SelectOrCustomInput } from './SelectOrCustomInput';
import { Sheet, SheetCancel } from './Sheet';

const MAX_INLINE_EDIT_FIELDS = 10;

/**
 * Selects the practical subset of editable scalar fields for quick inline edits
 * from a dropdown or POS strip without pulling in recursive `ref` pickers.
 */
export function selectInlineEditFields(
  surface: ErpEntitySurface,
  record: ErpRecord | null,
): readonly ErpEntityField[] {
  return formFields(surface, false)
    .filter((f) => isQuickCreateField(f) && isFieldEditable(surface, f, record))
    .slice(0, MAX_INLINE_EDIT_FIELDS);
}

/**
 * Compact inline edit sheet launched from a `RefPicker` row's SVG edit button
 * (or POS customer bar) so users can update a customer or reference record
 * without losing their current cart or parent form.
 */
export function InlineEditSheet({
  open,
  surface,
  recordId,
  onClose,
  onUpdated,
}: {
  readonly open: boolean;
  readonly surface: ErpEntitySurface;
  readonly recordId: string;
  readonly onClose: () => void;
  readonly onUpdated?: ((record: ErpRecord) => void) | undefined;
}) {
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const shown = useRoleSurface(surface);

  const loaded = useErpResource(
    open && recordId ? `entity:${surface.entity}:inline-edit:${recordId}` : null,
    (signal) => getEntity(surface.entity, recordId, signal),
  );
  const record = loaded.data ?? null;
  const fields = useMemo(() => selectInlineEditFields(shown, record), [shown, record]);

  const [initial, setInitial] = useState<FormDraft>({});
  const [draft, setDraft] = useState<FormDraft>({});
  const [seededKey, setSeededKey] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<{ key: string; message: string } | null>(null);

  const recordSig = record ? `${recordId}:${String(record['updated_at'] ?? '')}` : '';
  useEffect(() => {
    if (!open) {
      setSeededKey('');
      setInitial({});
      setDraft({});
      setError(null);
      setFieldError(null);
      return;
    }
    if (!record || recordSig === seededKey) return;
    const next: FormDraft = {};
    for (const field of fields) {
      next[field.key] = inputValueOf(field, record[field.key], false);
    }
    setInitial(next);
    setDraft(next);
    setSeededKey(recordSig);
    setError(null);
    setFieldError(null);
  }, [open, record, recordSig, seededKey, fields]);

  useEffect(() => {
    if (fieldError) focusFirstInvalid(formRef.current);
  }, [fieldError]);

  const changedKeys = useMemo(
    () => fields.filter((f) => draft[f.key] !== initial[f.key]).map((f) => f.key),
    [fields, draft, initial],
  );

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    event.stopPropagation();
    if (!record || saving) return;
    if (changedKeys.length === 0) {
      onClose();
      return;
    }
    const patch: Record<string, unknown> = {};
    try {
      for (const field of fields) {
        if (!changedKeys.includes(field.key)) continue;
        const raw = draft[field.key];
        if (raw === undefined) continue;
        patch[field.key] = raw === '' && !field.required ? null : coerceFormValue(field, raw);
      }
    } catch (err) {
      if (err instanceof FieldValueError) {
        setFieldError({ key: err.field.key, message: err.message });
        return;
      }
      setError(err instanceof Error ? err.message : 'Check the values and try again.');
      return;
    }

    setSaving(true);
    setError(null);
    setFieldError(null);
    try {
      const updatedAt = typeof record['updated_at'] === 'string' ? record['updated_at'] : undefined;
      const updated = await updateEntity(surface.entity, recordId, patch, updatedAt);
      invalidateErpResources(`entity:${surface.entity}:`);
      if (surface.entity === 'Customer') {
        invalidateErpResources('pos:customer:');
        invalidateErpResources('pos:c360:');
      }
      toast.push(`${surface.noun} updated`, 'success');
      onUpdated?.(updated);
      onClose();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : `Could not update ${nounInSentence(surface.noun)}.`,
      );
    } finally {
      setSaving(false);
    }
  };

  return (
    <Sheet
      open={open}
      onClose={onClose}
      dirty={changedKeys.length > 0}
      busy={saving}
      title={record ? `Edit ${pickRecordLabel(record)}` : `Edit ${nounInSentence(surface.noun)}`}
      subtitle="Update details without leaving this screen"
      footer={
        <>
          <SheetCancel />
          <Btn
            variant="primary"
            type="submit"
            form={formId}
            loading={saving}
            disabled={!record || changedKeys.length === 0}
          >
            {saving ? 'Saving…' : 'Save changes'}
          </Btn>
        </>
      }
    >
      {loaded.error && !record ? (
        <LoadFailed
          what={nounInSentence(surface.noun)}
          error={loaded.error}
          onRetry={loaded.reload}
        />
      ) : !record ? (
        <Skeleton className="h-64 w-full" ariaLabel={`Loading ${nounInSentence(surface.noun)}`} />
      ) : (
        <form
          id={formId}
          ref={formRef}
          onSubmit={(e) => void submit(e)}
          className="flex flex-col gap-3"
        >
          {error && <ErpFormError>{error}</ErpFormError>}
          {fields.length === 0 ? (
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
              No editable fields are available for your role on this record.
            </p>
          ) : (
            fields.map((field) => {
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
                    <label className="flex cursor-pointer items-center gap-2">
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
                      {!(field.options ?? []).some(
                        (opt) =>
                          (opt.selectable !== false || opt.value === String(val)) &&
                          opt.value === String(val),
                      ) &&
                        String(val) !== '' && <option value={String(val)}>{String(val)}</option>}
                      {field.options
                        ?.filter((opt) => opt.selectable !== false || opt.value === String(val))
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
                        field.type === 'number' ||
                        field.type === 'money' ||
                        field.type === 'percent'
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
            })
          )}
        </form>
      )}
    </Sheet>
  );
}
