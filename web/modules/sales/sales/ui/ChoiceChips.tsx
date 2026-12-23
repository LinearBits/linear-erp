import { useId, useState } from 'react';
import { PlusIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, TextInput } from '@linearbits/sdk/ui';

export interface ChipChoice {
  readonly value: string;
  readonly label: string;
}

/**
 * Several values of one thing: the chosen ones as chips, and a box that
 * suggests the known ones. `strict` takes only those.
 */
export function ChoiceChips({
  label,
  value,
  choices,
  strict = false,
  disabled = false,
  onChange,
}: {
  readonly label: string;
  readonly value: readonly string[];
  readonly choices: readonly ChipChoice[];
  readonly strict?: boolean;
  readonly disabled?: boolean;
  readonly onChange: (value: readonly string[]) => void;
}) {
  const listId = useId();
  const [typed, setTyped] = useState('');
  const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();
  const nameOf = (v: string) => choices.find((c) => c.value === v)?.label ?? v;
  const add = (raw: string): boolean => {
    const known = choices.find((c) => same(c.label, raw));
    const next = known?.value ?? (strict ? '' : raw.trim());
    if (!next) return false;
    if (!value.some((v) => same(v, next))) onChange([...value, next]);
    setTyped('');
    return true;
  };
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      {value.length > 0 && (
        <ul aria-label={`Chosen: ${label}`} className="m-0 flex list-none flex-wrap gap-1 p-0">
          {value.map((v) => (
            <li
              key={v}
              className={cn(
                chromeText.xs,
                'inline-flex max-w-full items-center gap-1 rounded-full border border-[var(--eh-line)] bg-[var(--eh-soft)] py-0.5 ps-2 pe-0.5 text-[var(--eh-ink)]',
              )}
            >
              <span className="truncate">{nameOf(v)}</span>
              <button
                type="button"
                tabIndex={disabled ? -1 : 0}
                disabled={disabled}
                aria-label={`Remove ${nameOf(v)}`}
                onClick={() => onChange(value.filter((x) => x !== v))}
                className={cn(
                  focusRing,
                  'grid size-6 place-items-center rounded-full hover:bg-panel',
                )}
              >
                <XIcon aria-hidden="true" className="size-3" />
              </button>
            </li>
          ))}
        </ul>
      )}
      {!disabled && (
        <span className="flex gap-1.5">
          <TextInput
            aria-label={`Add to ${label}`}
            list={listId}
            autoComplete="off"
            value={typed}
            maxLength={200}
            placeholder={strict ? 'Type to choose' : 'Type and press Enter'}
            onChange={(e) => {
              const raw = e.target.value;
              // Picking a suggestion types its whole name at once.
              const picked = choices.some((c) => c.label === raw) && raw.length - typed.length > 1;
              if (!picked || !add(raw)) setTyped(raw);
            }}
            onBlur={() => typed.trim() && add(typed)}
            onKeyDown={(e) => {
              if (e.key !== 'Enter') return;
              e.preventDefault();
              add(typed);
            }}
          />
          <Btn
            type="button"
            variant="quiet"
            aria-label={`Add ${typed.trim() || label}`}
            disabled={!typed.trim()}
            icon={<PlusIcon className="size-3.5" />}
            onClick={() => add(typed)}
          />
          <datalist id={listId}>
            {choices
              .filter((c) => !value.includes(c.value))
              .map((c) => (
                <option key={c.value} value={c.label} />
              ))}
          </datalist>
        </span>
      )}
    </div>
  );
}
