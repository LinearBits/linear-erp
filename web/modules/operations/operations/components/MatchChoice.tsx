import { useId } from 'react';
import { chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { formatList } from '@erp/kit/format';
import { Segments } from '@erp/components/Segments';
import type { ImportTarget } from '../lib/importCatalog';
import type { ColumnMapping } from '../lib/importPlan';
import { matchFields, type MatchChoice as Choice, type OnMatch } from '../lib/importRun';

const HINTS: Readonly<Record<OnMatch, string>> = {
  skip: 'The record stays as it is and the row is left out.',
  update: 'The columns of the file replace what the record says. Empty cells change nothing.',
  add: 'Every row becomes a new record, also when there is one like it.',
};

/** What to do with a row about a record that is already there, and how to recognise one. */
export function MatchChoice({
  target,
  mapping,
  choice,
  canUpdate,
  onChange,
}: {
  readonly target: ImportTarget;
  readonly mapping: ColumnMapping;
  readonly choice: Choice;
  readonly canUpdate: boolean;
  readonly onChange: (choice: Choice) => void;
}) {
  const hintId = useId();
  const fields = matchFields(target, mapping);
  const usable = target.fields.filter((f) => target.match.includes(f.key)).map((f) => f.label);
  if (fields.length === 0) {
    return (
      <p className={cn(chromeText.xs, 'text-ink3')}>
        {`Every row is added. To recognise records that are already there, match ${formatList(usable, 'or')} to a column.`}
      </p>
    );
  }
  const options: readonly { readonly value: OnMatch; readonly label: string }[] = [
    { value: 'skip', label: 'Skip the row' },
    ...(canUpdate ? [{ value: 'update' as const, label: 'Update the record' }] : []),
    { value: 'add', label: 'Add it anyway' },
  ];
  return (
    <div className="flex flex-col gap-2">
      <p
        className={cn(chromeText.sm, 'font-medium text-ink')}
      >{`If the ${target.one} is already there`}</p>
      <div className="flex flex-wrap items-end gap-x-4 gap-y-2" aria-describedby={hintId}>
        <Segments
          label={`If the ${target.one} is already there`}
          options={options}
          value={choice.onMatch}
          onChange={(onMatch) =>
            onChange({ onMatch, field: choice.field || (fields[0]?.key ?? '') })
          }
        />
        {choice.onMatch !== 'add' && (
          <Field label="Recognise it by">
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={choice.field}
              onChange={(e) => onChange({ ...choice, field: e.target.value })}
            >
              {fields.map((f) => (
                <option key={f.key} value={f.key}>
                  {f.label}
                </option>
              ))}
            </select>
          </Field>
        )}
      </div>
      <p id={hintId} className={cn(chromeText.xs, 'text-ink3')}>
        {HINTS[choice.onMatch]}
      </p>
    </div>
  );
}
