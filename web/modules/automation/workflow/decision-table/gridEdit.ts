import { ANY_VALUE, type DecisionCellCondition } from './conditions';
import { nextRuleId, type DecisionRuleRow, type DecisionTableDoc } from './model';

/** Changes to a decision table's columns and rows. */

export type ColumnSide = 'input' | 'output';

export const columnsOn = (doc: DecisionTableDoc, side: ColumnSide): readonly string[] =>
  side === 'input' ? doc.inputs : doc.outputs;

export function withColumn(doc: DecisionTableDoc, side: ColumnSide, field: string) {
  if (columnsOn(doc, side).includes(field)) return doc;
  return side === 'input'
    ? {
        ...doc,
        inputs: [...doc.inputs, field],
        rules: doc.rules.map((r) => ({ ...r, when: { ...r.when, [field]: ANY_VALUE } })),
      }
    : {
        ...doc,
        outputs: [...doc.outputs, field],
        rules: doc.rules.map((r) => ({ ...r, then: { ...r.then, [field]: '' } })),
      };
}

const without = <T>(cells: Readonly<Record<string, T>>, field: string) =>
  Object.fromEntries(Object.entries(cells).filter(([key]) => key !== field));

export function withoutColumn(
  doc: DecisionTableDoc,
  side: ColumnSide,
  field: string,
): DecisionTableDoc {
  return side === 'input'
    ? {
        ...doc,
        inputs: doc.inputs.filter((f) => f !== field),
        rules: doc.rules.map((r) => ({ ...r, when: without(r.when, field) })),
      }
    : {
        ...doc,
        outputs: doc.outputs.filter((f) => f !== field),
        rules: doc.rules.map((r) => ({ ...r, then: without(r.then, field) })),
      };
}

const renamed = <T>(cells: Readonly<Record<string, T>>, from: string, to: string) =>
  Object.fromEntries(Object.entries(cells).map(([key, cell]) => [key === from ? to : key, cell]));

/** The column reads or answers `to` instead, with the cells it had. */
export function withColumnField(
  doc: DecisionTableDoc,
  side: ColumnSide,
  from: string,
  to: string,
): DecisionTableDoc {
  if (from === to || columnsOn(doc, side).includes(to)) return doc;
  const swap = (fields: readonly string[]) => fields.map((f) => (f === from ? to : f));
  return side === 'input'
    ? {
        ...doc,
        inputs: swap(doc.inputs),
        rules: doc.rules.map((r) => ({ ...r, when: renamed(r.when, from, to) })),
      }
    : {
        ...doc,
        outputs: swap(doc.outputs),
        rules: doc.rules.map((r) => ({ ...r, then: renamed(r.then, from, to) })),
      };
}

/** How many rows say something in the column. */
export function filledCells(doc: DecisionTableDoc, side: ColumnSide, field: string): number {
  return doc.rules.filter((r) =>
    side === 'input' ? (r.when[field]?.op ?? 'any') !== 'any' : (r.then[field] ?? '').trim() !== '',
  ).length;
}

export function emptyRow(doc: DecisionTableDoc): DecisionRuleRow {
  return {
    id: nextRuleId(),
    when: Object.fromEntries(doc.inputs.map((field) => [field, ANY_VALUE])),
    then: Object.fromEntries(doc.outputs.map((field) => [field, ''])),
  };
}

/** Whether a row matches everything, so the rows after it are never asked. */
export const matchesAll = (doc: DecisionTableDoc, row: DecisionRuleRow): boolean =>
  doc.inputs.every((field) => (row.when[field]?.op ?? 'any') === 'any');

/** A new row, in front of a last row that matches everything: after it, it would never be asked. */
export function withRow(doc: DecisionTableDoc, row: DecisionRuleRow = emptyRow(doc)) {
  const last = doc.rules.at(-1);
  const before =
    doc.hitPolicy === 'first' && last && doc.inputs.length > 0 && matchesAll(doc, last);
  return {
    ...doc,
    rules: before ? [...doc.rules.slice(0, -1), row, last] : [...doc.rules, row],
  };
}

export const withoutRow = (doc: DecisionTableDoc, id: string): DecisionTableDoc => ({
  ...doc,
  rules: doc.rules.filter((r) => r.id !== id),
});

export function withRowMoved(doc: DecisionTableDoc, index: number, delta: -1 | 1) {
  const target = index + delta;
  const rules = [...doc.rules];
  const [row] = rules.splice(index, 1);
  if (!row || target < 0 || target >= doc.rules.length) return doc;
  rules.splice(target, 0, row);
  return { ...doc, rules };
}

/** A copy of the row under it. */
export function withRowCopied(doc: DecisionTableDoc, index: number): DecisionTableDoc {
  const row = doc.rules[index];
  if (!row) return doc;
  return {
    ...doc,
    rules: [
      ...doc.rules.slice(0, index + 1),
      { ...row, id: nextRuleId() },
      ...doc.rules.slice(index + 1),
    ],
  };
}

const changeRow = (
  doc: DecisionTableDoc,
  id: string,
  change: (row: DecisionRuleRow) => DecisionRuleRow,
): DecisionTableDoc => ({
  ...doc,
  rules: doc.rules.map((r) => (r.id === id ? change(r) : r)),
});

export const withCondition = (
  doc: DecisionTableDoc,
  id: string,
  field: string,
  cell: DecisionCellCondition,
) => changeRow(doc, id, (r) => ({ ...r, when: { ...r.when, [field]: cell } }));

export const withAnswer = (doc: DecisionTableDoc, id: string, field: string, value: string) =>
  changeRow(doc, id, (r) => ({ ...r, then: { ...r.then, [field]: value } }));

export const withNote = (doc: DecisionTableDoc, id: string, description: string) =>
  changeRow(doc, id, (r) => ({ ...r, description }));
