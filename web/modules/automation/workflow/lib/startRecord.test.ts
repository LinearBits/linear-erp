import { describe, expect, it } from 'vitest';
import { createWorkflowNode } from './graph';
import { looksUpRecord, STARTED_FOR, withRecordLookup } from './startRecord';
import type { WorkflowEdge } from './types';

const start = createWorkflowNode('trigger', { x: 0, y: 40 }, { event: 'manual' });
const mail = createWorkflowNode('action', { x: 320, y: 40 }, { actionType: 'send_email' });
const wire: WorkflowEdge = { id: 'e1', source: start.id, target: mail.id };

describe('withRecordLookup', () => {
  it('looks up the record between the start and what it led to', () => {
    const next = withRecordLookup([start, mail], [wire], 'SalesOrder', () => 'e2');
    const step = next.nodes.find((node) => node.id === next.added);
    expect(step?.data).toMatchObject({
      title: 'Look up the sales order',
      actionType: 'find_record',
      params: { entityType: 'SalesOrder', entityId: STARTED_FOR },
    });
    expect(next.edges.map(({ source, target }) => [source, target])).toEqual([
      [next.added, mail.id],
      [start.id, next.added],
    ]);
    expect(next.nodes.find((node) => node.id === mail.id)?.position.x).toBeGreaterThan(
      step?.position.x ?? 0,
    );
  });

  it('makes room only to the right of the start, and leaves notes where they are', () => {
    const at = (x: number, type: 'action' | 'note') => createWorkflowNode(type, { x, y: 0 });
    const [left, note, right] = [at(-200, 'action'), at(400, 'note'), at(400, 'action')];
    const next = withRecordLookup([left, start, note, right], [], 'Customer', () => 'e');
    const xOf = ({ id }: { id: string }) => next.nodes.find((node) => node.id === id)?.position.x;
    expect([left, start, note, right].map(xOf)).toEqual([-200, 0, 400, 700]);
  });

  it('knows when a step looks it up already', () => {
    expect(looksUpRecord([start, mail])).toBe(false);
    const search = (params: Record<string, unknown>, actionType = 'find_record') =>
      createWorkflowNode('action', { x: 0, y: 0 }, { actionType, params });
    expect(looksUpRecord([search({ entityId: '{{entity.customer_id}}' })])).toBe(false);
    expect(looksUpRecord([search({ entityId: STARTED_FOR }, 'update_record')])).toBe(false);
    expect(looksUpRecord(withRecordLookup([start], [], 'Customer', () => 'e').nodes)).toBe(true);
  });
});
