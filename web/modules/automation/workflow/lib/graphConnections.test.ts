import { describe, expect, it } from 'vitest';
import { createWorkflowNode } from './graph';
import { exitToContinue } from './graphConnections';
import type { WorkflowEdge, WorkflowNode, WorkflowNodeKind } from './types';

const step = (id: string, kind: WorkflowNodeKind, selected = false): WorkflowNode => ({
  ...createWorkflowNode(kind, { x: 0, y: 0 }),
  id,
  selected,
});

const wire = (source: string, target: string, port: string | null = null): WorkflowEdge => ({
  id: `${source}-${port}-${target}`,
  source,
  target,
  type: 'workflow',
  sourceHandle: port,
  targetHandle: null,
});

const continued = (nodes: WorkflowNode[], edges: WorkflowEdge[] = []) => {
  const exit = exitToContinue(nodes, edges);
  return exit && [exit.source.id, exit.port];
};

describe('where a step that is clicked goes on from', () => {
  it('is the selected step, by its first free exit', () => {
    const steps = [step('start', 'trigger'), step('ask', 'condition', true), step('a', 'action')];
    expect(continued(steps, [wire('start', 'ask')])).toEqual(['ask', 'true']);
    expect(continued(steps, [wire('start', 'ask'), wire('ask', 'a', 'true')])).toEqual([
      'ask',
      'false',
    ]);
  });

  it('is the end of the chain when nothing is selected', () => {
    const steps = [step('start', 'trigger'), step('a', 'action'), step('why', 'note')];
    expect(continued([step('start', 'trigger')])).toEqual(['start', null]);
    expect(continued(steps, [wire('start', 'a')])).toEqual(['a', null]);
  });

  it('is nowhere when nothing is free, or the choice is not clear', () => {
    const [start, a, b] = [step('start', 'trigger'), step('a', 'action'), step('b', 'action')];
    expect(continued([start, a])).toBeNull();
    expect(continued([{ ...start, selected: true }, a], [wire('start', 'a')])).toBeNull();
    expect(continued([start, { ...a, selected: true }, { ...b, selected: true }])).toBeNull();
    expect(continued([step('end', 'output', true)])).toBeNull();
    expect(continued([])).toBeNull();
  });

  it('never leads into the exit for a failed step by itself', () => {
    const failing = step('a', 'action', true);
    const steps = [{ ...failing, data: { ...failing.data, onError: 'errorPath' as const } }];
    expect(continued([...steps, step('b', 'action')], [wire('a', 'b')])).toBeNull();
  });
});
