import { useId, useState, type ReactNode } from 'react';
import { PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, TextInput } from '@linearbits/sdk/ui';

export interface PickableStep {
  readonly key: string;
  readonly label: ReactNode;
  readonly detail?: ReactNode;
  readonly on: boolean;
}

/** A tick list of what will be created, with room to add one more. */
export function StepPicker({
  title,
  summary,
  steps,
  onToggle,
  onAdd,
  addLabel,
  addPlaceholder,
}: {
  readonly title: string;
  readonly summary?: string | undefined;
  readonly steps: readonly PickableStep[];
  readonly onToggle: (key: string) => void;
  readonly onAdd?: ((text: string) => void) | undefined;
  readonly addLabel?: string | undefined;
  readonly addPlaceholder?: string | undefined;
}) {
  const id = useId();
  const [draft, setDraft] = useState('');
  const add = () => {
    if (!draft.trim() || !onAdd) return;
    onAdd(draft.trim());
    setDraft('');
  };
  return (
    <section aria-labelledby={id} className="flex min-w-0 flex-col gap-2">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3">
        <h3 id={id} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
          {title}
        </h3>
        {summary && <p className={cn(chromeText.xs, 'm-0 text-ink3 tabular-nums')}>{summary}</p>}
      </div>
      {steps.length > 0 && (
        <ul className="m-0 flex list-none flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel p-0">
          {steps.map((step) => (
            <li key={step.key} className="flex min-w-0 flex-col gap-0.5 px-2.5 py-1.5">
              <label className="flex min-w-0 cursor-pointer items-start gap-2 pointer-coarse:min-h-8">
                <input
                  type="checkbox"
                  checked={step.on}
                  onChange={() => onToggle(step.key)}
                  className="mt-0.5 size-4 shrink-0"
                />
                <span
                  className={cn(
                    chromeText.sm,
                    'min-w-0 flex-1 wrap-anywhere',
                    step.on ? 'text-ink' : 'text-ink3 line-through',
                  )}
                >
                  {step.label}
                </span>
              </label>
              {step.on && step.detail}
            </li>
          ))}
        </ul>
      )}
      {onAdd && (
        <div className="flex items-center gap-1.5">
          <TextInput
            aria-label={addLabel}
            placeholder={addPlaceholder}
            value={draft}
            maxLength={200}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Enter') return;
              event.preventDefault();
              add();
            }}
            className="min-w-0 flex-1"
          />
          <Btn
            onClick={add}
            disabled={!draft.trim()}
            icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
          >
            Add
          </Btn>
        </div>
      )}
    </section>
  );
}
