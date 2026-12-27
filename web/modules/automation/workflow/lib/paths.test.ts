import { describe, expect, it } from 'vitest';
import { connectionsPath, newWorkflowOnPath, runsPath, workflowStepPath } from './paths';

describe('paths of the workflow screens', () => {
  it('narrows the run history to what is asked and leaves the rest out', () => {
    expect(runsPath()).toBe('/erp/workflow/executions');
    expect(runsPath({ record: 'SalesOrder', id: 'so 1', workflow: '' })).toBe(
      '/erp/workflow/executions?record=SalesOrder&id=so+1',
    );
    expect(runsPath({ workflow: 'w1', status: 'error' })).toBe(
      '/erp/workflow/executions?workflow=w1&status=error',
    );
  });

  it('opens the designer on a step', () => {
    expect(workflowStepPath('w1', 'node 2')).toBe('/erp/workflow/canvas/w1?step=node+2');
  });

  it('starts a new workflow with its record and event chosen', () => {
    expect(newWorkflowOnPath('SalesOrder', 'entity.created')).toBe(
      '/erp/workflow?new=SalesOrder&on=entity.created',
    );
    expect(newWorkflowOnPath('', 'pos.session.opened')).toBe(
      '/erp/workflow?new=1&on=pos.session.opened',
    );
  });

  it('opens the connections on one kind of record', () => {
    expect(connectionsPath()).toBe('/erp/workflow/connections');
    expect(connectionsPath('SalesOrder')).toBe('/erp/workflow/connections?record=SalesOrder');
  });
});
