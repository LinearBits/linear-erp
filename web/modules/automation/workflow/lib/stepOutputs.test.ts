import { describe, expect, it } from 'vitest';
import { createWorkflowNode } from './graph';
import type { FieldChoice } from './recordFields';
import { answeredRecordType, stepResults, stepsBefore } from './stepOutputs';
import type { WorkflowNodeData } from './types';

const at = { x: 0, y: 0 };
const FIELDS: Readonly<Record<string, readonly FieldChoice[]>> = {
  Customer: [{ name: 'credit_limit', label: 'Credit limit', kind: 'number' }],
};
const CATALOG = {
  rules: [
    {
      key: 'sales.credit_check',
      answers: [{ name: 'approved', label: 'Approved', kind: 'yes_no' }],
    },
  ],
  decisionTables: [{ id: 'dt-1', outputs: [{ field: 'tier', name: 'Shipping tier' }] }],
} as unknown as Parameters<typeof stepResults>[1];

const action = (actionType: string, params: WorkflowNodeData['params'] = {}) =>
  createWorkflowNode('action', at, { title: '', actionType, params });
const namesOf = (...step: Parameters<typeof action>) =>
  stepResults(action(...step), CATALOG, (type) => FIELDS[type] ?? []).fields.map((f) => [
    f.name,
    f.label,
  ]);

describe('stepResults', () => {
  it('answers the fields of the record a step found or changed', () => {
    const one = { entityType: 'Customer', entityId: '{{entity.customer_id}}' };
    expect(namesOf('find_record', one)).toEqual([['record.credit_limit', 'Credit limit']]);
    expect(namesOf('update_record', one)).toEqual([['record.credit_limit', 'Credit limit']]);
    expect(answeredRecordType({ actionType: 'create_invoice' })).toBe('Invoice');
    expect(answeredRecordType({ actionType: 'notify' })).toBe('');
  });

  it('answers how many records a search found', () => {
    expect(namesOf('find_record', { entityType: 'Customer', filters: {} })[0]).toEqual([
      'total',
      'How many were found',
    ]);
  });

  it('answers what a rule and a table decide', () => {
    expect(namesOf('business_rule', { ruleKey: 'sales.credit_check' })).toEqual([
      ['output.approved', 'Approved'],
    ]);
    expect(namesOf('decision_table', { tableId: 'dt-1' })).toEqual([
      ['output.tier', 'Shipping tier'],
    ]);
  });

  it('answers the fields a reader was asked for, and the categories as choices', () => {
    expect(
      namesOf('ai_extract', { fields: 'order number: the order it is about\nquantity\n?' }),
    ).toEqual([
      ['data.order number', 'order number'],
      ['data.quantity', 'quantity'],
    ]);
    const [category] = stepResults(
      action('ai_classify', { categories: 'Billing\n Delivery \n' }),
      undefined,
      () => [],
    ).fields;
    expect(category?.options).toEqual(['Billing', 'Delivery']);
  });

  it('names a step by its title, and one without by what it does', () => {
    expect(stepResults(action('send_email'), undefined, () => []).title).toBe('Send email');
    const named = createWorkflowNode('action', at, { title: ' Thank them ', actionType: 'notify' });
    expect(stepResults(named, undefined, () => []).title).toBe('Thank them');
  });

  it('answers what a script returned, under the name its language gives it', () => {
    const script = (scriptLanguage: WorkflowNodeData['scriptLanguage']) =>
      stepResults(createWorkflowNode('script', at, { scriptLanguage }), undefined, () => []);
    expect(script('expression').fields.map(({ name }) => name)).toEqual(['output']);
    expect(script('javascript').fields.map(({ name }) => name)).toEqual(['result']);
    expect(script('javascript').recordType).toBe('');
    const wait = createWorkflowNode('delay', at);
    expect(stepResults(wait, undefined, () => []).fields).toEqual([]);
  });

  it('says which kind of record a step hands on', () => {
    const find = action('find_record', { entityType: 'Customer', entityId: 'c-1' });
    expect(stepResults(find, undefined, () => []).recordType).toBe('Customer');
  });
});

describe('stepsBefore', () => {
  it('lists every step on a path to a step, not the ones after or beside it', () => {
    const [start, find, check, mail, other] = ['a', 'b', 'c', 'd', 'e'].map((id) => ({
      ...createWorkflowNode('action', at),
      id,
    }));
    const nodes = [start!, find!, check!, mail!, other!];
    const edges = [
      { id: '1', source: 'a', target: 'b' },
      { id: '2', source: 'b', target: 'c' },
      { id: '3', source: 'c', target: 'd' },
      { id: '4', source: 'a', target: 'e' },
    ];
    expect(stepsBefore('c', nodes, edges).map((node) => node.id)).toEqual(['a', 'b']);
    expect(stepsBefore('a', nodes, edges)).toEqual([]);
  });
});
