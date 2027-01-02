import type { ReactNode } from 'react';
import {
  Hint,
  Label,
  normalizeUiTone,
  PillChoiceGroup,
  QuickFillChips,
  SyntaxClauseChip,
  type QuickFillOption,
} from '@linearbits/sdk/ui';
import type { ErpEntityField } from '@erp/kit/entity';
import { rowsSpec } from '@erp/kit/rows';

function isoOffsetDay(days: number): string {
  const date = new Date();
  date.setDate(date.getDate() + days);
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

function isoMonthEnd(): string {
  const date = new Date();
  const last = new Date(date.getFullYear(), date.getMonth() + 1, 0);
  const y = last.getFullYear();
  const m = String(last.getMonth() + 1).padStart(2, '0');
  const d = String(last.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

/** HTML `<input type>` for an ERP entity field. */
export function inputTypeForField(field: ErpEntityField): string {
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

/** Selectable enum options compact enough to show as one-click radio pills. */
export function pillEnumOptions(field: ErpEntityField, currentValue: string | boolean) {
  if (rowsSpec(field)) return null;
  if (field.type !== 'enum') return null;
  const strVal = String(currentValue);
  const selectable =
    field.options?.filter((option) => option.selectable !== false || option.value === strVal) ?? [];
  if (selectable.length < 2 || selectable.length > 5) return null;
  if (selectable.some((option) => option.label.length > 18)) return null;
  return selectable;
}

/** Inline clause/unit chip rendered beside an ERP entity field label. */
export function erpFieldClauseChip(field: ErpEntityField, currency?: string | null): ReactNode {
  if (field.type === 'percent') return <SyntaxClauseChip>%</SyntaxClauseChip>;
  if (field.type === 'money') {
    return <SyntaxClauseChip>{currency?.trim() || 'money'}</SyntaxClauseChip>;
  }
  if (field.type === 'json' && !rowsSpec(field)) {
    return <SyntaxClauseChip>json</SyntaxClauseChip>;
  }
  if (field.type === 'ref' && field.refEntity) {
    if (field.refEntity.toLowerCase() === field.label.toLowerCase()) return undefined;
    return <SyntaxClauseChip>{field.refEntity}</SyntaxClauseChip>;
  }
  return undefined;
}

/** One-click date / percentage quick-fill pills beneath an ERP field. */
export function erpFieldQuickFill(
  field: ErpEntityField,
  value: string | boolean,
  onChange: (next: string) => void,
  disabled: boolean,
): ReactNode {
  if (disabled) return undefined;
  let options: readonly QuickFillOption[] | null = null;
  if (field.type === 'date') {
    options = [
      { label: 'Today', value: isoOffsetDay(0) },
      { label: '+7d', value: isoOffsetDay(7) },
      { label: '+30d', value: isoOffsetDay(30) },
      { label: 'Month end', value: isoMonthEnd() },
    ];
  } else if (field.type === 'percent') {
    options = [
      { label: '0%', value: '0' },
      { label: '5%', value: '5' },
      { label: '10%', value: '10' },
      { label: '15%', value: '15' },
      { label: '20%', value: '20' },
    ];
  }
  if (!options) return undefined;
  return (
    <QuickFillChips
      label={`Quick fill ${field.label}`}
      activeValue={typeof value === 'string' ? value : undefined}
      onPick={onChange}
      options={options}
    />
  );
}

/** Labelled pill radio group rendered outside `<label>` to preserve valid HTML semantics. */
export function ErpPillField({
  idPrefix,
  field,
  options,
  value,
  currency,
  disabled,
  hint,
  error,
  onChange,
}: {
  readonly idPrefix: string;
  readonly field: ErpEntityField;
  readonly options: readonly {
    readonly value: string;
    readonly label: string;
    readonly tone?: string | undefined;
  }[];
  readonly value: string;
  readonly currency?: string | null | undefined;
  readonly disabled: boolean;
  readonly hint?: string | undefined;
  readonly error?: string | undefined;
  readonly onChange: (value: string) => void;
}) {
  const labelId = `${idPrefix}-${field.key}-label`;
  const msgId = `${idPrefix}-${field.key}-msg`;
  return (
    <div className="shared-field flex min-w-0 flex-col gap-1.5 wrap-anywhere">
      <div className="flex flex-wrap items-center gap-1.5">
        <span id={labelId}>
          <Label className="shared-field__label">
            {field.label}
            {field.required ? (
              <span aria-hidden="true" className="shared-field__required ms-0.5 text-bad">
                *
              </span>
            ) : null}
          </Label>
        </span>
        {erpFieldClauseChip(field, currency)}
      </div>
      <PillChoiceGroup
        name={field.key}
        value={value}
        disabled={disabled}
        allowEmpty={!field.required}
        aria-labelledby={labelId}
        aria-describedby={error || hint ? msgId : undefined}
        aria-invalid={error ? true : undefined}
        aria-required={field.required ? true : undefined}
        onChange={onChange}
        options={options.map((opt) => ({
          value: opt.value,
          label: opt.label,
          tone: opt.tone ? normalizeUiTone(opt.tone) : undefined,
        }))}
      />
      {error ? (
        <span
          id={msgId}
          role="alert"
          className="shared-field__error text-[length:var(--node-fs-xs,12px)] font-medium text-bad"
        >
          {error}
        </span>
      ) : hint ? (
        <Hint id={msgId} className="shared-field__hint">
          {hint}
        </Hint>
      ) : null}
    </div>
  );
}
