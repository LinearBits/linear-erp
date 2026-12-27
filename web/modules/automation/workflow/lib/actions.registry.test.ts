import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { getAction, WORKFLOW_ACTIONS } from './actions';

interface BackendInput {
  readonly name: string;
  readonly type: string;
  readonly required: boolean;
}
interface BackendNode {
  readonly type: string;
  readonly inputs: readonly BackendInput[];
  readonly outputs: readonly { readonly name: string }[];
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

describe('the actions and the steps of the server', () => {
  it.each(WORKFLOW_ACTIONS)('$label fills in what its step reads, and all it needs', (action) => {
    const node = registry.find(({ type }) => type === action.backendType);
    expect(node, `${action.backendType} is a step of the server`).toBeDefined();
    const inputs = new Set(node?.inputs.map(({ name }) => name));
    const sent = [
      ...action.fields.map(({ name }) => name),
      ...Object.keys(action.fixedInputs ?? {}),
    ];
    expect(sent.filter((name) => !inputs.has(name))).toEqual([]);
    const needed = node?.inputs.filter(({ required }) => required).map(({ name }) => name) ?? [];
    expect(needed.filter((name) => !sent.includes(name))).toEqual([]);
    const exits = new Set(node?.outputs.map(({ name }) => name));
    expect((action.ports ?? []).filter(({ id }) => !exits.has(id))).toEqual([]);
  });

  it('asks who may decide later once somebody says after how long', () => {
    const approval = getAction('request_approval')?.fields ?? [];
    const later = approval.find(({ name }) => name === 'escalateToRole');
    expect(later?.required).toBe(true);
    expect(later?.appliesWhen?.field).toBe('escalateAfterHours');
  });

  it('offers the priorities a task has', () => {
    const priority = getAction('create_task')?.fields.find(({ name }) => name === 'priority');
    expect(priority?.options?.map(({ value }) => value)).toEqual([
      'low',
      'medium',
      'high',
      'urgent',
    ]);
    expect(priority?.default).toBe('medium');
  });
});
