import { describe, expect, it } from 'vitest';
import { actionInputs, actionParamsFromInputs, matchAction } from './actionInputs';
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

  it('refuses JSON the executor would misread', () => {
    const create = action('create_record');
    expect(() => actionInputs(create, { entityType: 'Invoice', data: '{oops' })).toThrow(
      WorkflowGraphError,
    );
    expect(() => actionInputs(create, { entityType: 'Invoice', data: '[1]' })).toThrow(
      'Field values must be a JSON object',
    );
    expect(() => actionInputs(action('find_record'), { limit: 'many' })).toThrow(
      'Limit must be a number',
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
