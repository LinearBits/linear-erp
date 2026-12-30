import { useState, type InputHTMLAttributes } from 'react';
import { liveNumberDraft, settleNumberDraft, type NumberBounds } from './sheetPreviewModel';
import type { JSX } from 'react';

type NativeProps = Omit<
  InputHTMLAttributes<HTMLInputElement>,
  'type' | 'value' | 'min' | 'max' | 'onChange'
>;

interface DraftNumberInputProps extends NativeProps, NumberBounds {
  value: number;
  live?: boolean;
  onCommit(next: number): void;
}

/** A number input that keeps what is typed and clamps it only once editing ends. */
export function DraftNumberInput({
  value,
  live = true,
  min,
  max,
  integer,
  onCommit,
  onBlur,
  onKeyDown,
  ...rest
}: DraftNumberInputProps): JSX.Element {
  const [draft, setDraft] = useState<string | null>(null);
  const bounds = { min, max, integer };

  const commit = (next: number | null) => {
    if (next !== null && next !== value) onCommit(next);
  };

  const settle = () => {
    if (draft === null) return;
    commit(settleNumberDraft(draft, bounds));
    setDraft(null);
  };

  return (
    <input
      {...rest}
      type="number"
      min={min}
      max={max}
      value={draft ?? value}
      onChange={(event) => {
        setDraft(event.target.value);
        if (live) commit(liveNumberDraft(event.target.value, bounds));
      }}
      onBlur={(event) => {
        settle();
        onBlur?.(event);
      }}
      onKeyDown={(event) => {
        if (event.key === 'Enter') settle();
        onKeyDown?.(event);
      }}
    />
  );
}
