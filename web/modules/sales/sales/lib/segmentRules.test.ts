import { describe, expect, it, vi } from 'vitest';
import type { ErpEntityField } from '@erp/kit/entity';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

import {
  describeRule,
  draftsOf,
  newRule,
  ruleOps,
  rulesFrom,
  sameRules,
  storedRules,
  type SegmentRule,
} from './segmentRules';

const own: readonly ErpEntityField[] = [
  { key: 'custom_fields.floor', label: 'Floor', type: 'number' },
  {
    key: 'custom_fields.trade',
    label: 'Trade',
    type: 'enum',
    options: [{ value: 'true', label: 'Yes' }],
  },
];
const words = {
  own,
  money: (v: number) => `$${v}`,
  groupName: (id: string) => ({ g1: 'Trade' })[id],
};

const rules: readonly SegmentRule[] = [
  { field: 'spent', op: 'at_least', value: 500, days: 90 },
  { field: 'orders', op: 'at_most', value: 1 },
  { field: 'last_purchase', op: 'before', days: 60 },
  { field: 'last_purchase', op: 'never' },
  { field: 'group', op: 'in', value: ['g1'] },
  { field: 'group', op: 'not_in', value: ['g1', 'gone'] },
  { field: 'city', op: 'in', value: ['Cairo', 'Giza'] },
  { field: 'custom_fields.floor', op: 'at_least', value: 3 },
  { field: 'custom_fields.trade', op: 'is', value: 'true' },
  { field: 'custom_fields.old', op: 'filled' },
];

describe('segment rules', () => {
  it('reads as words', () => {
    expect(rules.map((r) => describeRule(r, words))).toEqual([
      'Spent at least $500 in the last 90 days',
      'Bought at most 1 time',
      'Last bought more than 60 days ago',
      'Never bought anything',
      'In Trade',
      'Not in 2 chosen groups',
      'Lives in Cairo or Giza',
      'Floor at least 3',
      'Trade is Yes',
      'A field no longer in use is filled in',
    ]);
  });

  it('comes back from the form as it was stored', () => {
    const drafts = draftsOf(storedRules({ id: 's', rules }));
    expect(sameRules(drafts, rules)).toBe(true);
    const asked = rulesFrom(drafts);
    expect(asked.ok && asked.rules.slice(0, 7)).toEqual(rules.slice(0, 7));
    expect(sameRules(drafts.slice(1), rules)).toBe(false);
    expect(storedRules({ id: 's', rules: null })).toEqual([]);
  });

  it('says which rule is unfinished', () => {
    const cases: readonly [Partial<ReturnType<typeof newRule>>, string][] = [
      [{ field: 'spent', value: '' }, 'Enter a number of 0 or more.'],
      [{ field: 'orders', value: '1.5' }, 'Enter a whole number.'],
      [
        { field: 'spent', value: '1', days: '9999' },
        'Enter up to 3650 days, or leave the days empty.',
      ],
      [{ field: 'last_purchase', op: 'within', days: '' }, 'Enter between 1 and 3650 days.'],
      [{ field: 'city', op: 'in' }, 'Choose at least one.'],
      [{ field: 'custom_fields.floor', op: 'is' }, 'Enter a value.'],
    ];
    for (const [patch, error] of cases) {
      const draft = { ...newRule(), ...patch };
      expect(rulesFrom([{ ...newRule(), value: '5' }, draft])).toEqual({
        ok: false,
        key: draft.key,
        error,
      });
    }
  });

  it('asks of an own field what its type allows', () => {
    const asks = (field: string) => ruleOps(field, own).map((o) => o.value);
    expect(asks('custom_fields.floor')).toContain('at_least');
    expect(asks('custom_fields.trade')).toEqual(['is', 'is_not', 'filled', 'empty']);
  });
});
