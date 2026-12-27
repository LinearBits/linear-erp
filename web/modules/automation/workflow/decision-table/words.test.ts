import { describe, expect, it } from 'vitest';
import { formatDate } from '@erp/kit/format';
import { EMPTY_VOCABULARY, parseRuleGuide, schemaVocabulary } from '../lib/ruleFields';
import type { DecisionCellCondition } from './conditions';
import type { DecisionTableDoc } from './model';
import { conditionWords, opsFor, recordIdsIn, rowWords } from './words';

const words = parseRuleGuide({
  reads: [
    {
      name: '',
      fields: [
        { name: 'total', label: 'Total', kind: 'number' },
        { name: 'status', label: 'Status', kind: 'text', options: ['draft', 'on_hold'] },
        { name: 'notes', label: 'Notes', kind: 'text' },
        { name: 'is_paid', label: 'Paid', kind: 'yes_no' },
        { name: 'due_date', label: 'Due date', kind: 'date' },
        { name: 'customer_id', label: 'Customer', kind: 'record', record: 'Customer' },
      ],
    },
    {
      name: 'customer',
      label: 'Customer',
      fields: [{ name: 'credit_limit', label: 'Credit limit', kind: 'number' }],
    },
    {
      name: 'user',
      label: 'Who makes the change',
      fields: [{ name: 'roles', label: 'All roles', kind: 'data' }],
    },
  ],
  answers: [
    { name: 'allowed', label: 'Allow it', kind: 'yes_no' },
    { name: 'message', label: 'Message when it is refused', kind: 'text' },
    { name: 'require_role', label: 'Only with the role', kind: 'text' },
    { name: 'set.status', label: 'Status', kind: 'text', options: ['draft', 'on_hold'] },
    { name: 'set.due_date', label: 'Due date', kind: 'date' },
  ],
});

const say = (path: string, op: DecisionCellCondition['op'], value = '') =>
  conditionWords(path, { op, value }, words, new Map([['c-1', 'Blue Cafe']]));

describe('conditions in words', () => {
  it.each([
    [say('total', '>=', '1000'), 'Total is at least 1,000'],
    [say('total', '>', '=customer.credit_limit'), 'Total is more than Customer: Credit limit'],
    [say('total', 'between', '1..5'), 'Total is between 1 and 5'],
    [say('status', '==', 'on_hold'), 'Status is On hold'],
    [say('status', 'in', 'draft, on_hold'), 'Status is one of Draft or On hold'],
    [say('notes', 'contains', 'urgent'), 'Notes contains “urgent”'],
    [say('notes', 'empty'), 'Notes is empty'],
    [say('is_paid', '==', 'true'), 'Paid is Yes'],
    [say('is_paid', '!=', 'true'), 'Paid is No'],
    [say('is_paid', '==', 'false'), 'Paid is No'],
    [say('due_date', 'before', 'today-30'), 'Due date is before 30 days ago'],
    [say('due_date', 'on', 'today'), 'Due date is today'],
    [say('due_date', 'not_on', 'today-1'), 'Due date is not 1 day ago'],
    [say('due_date', 'on', '2026-12-01'), `Due date is on ${formatDate('2026-12-01')}`],
    [say('customer_id', '==', 'c-1'), 'Customer is Blue Cafe'],
    [say('customer_id', '==', 'c-2'), 'Customer is the chosen record'],
    [
      say('user.roles', 'has_any', 'manager, inventory_manager'),
      'Who makes the change: All roles includes any of Manager or Stock manager',
    ],
    [say('total', 'any'), ''],
  ])('%s', (said, expected) => {
    expect(said).toBe(expected);
  });

  it('offers the comparisons that fit what a field holds', () => {
    const ops = (path: string) => opsFor(words.readByPath.get(path)!);
    expect(ops('status')).toEqual(['==', '!=', 'in', 'not_in', 'filled', 'empty']);
    expect(ops('notes')).toContain('contains');
    expect(ops('total')).toContain('between');
    expect(ops('total')).not.toContain('contains');
    expect(ops('due_date')).toContain('on_or_after');
    expect(ops('user.roles')).toEqual(['has_any', 'has_none']);
  });
});

const table = (
  rules: readonly { when: DecisionTableDoc['rules'][0]['when']; then: Record<string, string> }[],
  outputs = ['allowed', 'message', 'require_role', 'set.status', 'set.due_date'],
): DecisionTableDoc => ({
  hitPolicy: 'first',
  inputs: ['total'],
  outputs,
  rules: rules.map((rule, i) => ({ id: `r${i}`, ...rule })),
});
const BIG = { total: { op: '>', value: '100' } } as const;
const ANY = { total: { op: 'any', value: '' } } as const;

describe('rows in words', () => {
  const then = (cells: Record<string, string>) =>
    rowWords(table([{ when: BIG, then: cells }]), 0, words).then;

  it('says what must be so', () => {
    const doc = table([
      { when: BIG, then: {} },
      { when: ANY, then: {} },
    ]);
    expect(rowWords(doc, 0, words).when).toBe('If Total is more than 100');
    expect(rowWords(doc, 1, words).when).toBe('In every other case');
    expect(rowWords(table([{ when: ANY, then: {} }]), 0, words).when).toBe('Always');
  });

  it('says what a rule on a record then does', () => {
    expect(then({ allowed: 'false', message: 'Ask first' })).toBe('refuse it with “Ask first”');
    expect(then({ allowed: 'false' })).toBe('refuse it');
    expect(then({ allowed: 'true' })).toBe('allow it');
    expect(then({ require_role: 'manager, Night lead' })).toBe(
      'ask for the role Manager or Night Lead',
    );
    expect(then({ require_role: '=["manager", "supervisor"]' })).toBe(
      'ask for the role Manager or Supervisor',
    );
    expect(then({ allowed: 'true', 'set.status': 'on_hold', 'set.due_date': '=now.date' })).toBe(
      'fill in Status with On hold, and fill in Due date with today',
    );
    expect(then({})).toBe('say nothing against it');
  });

  it('lists the answers of any other rule by name, a formula as it is written', () => {
    const plain = schemaVocabulary(
      [{ path: 'total', label: 'Total', kind: 'number' }],
      [{ path: 'approved', label: 'Approved', kind: 'yes_no' }],
      false,
    );
    const doc = table(
      [{ when: BIG, then: { approved: 'true', points: '=total * 2', left: '=total' } }],
      ['approved', 'points', 'left'],
    );
    expect(rowWords(doc, 0, plain)).toEqual({
      when: 'If Total is more than 100',
      then: 'Approved: Yes, Points: total * 2, Left: Total',
    });
    expect(rowWords(doc, 0, EMPTY_VOCABULARY).then).toContain('Left: total');
  });

  it('finds the records a table names', () => {
    const doc: DecisionTableDoc = {
      ...table([]),
      inputs: ['customer_id'],
      rules: [
        { id: 'a', when: { customer_id: { op: '==', value: 'c-1' } }, then: {} },
        { id: 'b', when: { customer_id: { op: 'filled', value: '' } }, then: {} },
      ],
    };
    expect(recordIdsIn(doc, words)).toEqual([{ entity: 'Customer', id: 'c-1' }]);
  });
});
