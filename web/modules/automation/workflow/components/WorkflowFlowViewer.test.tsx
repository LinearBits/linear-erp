// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { getRun } from '../lib/runs';
import { getWorkflow } from '../lib/workflowApi';
import { WorkflowFlowViewer } from './WorkflowFlowViewer';

vi.mock('@xyflow/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@xyflow/react')>()),
  ReactFlow: ({
    nodes,
    onNodeClick,
    children,
  }: {
    readonly nodes: readonly { id: string; data: { title?: string } }[];
    readonly onNodeClick?: (event: unknown, node: { id: string }) => void;
    readonly children?: ReactNode;
  }) => (
    <div role="application" aria-label="Picture of the workflow">
      {nodes.map((node) => (
        <button tabIndex={0} key={node.id} type="button" onClick={() => onNodeClick?.({}, node)}>
          {node.data.title || node.id}
        </button>
      ))}
      {children}
    </div>
  ),
  Controls: () => null,
  MiniMap: () => null,
}));
vi.mock('@erp/components/workflowCanvas/canvasDotGrid', () => ({
  CanvasDotBackground: () => null,
}));
vi.mock('../lib/runs', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/runs')>()),
  getRun: vi.fn(),
  listRuns: vi.fn(),
}));
vi.mock('../lib/workflowApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/workflowApi')>()),
  getWorkflow: vi.fn(),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('WorkflowFlowViewer', () => {
  it('renders a run snapshot and drills into a business rule step with its execution trace', async () => {
    vi.mocked(getRun).mockResolvedValue({
      id: 'run-1',
      workflowId: 'wf-1',
      workflowName: 'PO Policy Check',
      status: 'completed',
      error: '',
      mode: 'event',
      retryOf: '',
      startedAt: '2027-01-01T10:00:00Z',
      endedAt: '2027-01-01T10:00:01Z',
      createdAt: '2027-01-01T10:00:00Z',
      entityType: 'PurchaseOrder',
      entityId: 'po-1',
      entityName: 'PO-1001',
      trigger: 'purchase_order.created',
      startedBy: '',
      parameters: null,
      dataHidden: '',
      definition: [
        {
          id: 'start',
          type: 'receive-erp-event',
          name: 'Order created',
          position: { x: 0, y: 0 },
          inputs: [],
        },
        {
          id: 'rule_step',
          type: 'business-rule',
          name: 'Check PO policy',
          position: { x: 300, y: 0 },
          inputs: [{ name: 'ruleKey', value: 'purchasing.po_policy' }],
          data: { actionType: 'business_rule' },
        },
      ],
      definitionEdges: [{ id: 'e1', source: 'start', target: 'rule_step' }],
      steps: [
        {
          nodeId: 'start',
          status: 'completed',
          error: '',
          errorCode: '',
          errorParams: {},
          skipReason: '',
          attempt: 1,
          inputs: null,
          outputs: null,
          startedAt: '2027-01-01T10:00:00Z',
          endedAt: '2027-01-01T10:00:00Z',
          durationMs: 10,
          itemCount: 0,
          warnings: [],
          reusedFrom: '',
        },
        {
          nodeId: 'rule_step',
          status: 'completed',
          error: '',
          errorCode: '',
          errorParams: {},
          skipReason: '',
          attempt: 1,
          inputs: { total: 5000 },
          outputs: {
            output: { approved: false },
            trace: {
              ruleKey: 'purchasing.po_policy',
              duration: '2 ms',
              steps: [
                {
                  nodeId: 'table',
                  name: 'PO rules',
                  type: 'decisionTableNode',
                  order: 0,
                  matchedRules: ['r1'],
                  branches: [],
                  changed: [],
                },
              ],
            },
          },
          startedAt: '2027-01-01T10:00:00Z',
          endedAt: '2027-01-01T10:00:01Z',
          durationMs: 12,
          itemCount: 0,
          warnings: [],
          reusedFrom: '',
        },
      ],
    });
    vi.mocked(getWorkflow).mockResolvedValue({} as never);

    const onPush = vi.fn();
    render(
      <MemoryRouter>
        <WorkflowFlowViewer
          target={{ kind: 'workflow', id: 'wf-1', runId: 'run-1', title: 'PO Policy Check' }}
          onPush={onPush}
        />
      </MemoryRouter>,
    );

    await waitFor(() => expect(screen.getByLabelText('Selected workflow step')).toBeTruthy());
    const inspector = within(screen.getByLabelText('Selected workflow step'));
    fireEvent.click(inspector.getByRole('button', { name: 'View rule flow' }));
    expect(onPush).toHaveBeenCalledWith(
      expect.objectContaining({
        kind: 'rule',
        id: 'purchasing.po_policy',
        duration: '2 ms',
        trace: [expect.objectContaining({ nodeId: 'table', matchedRules: ['r1'] })],
      }),
    );
  });
});
