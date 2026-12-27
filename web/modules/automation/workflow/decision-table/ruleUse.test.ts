import { describe, expect, it } from 'vitest';
import { starterGraph } from '../decision-graph/graphEdit';
import { vocabulary, type RuleField } from '../lib/ruleFields';
import type { DecisionTableDoc } from './model';
import { ruleUse } from './ruleUse';

const field = (path: string, label: string): RuleField => ({ path, label, kind: 'any' });
const words = vocabulary(
  [
    { name: '', label: 'Order', fields: [field('total', 'Total'), field('amount', 'Amount')] },
    { name: 'customer', label: 'Customer', fields: [field('customer.tier', 'Tier')] },
  ],
  [field('discount', 'Discount'), field('note', 'Note')],
);
const NOTHING: DecisionTableDoc = { hitPolicy: 'first', inputs: [], outputs: [], rules: [] };
const labels = (fields: readonly RuleField[]) => fields.map((each) => each.label);

describe('what a rule uses of what it could', () => {
  it('puts what the table asks and answers apart, by names that say whose they are', () => {
    const doc: DecisionTableDoc = {
      hitPolicy: 'first',
      inputs: ['customer.tier', 'weight'],
      outputs: ['discount', 'note'],
      rules: [
        {
          id: 'gold',
          when: { 'customer.tier': { op: '==', value: 'gold' }, weight: { op: '>', value: '5' } },
          then: { discount: '10', note: '' },
        },
        { id: 'rest', when: {}, then: { discount: '0' } },
      ],
    };
    const use = ruleUse({ doc, graph: null, locked: null }, words);
    expect(labels(use.asks)).toEqual(['Customer: Tier', 'Weight']);
    expect(labels(use.couldAsk)).toEqual(['Total', 'Amount']);
    // A column that no row fills in answers nothing.
    expect(labels(use.answers)).toEqual(['Discount']);
    expect(labels(use.couldAnswer)).toEqual(['Note']);
  });

  it('reads the steps of a tree', () => {
    const use = ruleUse({ doc: NOTHING, graph: starterGraph(), locked: null }, words);
    // The second one is a field only this tree speaks of.
    expect(labels(use.asks)).toEqual(['Amount', 'Customer tier']);
    expect(labels(use.couldAsk)).toEqual(['Total', 'Customer: Tier']);
  });
});
