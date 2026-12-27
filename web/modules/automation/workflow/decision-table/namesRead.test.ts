import { describe, expect, it } from 'vitest';
import { starterGraph } from '../decision-graph/graphEdit';
import { vocabulary, type RuleField } from '../lib/ruleFields';
import type { DecisionTableDoc } from './model';
import { namesRead } from './namesRead';

const field = (path: string): RuleField => ({ path, label: path, kind: 'any' });
const words = vocabulary(
  [
    {
      name: '',
      label: 'Order',
      fields: ['total', 'credit_limit', 'status', 'customer.tier', 'note', 'amount'].map(field),
    },
  ],
  [field('allowed'), field('message')],
);

describe('the fields a rule looks at', () => {
  it('finds them in columns, comparisons, expressions and answers', () => {
    const doc: DecisionTableDoc = {
      hitPolicy: 'first',
      inputs: ['total', 'status'],
      outputs: ['message'],
      rules: [
        {
          id: 'a',
          when: {
            total: { op: '>', value: '=credit_limit' },
            status: { op: 'expr', value: '$ == "note" or customer.tier == "gold"' },
          },
          then: { message: 'note' },
        },
      ],
    };
    expect([...namesRead({ doc, graph: null }, words)].sort()).toEqual([
      'credit_limit',
      'customer.tier',
      'status',
      'total',
    ]);
  });

  it('finds them in the splits of a tree', () => {
    const doc: DecisionTableDoc = { hitPolicy: 'first', inputs: [], outputs: [], rules: [] };
    expect(namesRead({ doc, graph: starterGraph() }, words).has('amount')).toBe(true);
  });
});
