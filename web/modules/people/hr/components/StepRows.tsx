import type { ReactNode } from 'react';
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, TextInput } from '@linearbits/sdk/ui';

const NUMBER = 'w-24';

export function StepNumber({
  label,
  value,
  max,
  onChange,
}: {
  readonly label: string;
  readonly value: number;
  readonly max?: number;
  readonly onChange: (value: number) => void;
}) {
  return (
    <TextInput
      type="number"
      inputMode="decimal"
      min={0}
      max={max}
      step="any"
      aria-label={label}
      className={NUMBER}
      value={String(value)}
      onChange={(e) => onChange(Number(e.target.value))}
    />
  );
}

/** A list of steps, each starting where the last one ends. */
export function StepRows<K extends string, T extends { readonly [key in K]: number }>({
  from,
  legend,
  hint,
  none,
  addLabel,
  rows,
  fresh,
  disabled,
  onChange,
  children,
}: {
  /** The field a step starts at, the words before it and its accessible name. */
  readonly from: { readonly key: K; readonly lead: string; readonly label: string };
  readonly legend: string;
  readonly hint: string;
  /** What no steps at all means. */
  readonly none: string;
  readonly addLabel: string;
  readonly rows: readonly T[];
  readonly fresh: (last: T | undefined) => T;
  readonly disabled: boolean;
  readonly onChange: (rows: readonly T[]) => void;
  /** The cells after the start. */
  readonly children: (row: T, name: string, set: (patch: Partial<T>) => void) => ReactNode;
}) {
  return (
    <fieldset disabled={disabled} className="flex flex-col gap-2 border-0 p-0">
      <legend className={cn(chromeText.sm, 'font-medium text-ink')}>{legend}</legend>
      <p className={cn(chromeText.xs, 'text-ink3')}>{hint}</p>
      {rows.length === 0 && <p className={cn(chromeText.sm, 'text-ink2')}>{none}</p>}
      {rows.map((row, index) => {
        const set = (patch: Partial<T>) =>
          onChange(rows.map((r, i) => (i === index ? { ...r, ...patch } : r)));
        const name = `step ${index + 1}`;
        return (
          <div
            key={index}
            className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-ink2')}
          >
            {from.lead}
            <StepNumber
              label={`${from.label}, ${name}`}
              value={row[from.key]}
              onChange={(value) => set({ [from.key]: value } as Partial<T>)}
            />
            {children(row, name, set)}
            {!disabled && (
              <Btn
                type="button"
                size="sm"
                variant="ghost"
                aria-label={`Remove ${name}: ${legend}`}
                icon={<Trash2Icon className="size-3.5" />}
                onClick={() => onChange(rows.filter((_, i) => i !== index))}
              />
            )}
          </div>
        );
      })}
      {!disabled && (
        <div>
          <Btn
            type="button"
            size="sm"
            variant="quiet"
            icon={<PlusIcon className="size-3.5" />}
            onClick={() => onChange([...rows, fresh(rows.at(-1))])}
          >
            {addLabel}
          </Btn>
        </div>
      )}
    </fieldset>
  );
}
