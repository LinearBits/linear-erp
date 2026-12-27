// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from 'vitest';
import type { DecisionGraph } from '../decision-graph/graph';
import type { TraceStep } from '../decision-graph/trace';
import { decidingRows, goToSpokenRow, rowPlace } from './decidingRows';
import type { DecisionTableDoc } from './model';

const doc = (...ids: readonly string[]): DecisionTableDoc => ({
  hitPolicy: 'collect',
  inputs: [],
  outputs: [],
  rules: ids.map((id) => ({ id, when: {}, then: {} })),
});
const step = (nodeId: string, ...matchedRules: readonly string[]): TraceStep => ({
  nodeId,
  name: nodeId,
  type: 'decisionTableNode',
  order: 1,
  input: null,
  output: null,
  duration: '',
  matchedRules,
  branches: [],
  changed: [],
});
const TREE = {
  nodes: [
    { id: 'in', kind: 'request', name: 'Question', x: 0, y: 0 },
    { id: 'big', kind: 'table', name: 'Large orders', x: 0, y: 0, table: doc('a', 'b') },
    { id: 'small', kind: 'table', name: 'Other orders', x: 0, y: 0, table: doc('a') },
  ],
  edges: [],
} as unknown as DecisionGraph;

describe('the rows that decided', () => {
  it('are named by their number in the table', () => {
    const rows = decidingRows({ doc: doc('x', 'y', 'z'), graph: null }, [step('t', 'z', 'x')]);
    expect(rows).toEqual([
      { row: 1, name: 'Row 1' },
      { row: 3, name: 'Row 3' },
    ]);
    expect(decidingRows({ doc: doc('x'), graph: null }, [step('t', 'gone')])).toEqual([]);
  });

  it('are named with their step in a tree, where rows of two tables may be called the same', () => {
    const rows = decidingRows({ doc: doc(), graph: TREE }, [step('small', 'a'), step('in', 'a')]);
    expect(rows).toEqual([{ row: 1, nodeId: 'small', name: 'Other orders, row 1' }]);
    expect(rowPlace(rows[0]!)).toMatchObject({ step: { nodeId: 'small', cell: { row: 1 } } });
    expect(rowPlace({ row: 2, name: 'Row 2' })).toMatchObject({ cell: { row: 2 } });
  });
});

describe('going to a row of a rule that is read out', () => {
  afterEach(() => document.body.replaceChildren());

  it('lands on the row, on its step when it is gone, and else on the rule', () => {
    document.body.innerHTML = `
      <div id="rule" tabindex="-1">
        <section id="big" data-rule-step="big" tabindex="-1"><p data-rule-row="1" tabindex="-1"></p></section>
        <section id="small" data-rule-step="small" tabindex="-1"><p id="there" data-rule-row="1" tabindex="-1"></p></section>
      </div>`;
    const root = document.getElementById('rule')!;
    const go = (row: number, nodeId?: string) => {
      goToSpokenRow(root, rowPlace({ row, nodeId, name: '' }));
      return document.activeElement?.id;
    };
    expect(go(1, 'small')).toBe('there');
    expect(go(7, 'big')).toBe('big');
    expect(go(1, 'gone')).toBe('rule');
  });
});
