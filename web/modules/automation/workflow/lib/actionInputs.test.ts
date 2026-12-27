import { describe, expect, it } from 'vitest';
import { actionInputs, actionParamsFromInputs, matchAction, requireFinished } from './actionInputs';
import { getAction } from './actions';
import { WorkflowGraphError } from './errors';

const action = (id: string) => {
  const found = getAction(id);
  if (!found) throw new Error(`no action ${id}`);
  return found;
};

describe('an action step as executor inputs', () => {
  it('sends the fixed inputs first, then the filled fields it reads, typed', () => {
    expect(
      actionInputs(action('assign_task'), {
        entityId: '{{entity.id}}',
        data: '{"assigned_to":"u1"}',
      }),
    ).toEqual([
      { name: 'entityType', value: 'Task', type: 'string' },
      { name: 'entityId', value: '{{entity.id}}', type: 'string' },
      { name: 'data', value: { assigned_to: 'u1' }, type: 'json' },
    ]);
  });

  it('leaves out empty fields and fields that do not apply', () => {
    const names = actionInputs(action('request_approval'), {
      title: 'Approve it',
      approverType: 'user',
      approverRole: 'manager',
      message: '  ',
    }).map((item) => item.name);
    expect(names).toEqual(['title', 'approverType']);
  });

  it('puts a fact inside what it belongs to, where a rule or a table reads it', () => {
    const facts = { 'customer.tier': 'gold', total: '{{entity.total}}' };
    const stored = { customer: { tier: 'gold' }, total: '{{entity.total}}' };
    for (const [id, named] of [
      ['business_rule', { ruleKey: 'pricing.resolve' }],
      ['decision_table', { tableId: 't1' }],
    ] as const) {
      expect(actionInputs(action(id), { ...named, input: facts })).toContainEqual({
        name: 'input',
        value: stored,
        type: 'json',
      });
      expect(actionParamsFromInputs(action(id), { ...named, input: stored })['input']).toEqual(
        facts,
      );
    }
  });

  it('keeps the names a search and another system are given', () => {
    const filters = { 'custom_fields.region': 'Giza' };
    expect(actionInputs(action('find_record'), { entityType: 'Customer', filters })).toContainEqual(
      { name: 'filters', value: filters, type: 'json' },
    );
    const payload = { 'a.b': 1, c: { d: 2 } };
    expect(
      actionInputs(action('edge_function'), { functionName: 'notify', payload }),
    ).toContainEqual({ name: 'payload', value: payload, type: 'json' });
    expect(actionParamsFromInputs(action('edge_function'), { payload })['payload']).toEqual(
      payload,
    );
  });

  it('reads numbers and keeps a templated value as written', () => {
    const find = action('find_record');
    expect(actionInputs(find, { entityType: 'Invoice', limit: '25' })).toContainEqual({
      name: 'limit',
      value: 25,
      type: 'number',
    });
    expect(actionInputs(find, { entityType: 'Invoice', limit: '{{n}}' })).toContainEqual({
      name: 'limit',
      value: '{{n}}',
      type: 'number',
    });
  });

  it('refuses a field of a record that was added and never filled in', () => {
    const update = action('update_record');
    const check = (data: unknown) => () => requireFinished(update, { data });
    expect(check({ status: 'open', customer_id: '' })).toThrow(
      'Give “Customer” a value, or remove it from “Fields to change”',
    );
    expect(check({ '': '' })).toThrow('Name the empty line of “Fields to change”, or remove it');
    // Nothing on purpose, and what somebody wrote as JSON, are taken as they are.
    expect(check({ due_date: null })).not.toThrow();
    expect(check('{"notes":""}')).not.toThrow();
    expect(() => requireFinished(action('business_rule'), { input: { note: '' } })).not.toThrow();
  });

  it('refuses JSON the executor would misread', () => {
    const create = action('create_record');
    expect(() => actionInputs(create, { entityType: 'Invoice', data: '{oops' })).toThrow(
      WorkflowGraphError,
    );
    expect(() => actionInputs(create, { entityType: 'Invoice', data: '[1]' })).toThrow(
      '“Fields to fill in” must be a JSON object',
    );
    expect(() => actionInputs(action('find_record'), { limit: 'many' })).toThrow(
      '“At most” must be a number',
    );
  });
});

describe('a stored executor node as an action step', () => {
  it('picks the action whose fixed inputs the node sends, or the one it was saved as', () => {
    expect(matchAction('erp-update-entity', { entityType: 'Task' })?.id).toBe('update_record');
    expect(matchAction('erp-update-entity', { entityType: 'Task' }, 'assign_task')?.id).toBe(
      'assign_task',
    );
    expect(matchAction('erp-update-entity', { entityType: 'Invoice' }, 'assign_task')?.id).toBe(
      'update_record',
    );
    expect(matchAction('unknown-type', {})).toBeUndefined();
  });

  it('reads back the fields the action has, skipping empty ones', () => {
    expect(
      actionParamsFromInputs(action('send_email'), { to: 'a@b.co', cc: null, extra: 1 }),
    ).toEqual({ to: 'a@b.co' });
  });
});
