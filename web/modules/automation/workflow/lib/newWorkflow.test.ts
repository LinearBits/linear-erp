import { describe, expect, it } from 'vitest';
import { newStart, newWorkflow, startProblem } from './newWorkflow';

describe('a new workflow', () => {
  it('opens on what was chosen before, and names a record only where the event does not', () => {
    expect(newStart('', '')).toEqual({ event: 'entity.created' });
    expect(newStart('entity.voided', 'Invoice')).toEqual({
      event: 'entity.voided',
      entityType: 'Invoice',
    });
    expect(newStart('invoice.paid', 'Invoice')).toEqual({ event: 'invoice.paid' });
  });

  it('starts as chosen', () => {
    const { graph, tags } = newWorkflow({ event: 'entity.created', entityType: 'SalesOrder' }, '');
    expect(graph.nodes.map((node) => node.type)).toEqual(['receive-erp-event']);
    expect(JSON.stringify(graph.nodes[0])).toContain('SalesOrder');
    expect(tags).toEqual([]);
  });

  it('looks up the record people start it for, and is linked to that kind of record', () => {
    const { graph, tags } = newWorkflow({ event: 'manual' }, 'Customer');
    expect(graph.nodes.map((node) => node.type)).toEqual([
      'receive-scheduled-trigger',
      'erp-find-entity',
    ]);
    expect(graph.edges).toHaveLength(1);
    expect(tags).toEqual(['entity:Customer']);
  });

  it('asks what has to happen before it can start on an event', () => {
    expect(startProblem({ event: '' })).toBe('Choose what has to happen for it to start.');
    expect(startProblem({ event: 'invoice.paid' })).toBe('');
    expect(startProblem({ event: 'manual' })).toBe('');
  });
});
