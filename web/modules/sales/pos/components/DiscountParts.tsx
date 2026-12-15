import { useId } from 'react';
import { Field, TextInput } from '@linearbits/sdk/ui';

const REASONS = [
  'Damaged or open box',
  'Price match',
  'Staff discount',
  'Loyal customer',
  'Service recovery',
  'Manager approved',
];

export function ReasonField({
  value,
  error,
  onChange,
}: {
  readonly value: string;
  readonly error: string | undefined;
  readonly onChange: (value: string) => void;
}) {
  const listId = useId();
  return (
    <>
      <Field
        label="Reason"
        required
        hint="Kept on the sale and printed on the receipt."
        error={error}
      >
        <TextInput
          list={listId}
          value={value}
          required
          placeholder="Why the price changes"
          onChange={(e) => onChange(e.target.value)}
        />
      </Field>
      <datalist id={listId}>
        {REASONS.map((r) => (
          <option key={r} value={r} />
        ))}
      </datalist>
    </>
  );
}
