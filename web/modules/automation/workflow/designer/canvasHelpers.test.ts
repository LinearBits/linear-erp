import { describe, expect, it } from 'vitest';
import { parseRun } from '../lib/runs';
import type { WorkflowEdge, WorkflowNode } from '../lib/types';
import {
  canvasHintBody,
  freeSpot,
  issueCount,
  nextEdgeId,
  removalMessage,
  replacedByAction,
  savedViewport,
  saveState,
} from './canvasHelpers';
import { buildStepFlags } from './stepFlags';

describe('savedViewport', () => {
  it('reads a usable stored viewport only', () => {
    expect(savedViewport({ viewport: { x: 10, y: -4, zoom: 0.8 } })).toEqual({
      x: 10,
      y: -4,
      zoom: 0.8,
    });
    expect(savedViewport({ viewport: { x: 10, y: -4, zoom: 0 } })).toBeUndefined();
    expect(savedViewport({ viewport: { x: '10', y: 0, zoom: 1 } })).toBeUndefined();
    expect(savedViewport(undefined)).toBeUndefined();
  });
});

describe('replacedByAction', () => {
  it('keeps the place, the name and the connections, without exits an action does not have', () => {
    const nodes: WorkflowNode[] = [
      { id: 'start', type: 'trigger', position: { x: 0, y: 0 }, data: { title: 'Start' } },
      {
        id: 'odd',
        type: 'logic',
        position: { x: 300, y: 40 },
        data: { title: 'Round the total', backendType: 'math-round' },
      },
      { id: 'end', type: 'output', position: { x: 600, y: 0 }, data: { title: 'End' } },
    ];
    const edges: WorkflowEdge[] = [
      { id: 'in', source: 'start', target: 'odd' },
      { id: 'out', source: 'odd', target: 'end', data: { sourceOutput: 'rounded' } },
      { id: 'too-big', source: 'odd', target: 'end', sourceHandle: 'overflow' },
    ];
    const next = replacedByAction(nodes, edges, 'odd');
    expect(next.nodes[1]).toMatchObject({
      id: 'odd',
      type: 'action',
      position: { x: 300, y: 40 },
      data: { title: 'Round the total', actionType: 'notify' },
    });
    expect(next.nodes[1]?.data.backendType).toBeUndefined();
    expect(next.edges.map(({ id }) => id)).toEqual(['in', 'out']);
    // What the old step answered under a name is not what an action answers.
    expect(next.edges[1]?.data?.sourceOutput).toBeUndefined();
  });
});

describe('removalMessage', () => {
  it('names steps first, then notes, then connections', () => {
    expect(removalMessage({ steps: 1, notes: 2, links: 3 })).toBe('Step deleted.');
    expect(removalMessage({ steps: 3, notes: 0, links: 0 })).toBe('3 steps deleted.');
    expect(removalMessage({ steps: 0, notes: 1, links: 2 })).toBe('Note deleted.');
    expect(removalMessage({ steps: 0, notes: 0, links: 1 })).toBe('Connection deleted.');
    expect(removalMessage({ steps: 0, notes: 0, links: 4 })).toBe('4 connections deleted.');
  });
});

describe('saveState', () => {
  it('puts view only first, then a conflicting save, then unsaved changes', () => {
    const state = (patch: object) =>
      saveState({ editable: true, conflict: false, dirty: false, unpublished: false, ...patch });
    expect(state({ editable: false, conflict: true, dirty: true })).toBe('view-only');
    expect(state({ conflict: true, unpublished: true })).toBe('conflict');
    expect(state({ dirty: true, unpublished: true })).toBe('dirty');
    expect(state({ unpublished: true })).toBe('unpublished');
    expect(state({})).toBe('saved');
  });
});

describe('canvasHintBody', () => {
  it('points at the palette only while it is on screen', () => {
    expect(canvasHintBody(true, 'palette')).toMatch(/^Click a step in the palette/);
    expect(canvasHintBody(true, 'button')).toMatch(/^Add step puts/);
    expect(canvasHintBody(true, 'button')).not.toMatch(/palette/);
    expect(canvasHintBody(false, 'palette')).toMatch(/from the palette/);
    expect(canvasHintBody(false, 'button')).not.toMatch(/palette/);
    expect(canvasHintBody(false, 'button')).toMatch(/^The start says when/);
  });
});

describe('issueCount', () => {
  it('reads one issue in words and more as a figure', () => {
    expect(issueCount(1)).toBe('One issue needs');
    expect(issueCount(3)).toBe('3 issues need');
  });
});

describe('nextEdgeId', () => {
  it('never repeats', () => {
    expect(nextEdgeId()).not.toBe(nextEdgeId());
  });
});

describe('buildStepFlags', () => {
  const issues = [
    { nodeId: 'a', severity: 'error', message: 'Pick an action' },
    { nodeId: 'a', severity: 'warning', message: 'Second issue for a' },
    { nodeId: 'b', severity: 'warning', message: 'No next step' },
    { severity: 'error', message: 'Workflow-wide' },
  ];

  it('keeps the first server issue per step', () => {
    const flags = buildStepFlags(issues, undefined, null);
    expect(flags.get('a')).toEqual({ message: 'Pick an action', severity: 'error' });
    expect(flags.get('b')?.severity).toBe('warning');
    expect(flags.size).toBe(2);
  });

  it('lets the test run, then a save problem, override the issues', () => {
    const run = parseRun({
      id: 'r1',
      status: 'error',
      error: 'timeout',
      nodeExecutions: [
        { nodeId: 'a', status: 'completed' },
        { nodeId: 'b', status: 'error' },
        { nodeId: 'c', status: 'executing' },
      ],
    });
    const flags = buildStepFlags(issues, run ?? undefined, { nodeId: 'c', message: 'Fix me' });
    expect(flags.get('a')).toMatchObject({ severity: 'ok', runStatus: 'completed' });
    expect(flags.get('b')).toEqual({
      message: 'Failed in the test run: timeout',
      severity: 'error',
      runStatus: 'failed',
    });
    expect(flags.get('c')).toEqual({ message: 'Fix me', severity: 'error' });
  });
});

describe('freeSpot', () => {
  const size = { width: 240, height: 96 };

  it('keeps the spot when nothing is there', () => {
    expect(freeSpot({ x: 0, y: 0 }, size, [])).toEqual({ x: 0, y: 0 });
  });

  it('moves a new step below the steps it would cover', () => {
    const trigger = { x: 10, y: 20, width: 240, height: 80 };
    const step = { x: 0, y: 132, width: 240, height: 96 };
    expect(freeSpot({ x: 0, y: 0 }, size, [trigger, step])).toEqual({ x: 0, y: 260 });
  });
});
