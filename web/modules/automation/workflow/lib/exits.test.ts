import { describe, expect, it } from 'vitest';
import { createWorkflowNode } from './graph';
import { exitChoices, exitTarget, pointExit } from './graphConnections';
import type { WorkflowEdge, WorkflowNode } from './types';

const at = { x: 0, y: 0 };

function step(id: string, kind: WorkflowNode['type'] & string): WorkflowNode {
  return { ...createWorkflowNode(kind, at), id };
}

const trigger = step('t', 'trigger');
const check = step('c', 'condition');
const a = step('a', 'action');
const b = step('b', 'action');
const end = step('o', 'output');
const note = step('n', 'note');
const nodes = [trigger, check, a, b, end, note];

const edge = (
  id: string,
  source: string,
  target: string,
  port: string | null = null,
): WorkflowEdge => ({
  id,
  source,
  target,
  type: 'workflow',
  sourceHandle: port,
  targetHandle: null,
});

describe('choosing the next step of an exit', () => {
  const edges = [edge('e1', 't', 'c'), edge('e2', 'c', 'a', 'true')];

  it('reads where the plain exit and a named exit lead', () => {
    expect(exitTarget(edges, 't', null)).toBe('c');
    expect(exitTarget(edges, 'c', 'true')).toBe('a');
    expect(exitTarget(edges, 'c', 'false')).toBeUndefined();
  });

  it('offers the steps a connection may reach: no trigger, no note, no loop, not itself', () => {
    expect(exitChoices(nodes, edges, 'c', 'false').map((n) => n.id)).toEqual(['a', 'b', 'o']);
    expect(exitChoices(nodes, edges, 'a', null).map((n) => n.id)).toEqual(['b', 'o']);
    expect(exitChoices(nodes, edges, 't', null).map((n) => n.id)).toEqual(['c', 'a', 'b', 'o']);
  });

  it('replaces the edge of an exit, keeping its executor ports', () => {
    const withPorts = [{ ...edge('e1', 't', 'c'), data: { sourceOutput: 'out' } }, edges[1]!];
    const result = pointExit(nodes, withPorts, { source: 't', port: null, target: 'a' }, 'new');
    expect(result.rejection).toBeNull();
    expect(result.edges.map((e) => [e.id, e.source, e.target])).toEqual([
      ['e2', 'c', 'a'],
      ['new', 't', 'a'],
    ]);
    expect(result.edges[1]?.data).toEqual({ sourceOutput: 'out' });
  });

  it('connects a named exit, clears an exit, and keeps an unchanged one', () => {
    const added = pointExit(nodes, edges, { source: 'c', port: 'false', target: 'b' }, 'x');
    expect(added.edges.at(-1)).toMatchObject({
      id: 'x',
      source: 'c',
      sourceHandle: 'false',
      target: 'b',
    });
    const cleared = pointExit(nodes, edges, { source: 'c', port: 'true', target: null }, 'y');
    expect(cleared.edges.map((e) => e.id)).toEqual(['e1']);
    const same = pointExit(nodes, edges, { source: 't', port: null, target: 'c' }, 'z');
    expect(same.edges.map((e) => e.id)).toEqual(['e1', 'e2']);
  });

  it('refuses a loop and leaves the edges alone', () => {
    const result = pointExit(nodes, edges, { source: 'a', port: null, target: 'c' }, 'loop');
    expect(result.rejection).toBe('That connection would make a loop');
    expect(result.edges).toEqual(edges);
  });
});
