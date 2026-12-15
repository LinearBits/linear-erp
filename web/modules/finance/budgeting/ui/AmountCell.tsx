import { useEffect, useState, type KeyboardEvent } from 'react';
import { cn, focusRing } from '@linearbits/sdk/ui';
import { parseCellAmount, roundAmount } from '../lib/budgetGrid';

/**
 * One editable amount in the grid: saved on Enter (focus stays) or when it
 * loses focus, reset by Escape. Read only while its save is in progress. A
 * typed amount is saved at the currency's `decimals`.
 */
export function AmountCell({
  value,
  label,
  disabled,
  saving,
  decimals = 2,
  onCommit,
}: {
  readonly value: number;
  readonly label: string;
  readonly disabled: boolean;
  readonly saving: boolean;
  readonly decimals?: number | undefined;
  readonly onCommit: (amount: number) => void;
}) {
  const shown = value ? String(roundAmount(value, decimals)) : '';
  const [draft, setDraft] = useState(shown);
  const [invalid, setInvalid] = useState(false);
  useEffect(() => setDraft(shown), [shown]);
  const commit = () => {
    if (saving) return;
    const typed = parseCellAmount(draft);
    if (typed === null) {
      setInvalid(true);
      return;
    }
    setInvalid(false);
    const amount = roundAmount(typed, decimals);
    if (Math.abs(amount - value) >= 0.5 / 10 ** decimals) onCommit(amount);
    else setDraft(shown);
  };
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') commit();
    if (e.key === 'Escape') {
      setDraft(shown);
      setInvalid(false);
    }
  };
  return (
    <input
      aria-label={label}
      aria-invalid={invalid || undefined}
      inputMode="decimal"
      autoComplete="off"
      disabled={disabled}
      readOnly={saving}
      aria-busy={saving || undefined}
      value={draft}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={commit}
      onKeyDown={onKey}
      className={cn(
        focusRing,
        'erp-num w-full min-w-[4.5rem] rounded border print:min-w-0 border-transparent bg-transparent px-1.5 py-1 text-ink hover:border-edge focus:border-[var(--eh-line)] focus:bg-panel disabled:text-ink3',
        invalid && 'border-bad',
        saving && 'animate-pulse motion-reduce:animate-none',
      )}
    />
  );
}
