import { chromeText, cn } from '@linearbits/sdk/ui';

export interface ChecklistChoice {
  readonly value: string;
  readonly label: string;
}

/** Several of a list, ticked. `value` keeps the order they were ticked in; past `max` the rest cannot be ticked. */
export function ChoiceChecklist({
  legend,
  hint,
  choices,
  value,
  onChange,
  max,
}: {
  readonly legend: string;
  readonly hint?: string | undefined;
  readonly choices: readonly ChecklistChoice[];
  readonly value: readonly string[];
  readonly onChange: (value: readonly string[]) => void;
  readonly max?: number | undefined;
}) {
  const full = max !== undefined && value.length >= max;
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-1.5 border-0 p-0">
      <legend className={cn(chromeText.xs, 'mb-1.5 p-0 font-medium text-ink2')}>{legend}</legend>
      <div className="grid max-h-56 gap-x-3 gap-y-0.5 overflow-y-auto rounded-[var(--radius)] border border-edge p-2 sm:grid-cols-2">
        {choices.map((choice) => {
          const on = value.includes(choice.value);
          return (
            <label
              key={choice.value}
              className={cn(
                chromeText.sm,
                'flex min-h-7 items-center gap-2 text-ink',
                full && !on ? 'opacity-60' : 'cursor-pointer',
              )}
            >
              <input
                type="checkbox"
                className="size-3.5 shrink-0 accent-[var(--accent)]"
                checked={on}
                disabled={full && !on}
                onChange={() =>
                  onChange(on ? value.filter((v) => v !== choice.value) : [...value, choice.value])
                }
              />
              <span className="min-w-0 truncate">{choice.label}</span>
            </label>
          );
        })}
      </div>
      {hint && <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{hint}</p>}
    </fieldset>
  );
}
