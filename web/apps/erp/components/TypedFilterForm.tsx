import { useId, useState } from 'react';
import { Button, Field, TextInput } from '@linearbits/sdk/ui';
import { isTypedFilterValue, rangeFilter, rangeOf } from '@erp/kit/customFields';
import type { ErpEntityField } from '@erp/kit/entity';

const INPUT = 'border-border-control bg-field hover:border-border-control-hover';

/** Filters by a typed text, or by a number or date from one value to another. */
export function TypedFilterForm({
  field,
  value,
  onApply,
}: {
  readonly field: ErpEntityField;
  readonly value: string;
  readonly onApply: (value: string | null) => void;
}) {
  const [text, setText] = useState(value);
  const [range, setRange] = useState(() => rangeOf(value));
  const id = useId();
  const isText = field.type === 'text';
  const next = isText ? text.trim() : rangeFilter(range.from.trim(), range.to.trim());
  const type = field.type === 'date' ? 'date' : 'number';
  return (
    <form
      className="flex flex-col gap-2 px-1 pb-1"
      onSubmit={(event) => {
        event.preventDefault();
        if (next === '') onApply(null);
        else if (isTypedFilterValue(field, next)) onApply(next);
      }}
    >
      {isText ? (
        <Field label={`${field.label} contains`}>
          <TextInput
            autoFocus
            className={INPUT}
            name={`filter-${id}`}
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
        </Field>
      ) : (
        <div className="grid grid-cols-2 gap-2">
          <Field label="From">
            <TextInput
              autoFocus
              className={INPUT}
              type={type}
              step={type === 'number' ? 'any' : undefined}
              name={`filter-from-${id}`}
              value={range.from}
              onChange={(event) => setRange({ ...range, from: event.target.value })}
            />
          </Field>
          <Field label="To">
            <TextInput
              className={INPUT}
              type={type}
              step={type === 'number' ? 'any' : undefined}
              name={`filter-to-${id}`}
              value={range.to}
              onChange={(event) => setRange({ ...range, to: event.target.value })}
            />
          </Field>
        </div>
      )}
      <div className="flex justify-end gap-2">
        {value !== '' && (
          <Button type="button" size="sm" variant="ghost" onClick={() => onApply(null)}>
            Clear
          </Button>
        )}
        <Button type="submit" size="sm" variant="primary" disabled={next === value}>
          Apply
        </Button>
      </div>
    </form>
  );
}
