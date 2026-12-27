import { cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';

export interface SelectChoice {
  readonly value: string;
  readonly label: string;
}

/** A labelled ERP select; `hideLabel` keeps the name for assistive tech only (toolbars). */
export function SelectField({
  label,
  value,
  onChange,
  options,
  hideLabel = false,
  error,
  className,
}: {
  readonly label: string;
  readonly value: string;
  readonly onChange: (value: string) => void;
  readonly options: readonly SelectChoice[];
  readonly hideLabel?: boolean;
  readonly error?: string | undefined;
  readonly className?: string | undefined;
}) {
  const select = (
    <select
      aria-label={hideLabel ? label : undefined}
      className={cn(INPUT_CLS, 'erp-select', className)}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    >
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </select>
  );
  return hideLabel ? (
    select
  ) : (
    <Field label={label} {...(error ? { error } : {})}>
      {select}
    </Field>
  );
}
