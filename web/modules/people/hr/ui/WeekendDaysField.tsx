import { useId } from 'react';
import { Btn, Hint, Label } from '@linearbits/sdk/ui';

const WEEKDAYS = ['sunday', 'monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday'];

/**
 * The work week's days off as toggle buttons, named as one group. Not a
 * `Field`: a `<label>` around buttons hands every click on its text to the
 * first button.
 */
export function WeekendDaysField({
  value,
  disabled,
  onToggle,
}: {
  readonly value: readonly string[];
  readonly disabled: boolean;
  readonly onToggle: (day: string) => void;
}) {
  const id = useId();
  return (
    <div
      role="group"
      aria-labelledby={`${id}-label`}
      aria-describedby={`${id}-hint`}
      className="shared-field flex flex-col gap-1"
    >
      <span id={`${id}-label`} className="flex">
        <Label className="shared-field__label">Weekend days</Label>
      </span>
      <div className="flex flex-wrap gap-2">
        {WEEKDAYS.map((day) => {
          const active = value.includes(day);
          return (
            <Btn
              key={day}
              type="button"
              variant={active ? 'primary' : 'quiet'}
              disabled={disabled}
              aria-pressed={active}
              aria-label={day.charAt(0).toUpperCase() + day.slice(1)}
              onClick={() => onToggle(day)}
            >
              {day.slice(0, 3).toUpperCase()}
            </Btn>
          );
        })}
      </div>
      <Hint id={`${id}-hint`} className="shared-field__hint">
        Excluded from working-day leave counts.
      </Hint>
    </div>
  );
}
