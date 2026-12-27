import { describe, expect, it } from 'vitest';
import type { LintIssue } from '../lib/logicStudio';
import { parseRuleGuide } from '../lib/ruleFields';
import type { DecisionTableDoc } from './model';
import { placeIssues, problemPlace, tableProblems } from './problems';

const words = parseRuleGuide({
  reads: [
    {
      name: '',
      fields: [
        { name: 'total', label: 'Total', kind: 'number' },
        { name: 'status', label: 'Status', kind: 'text', options: ['draft', 'confirmed'] },
      ],
    },
    {
      name: 'customer',
      label: 'Customer',
      fields: [{ name: 'tier', label: 'Tier', kind: 'text' }],
    },
  ],
  answers: [
    { name: 'allowed', label: 'Allow it', kind: 'yes_no' },
    { name: 'set.discount', label: 'Discount', kind: 'number' },
  ],
});

const doc: DecisionTableDoc = {
  hitPolicy: 'first',
  inputs: ['total', 'status', 'customer.tier'],
  outputs: ['allowed', 'set.discount'],
  rules: [
    {
      id: 'a',
      when: {
        total: { op: '==', value: 'lots' },
        status: { op: '==', value: 'confimed' },
        'customer.tier': { op: 'expr', value: '> limit +' },
      },
      then: { allowed: 'false', 'set.discount': 'ten' },
    },
    {
      id: 'b',
      when: {
        total: { op: '>=', value: '' },
        status: { op: 'any', value: '' },
        'customer.tier': { op: 'any', value: '' },
      },
      then: { allowed: 'true', 'set.discount': '= total * 0.1' },
    },
  ],
};

const issue = (message: string, row = 0, severity: LintIssue['severity'] = 'error'): LintIssue => ({
  code: 'x',
  table: '',
  row,
  message,
  severity,
});

describe('what keeps a table from being saved', () => {
  it('names the cell and says it in a sentence', () => {
    const problems = tableProblems(doc, words);
    expect(problems.map((p) => [problemPlace(p, words), p.message])).toEqual([
      ['Row 1, Total', 'Total is a number, and lots is not one.'],
      ['Row 1, Fill in Discount', 'Discount is a number, and ten is not one.'],
      ['Row 2, Total', 'Add a value to compare with, or choose “can be anything”.'],
    ]);
  });

  it('says nothing of a table that can be stored', () => {
    expect(tableProblems({ ...doc, rules: [] }, words)).toEqual([]);
  });
});

describe('what the server found, at its cell', () => {
  it.each([
    [
      '> limit + for "customer.tier" cannot be read, so it would never match (x)',
      1,
      'customer.tier',
    ],
    ['Status is never "confimed". Did you mean "confirmed"?', 1, 'status'],
    ['"limit" is not a field this rule can read', 1, 'customer.tier'],
    ['"set.discount" cannot be filled in here', 0, 'set.discount'],
    ['can never match: row 1 already matches the same inputs', 2, undefined],
  ])('%s', (message, row, field) => {
    const [placed] = placeIssues([issue(message, row)], doc, words);
    expect(placed).toMatchObject({ row, message });
    expect(placed?.field).toBe(field);
  });
});
