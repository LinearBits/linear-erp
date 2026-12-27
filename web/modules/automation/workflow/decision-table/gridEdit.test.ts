import { describe, expect, it } from 'vitest';
import {
  filledCells,
  withColumn,
  withColumnField,
  withoutColumn,
  withRow,
  withRowCopied,
  withRowMoved,
} from './gridEdit';
import type { DecisionTableDoc } from './model';

const doc: DecisionTableDoc = {
  hitPolicy: 'first',
  inputs: ['total'],
  outputs: ['allowed'],
  rules: [
    { id: 'big', when: { total: { op: '>', value: '100' } }, then: { allowed: 'false' } },
    { id: 'rest', when: { total: { op: 'any', value: '' } }, then: { allowed: 'true' } },
  ],
};
const ids = (table: DecisionTableDoc) => table.rules.map((r) => r.id);

describe('changing a table', () => {
  it('adds a column once, blank in every row', () => {
    const next = withColumn(doc, 'input', 'status');
    expect(next.inputs).toEqual(['total', 'status']);
    expect(next.rules[0]?.when['status']).toEqual({ op: 'any', value: '' });
    expect(withColumn(doc, 'input', 'total')).toBe(doc);
    expect(withColumn(doc, 'output', 'message').rules[1]?.then['message']).toBe('');
  });

  it('keeps the cells when a column reads another field', () => {
    const next = withColumnField(doc, 'input', 'total', 'subtotal');
    expect(next.inputs).toEqual(['subtotal']);
    expect(next.rules[0]?.when).toEqual({ subtotal: { op: '>', value: '100' } });
    expect(withColumnField(withColumn(doc, 'input', 'x'), 'input', 'x', 'total').inputs).toEqual([
      'total',
      'x',
    ]);
  });

  it('counts what a column says before it goes', () => {
    expect(filledCells(doc, 'input', 'total')).toBe(1);
    expect(filledCells(doc, 'output', 'allowed')).toBe(2);
    expect(withoutColumn(doc, 'output', 'allowed').rules[0]?.then).toEqual({});
  });

  it('puts a new row before the one for every other case, which would hide it', () => {
    const added = withRow(doc);
    expect(added.rules).toHaveLength(3);
    expect(added.rules[2]?.id).toBe('rest');
    expect(withRow({ ...doc, hitPolicy: 'collect' }).rules[1]?.id).toBe('rest');
    expect(ids(withRow({ ...doc, rules: doc.rules.slice(0, 1) }))[0]).toBe('big');
  });

  it('moves and copies rows', () => {
    expect(ids(withRowMoved(doc, 1, -1))).toEqual(['rest', 'big']);
    expect(withRowMoved(doc, 0, -1)).toBe(doc);
    expect(withRowMoved(doc, 1, 1)).toBe(doc);
    const copied = withRowCopied(doc, 0);
    expect(copied.rules.map((r) => r.then['allowed'])).toEqual(['false', 'false', 'true']);
    expect(new Set(ids(copied)).size).toBe(3);
  });
});
