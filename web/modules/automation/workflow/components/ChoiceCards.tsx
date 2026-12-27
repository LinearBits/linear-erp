import { useId } from 'react';
import { RadioGroupCard, RadioGroupCardItem } from '@linearbits/sdk/ui';

export interface ChoiceCard {
  readonly value: string;
  readonly label: string;
  /** What choosing it means. */
  readonly description?: string | undefined;
}

/** A question with a few answers, one under the other, each with what it means. */
export function ChoiceCards({
  label,
  value,
  choices,
  onChange,
}: {
  readonly label: string;
  readonly value: string;
  readonly choices: readonly ChoiceCard[];
  readonly onChange: (value: string) => void;
}) {
  const id = useId();
  return (
    <div className="space-y-1.5">
      <p id={id} className="m-0 text-sm font-medium text-ink">
        {label}
      </p>
      <RadioGroupCard
        value={value}
        onValueChange={onChange}
        aria-labelledby={id}
        className="grid-cols-1 sm:grid-cols-1"
      >
        {choices.map((choice) => (
          <RadioGroupCardItem key={choice.value} {...choice} />
        ))}
      </RadioGroupCard>
    </div>
  );
}
