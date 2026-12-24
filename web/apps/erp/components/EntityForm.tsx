import {
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
} from 'react';
import { Undo2Icon } from 'lucide-react';
import { cn, Field, focusRing, INPUT_CLS, TextArea, TextInput } from '@linearbits/sdk/ui';
import { isCustomFieldKey } from '@erp-platform/api/customFields';
import {
  coerceFormValue,
  isFieldEditable,
  FieldValueError,
  formFields,
  inputValueOf,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpFormPreset,
  type ErpRecord,
} from '@erp/kit/entity';
import { splitAdvanced } from '@erp/kit/advancedFields';
import type { ErpFormDefaultContext } from '@erp/kit/formDefaults';
import { rowsSpec } from '@erp/kit/rows';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { AdvancedOptions } from './AdvancedOptions';
import { EntityFormPresets } from './EntityFormPresets';
import { ErpFormError, focusFirstInvalid } from './ErpFormError';
import { RefPicker } from './RefPicker';
import { RowsField } from './RowsField';
import { SelectOrCustomInput } from './SelectOrCustomInput';
import { UnitValuePicker } from './UnitValuePicker';
import './recordForm.css';

type Draft = Record<string, string | boolean>;

function initialDraft(
  fields: readonly ErpEntityField[],
  record: ErpRecord | null,
  seed: ErpRecord | null,
  defaultContext?: ErpFormDefaultContext,
): Draft {
  const draft: Draft = {};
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

function inputType(field: ErpEntityField): string {
  switch (field.type) {
    case 'number':
    case 'integer':
    case 'money':
    case 'percent':
      return 'number';
    case 'date':
      return 'date';
    case 'datetime':
      return 'datetime-local';
    case 'email':
      return 'email';
    case 'phone':
      return 'tel';
    case 'url':
      return 'url';
    default:
      return 'text';
  }
}

/**
 * One field's input, by type: the same control in forms and in action prompts.
 * A surrounding `Field` links it to its hint or error through the ARIA props.
 */
export function FieldInput({
  field,
  value,
  onChange,
  disabled = false,
  isNew = false,
  onAutoSelect,
  'aria-describedby': describedBy,
  'aria-invalid': invalid,
}: {
  readonly field: ErpEntityField;
  readonly value: string | boolean;
  readonly onChange: (value: string | boolean) => void;
  readonly disabled?: boolean;
  readonly isNew?: boolean;
  readonly onAutoSelect?: ((id: string) => void) | undefined;
  readonly 'aria-describedby'?: string | undefined;
  readonly 'aria-invalid'?: boolean | undefined;
}) {
  const aria = {
    'aria-describedby': describedBy,
    'aria-invalid': invalid || undefined,
  };
  const common = {
    ...aria,
    disabled,
    name: field.key,
    required: field.required === true,
    'aria-required': field.required === true,
  };
  if (field.type === 'boolean') {
    return (
      <span className="flex items-center gap-2">
        <input
          {...aria}
          type="checkbox"
          className="size-4 accent-[var(--accent)]"
          checked={value === true}
          disabled={disabled}
          onChange={(e) => onChange(e.target.checked)}
          name={field.key}
        />
        <span className="text-ink3">{value === true ? 'Yes' : 'No'}</span>
      </span>
    );
  }
  if (field.refEntity === 'UnitOfMeasure' && field.refValueField) {
    return (
      <UnitValuePicker
        name={field.key}
        value={String(value)}
        required={field.required === true}
        disabled={disabled}
        placeholder={field.placeholder}
        onChange={onChange}
        aria-describedby={describedBy}
        aria-invalid={invalid}
      />
    );
  }
  if (field.type === 'enum' || (field.options && field.options.length > 0)) {
    const strVal = String(value);
    const selectable =
      field.options?.filter((option) => option.selectable !== false || option.value === strVal) ??
      [];
    const hasCurrent = strVal === '' || selectable.some((option) => option.value === strVal);
    return (
      <select
        {...common}
        className={cn(
          INPUT_CLS,
          'erp-select border-border-control bg-field hover:border-border-control-hover',
        )}
        value={strVal}
        onChange={(e) => onChange(e.target.value)}
      >
        {field.required ? (
          <option value="" disabled hidden>
            Choose…
          </option>
        ) : (
          <option value="">—</option>
        )}
        {!hasCurrent && <option value={strVal}>{strVal}</option>}
        {selectable.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    );
  }
  if (field.suggestions && field.suggestions.length > 0) {
    return (
      <SelectOrCustomInput
        name={field.key}
        value={String(value)}
        suggestions={field.suggestions}
        required={field.required === true}
        disabled={disabled}
        placeholder={field.placeholder}
        onChange={onChange}
        aria-describedby={describedBy}
        aria-invalid={invalid}
      />
    );
  }
  if (rowsSpec(field)) {
    return (
      <RowsField
        field={field}
        value={String(value)}
        disabled={disabled}
        Input={FieldInput}
        onChange={onChange}
      />
    );
  }
  if (field.type === 'ref' && field.refEntity) {
    return (
      <RefPicker
        entity={field.refEntity}
        filter={field.refFilter}
        name={field.key}
        label={field.label}
        value={String(value)}
        required={field.required === true}
        autoSelect={isNew ? field.autoSelect : undefined}
        onAutoSelect={onAutoSelect}
        placeholder={field.placeholder}
        onChange={onChange}
        aria-describedby={describedBy}
        aria-invalid={invalid}
      />
    );
  }
  if (field.type === 'longtext' || field.type === 'json') {
    return (
      <TextArea
        {...common}
        rows={field.type === 'longtext' ? 3 : 6}
        className={cn(
          'border-border-control bg-field hover:border-border-control-hover',
          field.type !== 'longtext' && 'font-mono',
        )}
        value={String(value)}
        placeholder={field.placeholder}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  }
  return (
    <TextInput
      {...common}
      type={inputType(field)}
      className="border-border-control bg-field hover:border-border-control-hover"
      step={
        field.type === 'integer'
          ? 1
          : field.type === 'number' || field.type === 'money' || field.type === 'percent'
            ? 'any'
            : undefined
      }
      value={String(value)}
      placeholder={
        field.placeholder ??
        (field.type === 'ref' ? `${field.refEntity ?? 'Record'} ID` : undefined)
      }
      onChange={(e) => onChange(e.target.value)}
    />
  );
}

/**
 * Create / edit form for one entity surface. Submits only the editable fields,
 * typed per field, so a read-only column never round-trips.
 */
export function EntityForm({
  surface,
  record,
  formId,
  onSubmit,
  onDirtyChange,
  onChangedCountChange,
  error,
  seed,
}: {
  readonly surface: ErpEntitySurface;
  readonly record: ErpRecord | null;
  /** Starting values for a new record (a duplicate of another). */
  readonly seed?: ErpRecord | null | undefined;
  readonly formId: string;
  readonly onSubmit: (payload: Record<string, unknown>) => void;
  /** Whether the draft differs from what the form opened with. */
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
  /** How many fields currently differ from what the form opened with. */
  readonly onChangedCountChange?: ((changedCount: number) => void) | undefined;
  readonly error?: string | null | undefined;
}) {
  const isNew = record === null;
  const company = useErpCompany();
  const defaultContext = useMemo<ErpFormDefaultContext>(
    () => ({ currency: company?.currency, timezone: company?.timezone }),
    [company?.currency, company?.timezone],
  );
  const fields = formFields(surface, isNew);
  const formRef = useRef<HTMLFormElement>(null);
  const restoreFocus = useRef<HTMLElement | null>(null);
  const [initial, setInitial] = useState<Draft>(() =>
    initialDraft(fields, record, seed ?? null, defaultContext),
  );
  const [defaults] = useState<Draft>(() => initialDraft(fields, null, null, defaultContext));
  const [draft, setDraft] = useState<Draft>(initial);
  const [activePresetId, setActivePresetId] = useState<string | null>(null);

  const applyPreset = (preset: ErpFormPreset | null) => {
    setValueError(null);
    if (!preset) {
      setActivePresetId(null);
      setDraft(initial);
      return;
    }
    setActivePresetId(preset.id);
    setDraft(initialDraft(fields, null, preset.values, defaultContext));
  };
  useLayoutEffect(() => {
    restoreFocus.current
      ?.querySelector<HTMLElement>(
        'input:not([type="hidden"]):not([disabled]), select:not([disabled]), textarea:not([disabled]), [role="combobox"], [data-row-add]',
      )
      ?.focus();
    restoreFocus.current = null;
  }, [draft]);
  const errorId = useId();
  const changedCount = useMemo(
    () => fields.filter((f) => draft[f.key] !== initial[f.key]).length,
    [draft, fields, initial],
  );
  const dirty = changedCount > 0;
  useEffect(() => onDirtyChange?.(dirty), [dirty, onDirtyChange]);
  useEffect(() => onChangedCountChange?.(changedCount), [changedCount, onChangedCountChange]);

  const [valueError, setValueError] = useState<{
    readonly key: string;
    readonly message: string;
  } | null>(null);
  useEffect(() => {
    if (valueError) focusFirstInvalid(formRef.current);
  }, [valueError]);
  const statusField = surface.fields.find((f) => f.key === (surface.statusField ?? 'status'));
  const lockHint = (field: ErpEntityField): string | null => {
    if (isFieldEditable(surface, field, record) || !field.editableIn) return null;
    const names = field.editableIn.map(
      (v) => statusField?.options?.find((o) => o.value === v)?.label.toLowerCase() ?? v,
    );
    return `Can only change while ${names.join(' or ')}.`;
  };

  // An edit sends only what changed, so a field the form never loaded can't be blanked.
  const submit = (event: FormEvent) => {
    event.preventDefault();
    // Named even when empty, so the server asks for the ones that are required.
    const payload: Record<string, unknown> =
      isNew && fields.some((field) => isCustomFieldKey(field.key)) ? { custom_fields: {} } : {};
    try {
      for (const field of fields) {
        const raw = draft[field.key];
        if (raw === undefined || (record !== null && raw === initial[field.key])) continue;
        const coerced = coerceFormValue(field, raw);
        // On create, omit blank optional fields so database column defaults apply
        // instead of failing NOT NULL checks with an explicit null.
        if (record === null && coerced === null && !field.required) continue;
        payload[field.key] = coerced;
      }
    } catch (err) {
      if (err instanceof FieldValueError) {
        setValueError({ key: err.field.key, message: err.message });
        return;
      }
      throw err;
    }
    setValueError(null);
    onSubmit(payload);
  };

  const { shown, advanced } = splitAdvanced(surface.entity, fields);
  const optionalStart = shown.reduce((end, field, i) => (field.required ? i + 1 : end), 0);
  const split = shown.length >= 5 && optionalStart > 0 && shown.length - optionalStart >= 2;
  const revealAdvanced = advanced.some((field) => field.key === valueError?.key)
    ? valueError
    : advanced.some((field) => draft[field.key] !== defaults[field.key]);
  const renderField = (field: ErpEntityField) => {
    const disabled = !isFieldEditable(surface, field, record);
    const hint = lockHint(field) ?? field.hint;
    const problem = valueError?.key === field.key ? valueError.message : undefined;
    const changed = !disabled && draft[field.key] !== initial[field.key];
    const update = (value: string | boolean) => {
      if (problem) setValueError(null);
      setDraft((prev) => ({ ...prev, [field.key]: value }));
    };
    return (
      <div key={field.key} className="erp-record-field" data-changed={changed || undefined}>
        {rowsSpec(field) ? (
          <RowsField
            field={field}
            value={String(draft[field.key] ?? '[]')}
            disabled={disabled}
            Input={FieldInput}
            hint={hint}
            error={problem}
            onChange={update}
          />
        ) : (
          <Field
            label={field.label}
            required={field.required === true}
            {...(problem ? { error: problem } : {})}
            {...(hint ? { hint } : {})}
          >
            <FieldInput
              field={field}
              value={draft[field.key] ?? ''}
              disabled={disabled}
              isNew={isNew}
              onChange={update}
              onAutoSelect={(id) => {
                setInitial((prev) => ({ ...prev, [field.key]: id }));
                update(id);
              }}
            />
          </Field>
        )}
        {changed && (
          <button
            tabIndex={0}
            type="button"
            className={cn('erp-record-field__restore', focusRing)}
            aria-label={`Reset ${field.label}`}
            title={`Reset ${field.label}`}
            onClick={(event) => {
              restoreFocus.current = event.currentTarget.parentElement;
              update(initial[field.key] ?? '');
            }}
          >
            <Undo2Icon aria-hidden="true" className="size-3.5" />
          </button>
        )}
      </div>
    );
  };

  return (
    <form
      ref={formRef}
      id={formId}
      onSubmit={submit}
      onKeyDown={(event) => {
        if ((event.metaKey || event.ctrlKey) && !event.altKey) {
          const k = event.key.toLowerCase();
          if (k === 's' || k === 'enter') {
            event.preventDefault();
            formRef.current?.requestSubmit();
          }
        }
      }}
      className="erp-record-form"
      aria-describedby={error ? errorId : undefined}
    >
      {error && <ErpFormError id={errorId}>{error}</ErpFormError>}
      {isNew && !seed && surface.presets && surface.presets.length > 0 && (
        <EntityFormPresets
          presets={surface.presets}
          activeId={activePresetId}
          onSelect={applyPreset}
        />
      )}
      {split ? (
        <>
          <div>{shown.slice(0, optionalStart).map(renderField)}</div>
          <fieldset className="erp-record-form__optional">
            <legend>Optional fields</legend>
            {shown.slice(optionalStart).map(renderField)}
          </fieldset>
        </>
      ) : (
        shown.map(renderField)
      )}
      {advanced.length > 0 && (
        <AdvancedOptions reveal={revealAdvanced}>{advanced.map(renderField)}</AdvancedOptions>
      )}
    </form>
  );
}
