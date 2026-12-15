import { describe, expect, it } from 'vitest';
import { sortRowsBy } from './sort';

interface Row {
  readonly id: string;
  readonly name: string | null;
  readonly amount: number | null;
}

const rows: readonly Row[] = [
  { id: 'a', name: 'Item 10', amount: 5 },
  { id: 'b', name: null, amount: 2 },
  { id: 'c', name: 'item 2', amount: null },
  { id: 'd', name: '', amount: 5 },
  { id: 'e', name: 'Banana', amount: Number.NaN },
  { id: 'f', name: 'apple', amount: 9 },
];

const readers = {
  name: (row: Row) => row.name,
  amount: (row: Row) => row.amount,
};

const ids = (sorted: readonly Row[]) => sorted.map((row) => row.id).join('');

describe('sortRowsBy', () => {
  it('sorts text in the viewer language with numeric collation, empties last both ways', () => {
    expect(ids(sortRowsBy(rows, 'name', readers))).toBe('fecabd');
    expect(ids(sortRowsBy(rows, '-name', readers))).toBe('acefbd');
  });

  it('sorts numbers by value, keeps ties in order both ways, and puts NaN and null last', () => {
    expect(ids(sortRowsBy(rows, 'amount', readers))).toBe('badfce');
    expect(ids(sortRowsBy(rows, '-amount', readers))).toBe('fadbce');
  });

  it('reads through one function of the row and field', () => {
    const valueOf = (row: Row, field: string) =>
      field === 'amount' ? row.amount : field === 'name' ? row.name : undefined;
    expect(ids(sortRowsBy(rows, '-amount', valueOf))).toBe('fadbce');
    expect(sortRowsBy(rows, 'unknown', valueOf)).toBe(rows);
  });

  it('returns the rows as given without a usable sort', () => {
    expect(sortRowsBy(rows, undefined, readers)).toBe(rows);
    expect(sortRowsBy(rows, '', readers)).toBe(rows);
    expect(sortRowsBy(rows, '-', readers)).toBe(rows);
    expect(sortRowsBy(rows, 'missing', readers)).toBe(rows);
    expect(sortRowsBy(rows, 'toString', readers)).toBe(rows);
  });

  it('does not change the input', () => {
    const before = ids(rows);
    sortRowsBy(rows, '-name', readers);
    expect(ids(rows)).toBe(before);
  });
});
