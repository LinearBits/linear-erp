import { cn, INPUT_CLS, TextArea, TextInput } from '@linearbits/sdk/ui';
import type { ErpEntityField } from '@erp/kit/entity';
import { fieldPlaceholder } from '@erp/kit/recordTemplates';
import { rowsSpec } from '@erp/kit/rows';
import { inputTypeForField } from './entityFormSmartControls';
import { LockedReference } from './LockedReference';
import { RefPicker } from './RefPicker';
import { RowsField } from './RowsField';
import { SelectOrCustomInput } from './SelectOrCustomInput';
import { UnitValuePicker } from './UnitValuePicker';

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
  id,
  'aria-describedby': describedBy,
  'aria-invalid': invalid,
}: {
  readonly field: ErpEntityField;
  readonly value: string | boolean;
  readonly onChange: (value: string | boolean) => void;
  readonly disabled?: boolean;
  readonly isNew?: boolean;
  readonly onAutoSelect?: ((id: string) => void) | undefined;
  readonly id?: string | undefined;
  readonly 'aria-describedby'?: string | undefined;
  readonly 'aria-invalid'?: boolean | undefined;
}) {
  const aria = {
    id,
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
    if (disabled) return <LockedReference field={field} value={String(value)} />;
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
        placeholder={fieldPlaceholder(field)}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  }
  return (
    <TextInput
      {...common}
      type={inputTypeForField(field)}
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
        fieldPlaceholder(field) ??
        (field.type === 'ref' ? `${field.refEntity ?? 'Record'} ID` : undefined)
      }
      onChange={(e) => onChange(e.target.value)}
    />
  );
}
