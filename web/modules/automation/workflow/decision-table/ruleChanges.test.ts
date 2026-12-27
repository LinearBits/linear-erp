import { describe, expect, it } from 'vitest';
import { graphToJdm } from '../decision-graph/graph';
import { starterGraph, tableAsGraph } from '../decision-graph/graphEdit';
import { vocabulary, type RuleField } from '../lib/ruleFields';
import { gridToJdm } from './jdm';
import type { DecisionRuleRow, DecisionTableDoc } from './model';
import { contentChanges } from './ruleChanges';

const field = (path: string, label: string, kind: RuleField['kind']): RuleField => ({
  path,
  label,
  kind,
});
const words = vocabulary(
  [{ name: '', label: 'Sales order', fields: [field('total', 'Total', 'number')] }],
  [field('allowed', 'Allowed', 'yes_no'), field('message', 'Message', 'text')],
  { hook: true },
);

const limit = (id: string, total: string, message = 'Too much'): DecisionRuleRow => ({
  id,
  when: { total: { op: '>', value: total } },
  then: { allowed: 'false', message },
});
const table = (...rules: DecisionRuleRow[]): DecisionTableDoc => ({
  hitPolicy: 'first',
  inputs: ['total'],
  outputs: ['allowed', 'message'],
  rules,
});
const changes = (before: DecisionTableDoc | null, after: DecisionTableDoc) =>
  contentChanges(before ? gridToJdm(before) : undefined, gridToJdm(after), words);

describe('what a version of a rule changes', () => {
  it('says a changed row as it was and as it becomes', () => {
    const [change, ...rest] = changes(table(limit('a', '500')), table(limit('a', '1000')));
    expect(rest).toEqual([]);
    expect(change).toMatchObject({ kind: 'changed', place: 'Row 1' });
    expect(change?.before).toMatch(/^If Total .*500: refuse it with “Too much”$/);
    expect(change?.after).toMatch(/^If Total .*1,000: refuse it with “Too much”$/);
  });

  it('lists new rows and rows that are gone, and nothing for rows that only moved down', () => {
    const found = changes(
      table(limit('a', '500'), limit('b', '900')),
      table(limit('c', '100'), limit('a', '500')),
    );
    expect(found.map(({ kind, place }) => [kind, place])).toEqual([
      ['added', 'Row 1'],
      ['removed', 'Row 2'],
    ]);
  });

  it('knows a row by what it says when the rows were numbered again', () => {
    expect(changes(table(limit('a', '500')), table(limit('other', '500')))).toEqual([]);
  });

  it('says when only the order changed, since the first row that fits decides', () => {
    const [a, b] = [limit('a', '500'), limit('b', '900', 'Ask first')];
    expect(changes(table(a, b), table(b, a))).toEqual([
      expect.objectContaining({ place: 'Order of the rows' }),
    ]);
  });

  it('takes everything as new when nothing ran before', () => {
    expect(changes(null, table(limit('a', '500'))).map((change) => change.kind)).toEqual(['added']);
  });

  it('compares trees step by step, and a tree of one table as the table it is', () => {
    const before = table(limit('a', '500'));
    const oneTable = graphToJdm(tableAsGraph(table(limit('a', '700')), 'Limit'));
    expect(contentChanges(gridToJdm(before), oneTable, words).map((c) => c.place)).toEqual([
      'Row 1',
    ]);

    const tree = starterGraph();
    const later = {
      ...tree,
      nodes: tree.nodes.map((node) =>
        node.kind === 'expression'
          ? { ...node, rows: node.rows.map((row) => ({ ...row, value: '99' })) }
          : node,
      ),
    };
    const found = contentChanges(graphToJdm(tree), graphToJdm(later), words);
    expect(found.length).toBeGreaterThan(0);
    expect(found.every((change) => change.kind === 'changed')).toBe(true);
    expect(found[0]?.after).toContain('99');
  });
});
