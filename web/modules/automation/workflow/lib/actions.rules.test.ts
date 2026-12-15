import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { actionInputs, matchAction } from './actionInputs';
import { ACTION_GROUPS, getAction } from './actions';

interface BackendNode {
  readonly type: string;
  readonly inputs: readonly {
    readonly name: string;
    readonly type: string;
    readonly required: boolean;
  }[];
}

const registry = JSON.parse(
  readFileSync(
    resolve(
      __dirname,
      '../../../../../backend/internal/modules/workflow/nodes/nodereg/testdata/backend-node-registry.json',
    ),
    'utf8',
  ),
) as readonly BackendNode[];

const action = getAction('business_rule');

describe('Run business rule action', () => {
  it('is its own group, before the AI actions', () => {
    expect(action?.group).toBe('Rules');
    expect(ACTION_GROUPS.indexOf('Rules')).toBeLessThan(ACTION_GROUPS.indexOf('AI'));
  });

  it('sends exactly the inputs the business-rule node reads', () => {
    const node = registry.find((candidate) => candidate.type === action?.backendType);
    expect(node).toBeDefined();
    expect(action?.fields.map((f) => [f.name, f.required === true, f.inputType])).toEqual(
      node?.inputs.map((input) => [input.name, input.required, input.type]),
    );
  });

  it('leaves the facts out when empty, so the rule decides on the record that started the run', () => {
    if (!action) throw new Error('missing action');
    expect(actionInputs(action, { ruleKey: 'sales.credit_check', input: ' ' })).toEqual([
      { name: 'ruleKey', value: 'sales.credit_check', type: 'string' },
    ]);
    expect(
      actionInputs(action, {
        ruleKey: 'sales.credit_check',
        input: '{"amount":"{{entity.total}}"}',
      }),
    ).toContainEqual({ name: 'input', value: { amount: '{{entity.total}}' }, type: 'json' });
  });

  it('opens a stored business-rule step as this action', () => {
    expect(matchAction('business-rule', { ruleKey: 'sales.credit_check' })?.id).toBe(
      'business_rule',
    );
  });
});
