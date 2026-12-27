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

describe('the step that asks a business rule', () => {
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

const tableAction = getAction('decision_table');

describe('the step that asks a decision table', () => {
  it('lives in the Rules group beside the business rule', () => {
    expect(tableAction?.group).toBe('Rules');
    expect(tableAction?.backendType).toBe('decision-table');
  });

  it('sends exactly the inputs the decision-table node reads', () => {
    const node = registry.find((candidate) => candidate.type === tableAction?.backendType);
    expect(node).toBeDefined();
    const byName = (list: readonly (readonly [string, boolean, string])[]) =>
      [...list].sort(([a], [b]) => a.localeCompare(b));
    expect(
      byName(tableAction?.fields.map((f) => [f.name, f.required === true, f.inputType]) ?? []),
    ).toEqual(byName(node?.inputs.map((input) => [input.name, input.required, input.type]) ?? []));
  });

  it('opens a stored decision-table step as this action and encodes tableId + input', () => {
    if (!tableAction) throw new Error('missing decision_table action');
    expect(matchAction('decision-table', { tableId: 'dt-1', input: {} })?.id).toBe(
      'decision_table',
    );
    expect(actionInputs(tableAction, { tableId: 'dt-1', input: '{"weight_kg":4}' })).toEqual([
      { name: 'tableId', value: 'dt-1', type: 'string' },
      { name: 'input', value: { weight_kg: 4 }, type: 'json' },
    ]);
  });

  // The step refuses to run without the input; an empty one decides on the record of the run.
  it('sends an empty input when no facts were listed', () => {
    if (!tableAction) throw new Error('missing decision_table action');
    expect(actionInputs(tableAction, { tableId: 'dt-1', input: '' })).toContainEqual({
      name: 'input',
      value: {},
      type: 'json',
    });
  });
});
