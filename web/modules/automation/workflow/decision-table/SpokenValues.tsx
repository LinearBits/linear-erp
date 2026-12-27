import { useMemo, useState } from 'react';
import { Btn } from '@linearbits/sdk/ui';
import { countOf, formatList } from '@erp/kit/format';
import type { TraceChange } from '../decision-graph/trace';
import type { RuleField } from '../lib/ruleFields';
import { cellText } from './cells';
import { flatValues } from './trialValues';
import { useNamesOf } from './useRecordNames';
import { valueWords, type RecordNames } from './words';

function spokenValue(value: unknown, field: RuleField | undefined, names: RecordNames): string {
  if (Array.isArray(value)) {
    if (value.length === 0) return 'none';
    const plain = value.every((item) => item === null || typeof item !== 'object');
    return plain
      ? formatList(value.map((item) => valueWords(cellText(item), field, names)))
      : `${value.length} in a list`;
  }
  if (value === null || value === undefined || value === '') return 'empty';
  if (typeof value === 'object') return 'nothing in it';
  return valueWords(cellText(value), field, names);
}

/** Records among values, for their names to be looked up. */
const recordsAmong = (
  values: readonly (readonly [value: unknown, field: RuleField | undefined])[],
): readonly { readonly entity: string; readonly id: string }[] =>
  values.flatMap(([value, field]) =>
    field?.kind === 'record' && field.record && typeof value === 'string' && value !== ''
      ? [{ entity: field.record, id: value }]
      : [],
  );

/** What a rule was told or answered: the name of each field and its value, records by name. */
export function SpokenValues({
  values,
  fieldOf,
  labelOf,
  label,
}: {
  readonly values: Readonly<Record<string, unknown>>;
  /** Keep it between renders: the records in the values are looked up again when it changes. */
  readonly fieldOf: (path: string) => RuleField | undefined;
  readonly labelOf: (path: string) => string;
  readonly label: string;
}) {
  const rows = useMemo(
    () => flatValues(values).map(([path, value]) => ({ path, value, field: fieldOf(path) })),
    [values, fieldOf],
  );
  const named = useMemo(
    () => recordsAmong(rows.map(({ value, field }) => [value, field] as const)),
    [rows],
  );
  const names = useNamesOf(named);
  return (
    <dl aria-label={label} className="m-0 grid gap-x-4 gap-y-1 text-sm sm:grid-cols-[auto_1fr]">
      {rows.map(({ path, value, field }) => (
        <div key={path} className="contents">
          <dt className="text-ink3">{labelOf(path)}</dt>
          <dd className="m-0 mb-1 font-medium wrap-anywhere text-ink sm:mb-0">
            {spokenValue(value, field, names)}
          </dd>
        </div>
      ))}
    </dl>
  );
}

const decimalsOf = (value: number): number => (String(value).split('.')[1] ?? '').length;

/** Two numbers with as many decimals as each other: "10.00" and "8.50". */
function numberPair(before: number, after: number): readonly [string, string] {
  const most = Math.max(decimalsOf(before), decimalsOf(after));
  const format = new Intl.NumberFormat(undefined, {
    minimumFractionDigits: most === 0 ? 0 : Math.min(Math.max(most, 2), 6),
    maximumFractionDigits: 6,
  });
  return [format.format(before), format.format(after)];
}

/** The changes most worth reading first: what was something else before, then what is new. */
const inOrder = (changes: readonly TraceChange[]): readonly TraceChange[] => [
  ...changes.filter((change) => change.before !== undefined),
  ...changes.filter((change) => change.before === undefined),
];

const SHOWN = 4;

/** What a step gave another value, field by field: "Price so far: 10.00 → 8.50". */
export function SpokenChanges({
  changes,
  nameOf,
  label,
}: {
  readonly changes: readonly TraceChange[];
  /** What a changed field is called and holds. Keep it between renders. */
  readonly nameOf: (path: string) => RuleField;
  readonly label: string;
}) {
  const rows = useMemo(
    () => inOrder(changes).map((change) => ({ ...change, named: nameOf(change.field) })),
    [changes, nameOf],
  );
  const named = useMemo(
    () =>
      recordsAmong(
        rows.flatMap(({ before, after, named: field }) => [
          [before, field] as const,
          [after, field] as const,
        ]),
      ),
    [rows],
  );
  const names = useNamesOf(named);
  const [all, setAll] = useState(false);
  // One more than the limit takes no more room than the button for it.
  const shown = all || rows.length <= SHOWN + 1 ? rows : rows.slice(0, SHOWN);
  return (
    <>
      <ul aria-label={label} className="m-0 list-none space-y-0.5 p-0">
        {shown.map(({ field, before, after, named: known }) => {
          const [was, is] =
            typeof before === 'number' && typeof after === 'number'
              ? numberPair(before, after)
              : [spokenValue(before, known, names), spokenValue(after, known, names)];
          return (
            <li key={field} className="wrap-anywhere">
              {known.label}:{' '}
              {before !== undefined && (
                <>
                  {was} <span aria-hidden="true">→</span>
                  <span className="sr-only">is now</span>{' '}
                </>
              )}
              <span className="font-medium text-ink">{is}</span>
            </li>
          );
        })}
      </ul>
      {shown.length < rows.length && (
        <Btn size="xs" variant="quiet" onClick={() => setAll(true)}>
          Show {countOf(rows.length - shown.length, 'more value')}
        </Btn>
      )}
    </>
  );
}
