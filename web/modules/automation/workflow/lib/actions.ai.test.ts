import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { ACTION_GROUPS, WORKFLOW_ACTIONS } from './actions';

interface BackendNode {
  readonly type: string;
  readonly inputs: readonly {
    readonly name: string;
    readonly type: string;
    readonly required: boolean;
  }[];
  readonly outputs: readonly { readonly name: string }[];
}

// The node contract the backend commits and keeps in step with its registry.
const registry = JSON.parse(
  readFileSync(
    resolve(
      __dirname,
      '../../../../../backend/internal/modules/workflow/nodes/nodereg/testdata/backend-node-registry.json',
    ),
    'utf8',
  ),
) as readonly BackendNode[];

const aiActions = WORKFLOW_ACTIONS.filter((action) => action.group === 'AI');

describe('AI workflow actions', () => {
  it('offers writing, classifying and extracting, in a group of their own', () => {
    expect(aiActions.map((action) => action.backendType)).toEqual([
      'ai-write-text',
      'ai-classify-text',
      'ai-extract-fields',
    ]);
    expect(ACTION_GROUPS.at(-1)).toBe('AI');
  });

  it.each(aiActions)('$label sends the inputs its backend node reads', (action) => {
    const node = registry.find((candidate) => candidate.type === action.backendType);
    expect(node, `${action.backendType} is in the backend registry`).toBeDefined();
    const inputs = new Map((node?.inputs ?? []).map((input) => [input.name, input]));
    for (const field of action.fields) {
      const input = inputs.get(field.name);
      expect(input, `${action.backendType} reads ${field.name}`).toBeDefined();
      expect(field.required === true).toBe(input?.required === true);
      expect(field.inputType === 'number').toBe(input?.type === 'number');
    }
    // Every input the node requires has a field to fill it.
    const offered = new Set(action.fields.map((field) => field.name));
    for (const input of node?.inputs ?? []) {
      if (input.required) expect(offered.has(input.name)).toBe(true);
    }
  });
});
