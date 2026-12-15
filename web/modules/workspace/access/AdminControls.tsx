import { useId, type ReactNode } from 'react';
import { chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { ErpGrid, ErpSwitch } from '@erp/components/PageKit';

/** Form controls the workspace security screens share: an on/off row and a choice of cards. */

export function SettingSwitch({
  checked,
  onChange,
  label,
  hint,
  disabled = false,
}: {
  readonly checked: boolean;
  readonly onChange: (checked: boolean) => void;
  readonly label: string;
  readonly hint?: ReactNode;
  readonly disabled?: boolean;
}) {
  return (
    <ErpSwitch
      checked={checked}
      onChange={onChange}
      label={<span className="font-medium">{label}</span>}
      hint={hint}
      disabled={disabled}
      className={cn(
        RADIUS_CTRL,
        'border border-edge bg-panel px-2.5 py-2',
        disabled ? 'opacity-70' : 'hover:border-[var(--eh-line)]',
      )}
    />
  );
}

export function ChoiceCards<T extends string>({
  legend,
  options,
  value,
  onChange,
  disabled = false,
}: {
  readonly legend: string;
  readonly options: readonly { readonly value: T; readonly label: string; readonly hint: string }[];
  readonly value: T;
  readonly onChange: (value: T) => void;
  readonly disabled?: boolean;
}) {
  const name = useId();
  return (
    <fieldset className="m-0 min-w-0 border-0 p-0" disabled={disabled}>
      <legend className="sr-only">{legend}</legend>
      <ErpGrid min="12rem" fit>
        {options.map((option) => {
          const active = option.value === value;
          return (
            <label
              key={option.value}
              className={cn(
                RADIUS_CTRL,
                'flex items-start gap-2 border px-2.5 py-2 transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-[var(--eh-line)] motion-reduce:transition-none',
                active ? 'border-[var(--eh)] bg-[var(--eh-soft)]' : 'border-edge bg-panel',
                disabled ? 'opacity-70' : 'cursor-pointer hover:border-[var(--eh-line)]',
              )}
            >
              <input
                type="radio"
                name={name}
                value={option.value}
                checked={active}
                onChange={() => onChange(option.value)}
                className="mt-0.5 size-4 shrink-0 accent-[var(--eh)]"
              />
              <span className="min-w-0">
                <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>
                  {option.label}
                </span>
                <span className={cn(chromeText.xs, 'block text-ink3')}>{option.hint}</span>
              </span>
            </label>
          );
        })}
      </ErpGrid>
    </fieldset>
  );
}
