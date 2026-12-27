import { useState, type InputHTMLAttributes } from 'react';
import { TextInput } from '@linearbits/sdk/ui';

/**
 * Keeps the text as typed: handing a number input `String(number)` back
 * rewrites "10.0" to "10" mid-entry, so 10.05 lands as 105. Leaving the box
 * shows the number that is stored: an emptied one is 0.
 */
export function NumberBox({
  value,
  onValue,
  onBlur,
  ...rest
}: Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange'> & {
  readonly value: number;
  readonly onValue: (value: number) => void;
}) {
  const [text, setText] = useState(() => String(value));
  return (
    <TextInput
      inputMode="decimal"
      min={0}
      step="any"
      {...rest}
      type="number"
      value={(Number(text) || 0) === value ? text : String(value)}
      onBlur={(e) => {
        setText(String(value));
        onBlur?.(e);
      }}
      onChange={(e) => {
        setText(e.target.value);
        onValue(Number(e.target.value) || 0);
      }}
    />
  );
}
