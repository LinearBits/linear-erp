import { useState } from 'react';
import { XIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, TextInput } from '@linearbits/sdk/ui';
import { DEFAULT_DOCUMENT_CURRENCIES } from '../lib/financeSettings';

export function CurrencyChips({
  base,
  selected,
  disabled,
  onChange,
}: {
  readonly base: string;
  readonly selected: readonly string[];
  readonly disabled: boolean;
  readonly onChange: (next: string[]) => void;
}) {
  const [adding, setAdding] = useState('');
  const choices = [...new Set([...DEFAULT_DOCUMENT_CURRENCIES, ...selected])].filter(
    (c) => c !== base,
  );
  const toggle = (code: string) =>
    onChange(selected.includes(code) ? selected.filter((c) => c !== code) : [...selected, code]);
  const add = () => {
    const code = adding.trim().toUpperCase();
    if (/^[A-Z]{3}$/.test(code) && code !== base && !selected.includes(code))
      onChange([...selected, code]);
    setAdding('');
  };
  return (
    <div className="flex flex-col gap-1.5">
      <div
        role="group"
        aria-label="Other currencies on documents"
        className="flex flex-wrap gap-1.5"
      >
        {choices.map((code) => {
          const on = selected.includes(code);
          return (
            <button
              tabIndex={disabled ? -1 : 0}
              key={code}
              type="button"
              aria-pressed={on}
              disabled={disabled}
              onClick={() => toggle(code)}
              className={cn(
                chromeText.xs,
                focusRing,
                'inline-flex h-8 min-w-12 items-center justify-center gap-1 rounded-[var(--radius)] border px-2 font-medium tabular-nums transition-colors disabled:opacity-60 motion-reduce:transition-none',
                on
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                  : 'border-edge bg-panel text-ink3 hover:text-ink',
              )}
            >
              {code}
              {on && <XIcon aria-hidden="true" className="size-3" />}
            </button>
          );
        })}
      </div>
      {!disabled && (
        <div className="flex items-center gap-1.5">
          <TextInput
            aria-label="Add a currency code"
            placeholder="Add code, e.g. JPY"
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            maxLength={3}
            className="w-36 uppercase"
            value={adding}
            onChange={(e) => setAdding(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                add();
              }
            }}
          />
          <Btn
            variant="ghost"
            size="xs"
            onClick={add}
            disabled={!/^[A-Za-z]{3}$/.test(adding.trim())}
          >
            Add
          </Btn>
        </div>
      )}
    </div>
  );
}
