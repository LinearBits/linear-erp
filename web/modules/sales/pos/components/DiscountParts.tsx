import { useId } from 'react';
import { Btn, Field, TextInput } from '@linearbits/sdk/ui';

const REASONS = [
  'Damaged or open box',
  'Price match',
  'Staff discount',
  'Loyal customer',
  'Service recovery',
  'Manager approved',
];

const PERCENTS = ['5', '10', '15', '20', '25', '50'];

/** The usual percents, one tap each. */
export function PercentChips({
  value,
  onPick,
}: {
  readonly value: string;
  readonly onPick: (percent: string) => void;
}) {
  return (
    <div role="group" aria-label="Usual percents" className="flex flex-wrap gap-1.5">
      {PERCENTS.map((percent) => (
        <Btn
          key={percent}
          variant={value === percent ? 'primary' : 'ghost'}
          aria-pressed={value === percent}
          onClick={() => onPick(percent)}
        >
          {percent}%
        </Btn>
      ))}
    </div>
  );
}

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
      <div role="group" aria-label="Usual reasons" className="flex flex-wrap gap-1.5">
        {REASONS.map((r) => (
          <Btn
            key={r}
            variant={value === r ? 'primary' : 'ghost'}
            aria-pressed={value === r}
            onClick={() => onChange(r)}
          >
            {r}
          </Btn>
        ))}
      </div>
    </>
  );
}
