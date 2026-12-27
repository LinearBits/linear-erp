import { useMemo } from 'react';
import { formatList } from '@erp/kit/format';
import type { RuleField } from '../lib/ruleFields';
import { cellText } from './cells';
import { flatValues } from './trialValues';
import { useNamesOf } from './useRecordNames';
import { valueWords, type RecordNames } from './words';

function saidValue(value: unknown, field: RuleField | undefined, names: RecordNames): string {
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
    () =>
      rows.flatMap(({ value, field }) =>
        field?.kind === 'record' && field.record && typeof value === 'string' && value !== ''
          ? [{ entity: field.record, id: value }]
          : [],
      ),
    [rows],
  );
  const names = useNamesOf(named);
  return (
    <dl aria-label={label} className="m-0 grid gap-x-4 gap-y-1 text-sm sm:grid-cols-[auto_1fr]">
      {rows.map(({ path, value, field }) => (
        <div key={path} className="contents">
          <dt className="text-ink3">{labelOf(path)}</dt>
          <dd className="m-0 mb-1 font-medium wrap-anywhere text-ink sm:mb-0">
            {saidValue(value, field, names)}
          </dd>
        </div>
      ))}
    </dl>
  );
}
