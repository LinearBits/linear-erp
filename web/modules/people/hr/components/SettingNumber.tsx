import { useState, type ComponentProps } from 'react';
import { TextInput } from '@linearbits/sdk/ui';

/**
 * A decimal setting. It shows what was typed while that reads as the value:
 * writing the number back would turn "1.0", on the way to 1.05, into "1".
 */
export function SettingNumber({
  value,
  onChange,
  ...input
}: Omit<ComponentProps<typeof TextInput>, 'type' | 'value' | 'onChange'> & {
  readonly value: number;
  readonly onChange: (value: number) => void;
}) {
  const [typed, setTyped] = useState('');
  return (
    <TextInput
      min={0}
      step="any"
      {...input}
      type="number"
      value={typed !== '' && Number(typed) === value ? typed : String(value)}
      onChange={(e) => {
        setTyped(e.target.value);
        onChange(Number(e.target.value));
      }}
    />
  );
}
