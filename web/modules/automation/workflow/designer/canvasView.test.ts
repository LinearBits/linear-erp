import { describe, expect, it } from 'vitest';
import { createWorkflowNode } from '../lib/graph';
import type { WorkflowEdge, WorkflowNode } from '../lib/types';
import { displayEdgesOf, exitChoicesOf } from './canvasView';

const at = { x: 0, y: 0 };

function step(
  id: string,
  kind: WorkflowNode['type'] & string,
  data: Partial<WorkflowNode['data']> = {},
): WorkflowNode {
  return { ...createWorkflowNode(kind, at, data), id };
}

const edge = (
  id: string,
  source: string,
  target: string,
  port: string | null = null,
  label?: string,
): WorkflowEdge => ({
  id,
  source,
  target,
  type: 'workflow',
  sourceHandle: port,
  targetHandle: null,
  ...(label ? { label } : {}),
});

const trigger = step('t', 'trigger');
const check = step('c', 'condition');
const send = step('a', 'action', { onError: 'errorPath' });
const other = step('b', 'action');

describe('drawing the wires', () => {
  it('labels and colors a wire by the exit it leaves, and points it at its target', () => {
    const [plain, yes, no] = displayEdgesOf(
      [trigger, check, send, other],
      [edge('e1', 't', 'c'), edge('e2', 'c', 'a', 'true'), edge('e3', 'c', 'b', 'false')],
    );
    expect(plain?.label).toBeUndefined();
    expect(plain).toMatchObject({
      style: { stroke: 'var(--text-3)' },
      markerEnd: { color: 'var(--text-3)' },
    });
    expect(yes).toMatchObject({ label: 'Yes', data: { arrow: 'end', stroke: 'var(--good)' } });
    expect(no).toMatchObject({ label: 'No', data: { stroke: 'var(--bad)' } });
  });

  it('keeps a label the wire already has and dashes the error exit', () => {
    const [named, failing] = displayEdgesOf(
      [check, send, other],
      [edge('e1', 'c', 'a', 'true', 'Big order'), edge('e2', 'a', 'b', 'onError')],
    );
    expect(named?.label).toBe('Big order');
    expect(failing).toMatchObject({ label: 'If it fails', data: { dash: 'dashed' } });
  });
});

describe('next-step choices of the selected step', () => {
  const nodes = [trigger, check, send, other];

  it('offers nothing without a selection', () => {
    expect(exitChoicesOf(undefined, nodes, [])).toEqual([]);
  });

  it('lists each exit with where it leads and the steps it may lead to instead', () => {
    const choices = exitChoicesOf(check, nodes, [
      edge('e1', 't', 'c'),
      edge('e2', 'c', 'a', 'true'),
    ]);
    expect(choices.map((c) => [c.port?.id ?? null, c.target])).toEqual([
      ['true', 'a'],
      ['false', ''],
    ]);
    expect(choices[0]?.options.map((o) => o.id)).toEqual(['a', 'b']);
  });

  it('puts the plain exit first, then the error exit', () => {
    const choices = exitChoicesOf(send, nodes, []);
    expect(choices.map((c) => c.port?.id ?? null)).toEqual([null, 'onError']);
    expect(choices[0]?.options.map((o) => o.title)).toEqual(['Condition', 'Action']);
  });
});
