import type { SortValue } from '@linearbits/sdk/ui';

type SortKey = string | number | null | undefined;
type SortReaders<T> = Readonly<Record<string, (row: T) => SortKey>>;

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });

const present = (value: SortKey): value is string | number =>
  value !== null && value !== undefined && value !== '' && !Number.isNaN(value);

function compareKeys(a: string | number, b: string | number): number {
  return typeof a === 'number' && typeof b === 'number'
    ? a - b
    : collator.compare(String(a), String(b));
}

/**
 * `rows` in a `DataTable` sort order (`field` ascending, `-field` descending),
 * for a table sorted on the client. `valueOf` reads a row's value for the
 * field: a map of readers (`{ name: (row) => row.name }`) or one function
 * `(row, field)`. Numbers compare by value and text in the viewer's language
 * with numeric collation ("Item 2" before "Item 10"); empty values (`null`,
 * `undefined`, `''`, `NaN`) go last in both directions, and ties keep their
 * order. No sort, a field without a reader, or a function that knows no row's
 * value returns `rows` as given.
 */
export function sortRowsBy<T>(
  rows: readonly T[],
  sort: SortValue,
  valueOf: SortReaders<T> | ((row: T, field: string) => SortKey),
): readonly T[] {
  const descending = sort?.startsWith('-') ?? false;
  const field = descending ? sort?.slice(1) : sort;
  if (!field) return rows;
  const read: ((row: T) => SortKey) | undefined =
    typeof valueOf === 'function'
      ? (row) => valueOf(row, field)
      : Object.hasOwn(valueOf, field)
        ? valueOf[field]
        : undefined;
  if (!read) return rows;
  const keyed = rows.map((row, index) => ({ row, index, value: read(row) }));
  if (typeof valueOf === 'function' && keyed.every((entry) => entry.value === undefined)) {
    return rows;
  }
  return keyed
    .sort((a, b) => {
      if (present(a.value) && present(b.value)) {
        const order = compareKeys(a.value, b.value);
        return (descending ? -order : order) || a.index - b.index;
      }
      if (present(a.value) !== present(b.value)) return present(a.value) ? -1 : 1;
      return a.index - b.index;
    })
    .map((entry) => entry.row);
}
