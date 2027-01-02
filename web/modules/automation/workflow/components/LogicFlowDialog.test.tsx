// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { erpRequest } from '@erp-platform/api/client';
import { fetchTableRule } from '../lib/ruleGuide';
import type { RuleBundle } from '../lib/ruleBundle';
import { useLogicStudioReads } from '../pages/useLogicStudioReads';
import LogicFlowDialog from './LogicFlowDialog';

const mocks = vi.hoisted(() => ({
  mayEdit: true,
}));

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
    <div role="application" aria-label="Decision graph">
      {nodes.map((node) => (
        <button tabIndex={0} key={node.id} type="button" onClick={() => onNodeClick?.({}, node)}>
          {node.data.title || node.id}
        </button>
      ))}
      {children}
    </div>
  ),
  Background: () => null,
  Controls: () => null,
  MiniMap: () => null,
  Panel: ({ children }: { readonly children?: ReactNode }) => <div>{children}</div>,
  useReactFlow: () => ({ fitView: vi.fn() }),
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  erpRequest: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
  useErpSession: () => ({ status: 'idle', epoch: 0 }),
  useErpBootstrap: () => ({ data: undefined, error: null, loading: false, reload: vi.fn() }),
}));
vi.mock('../pages/useRuleAccess', () => ({
  useRuleAccess: () => ({
    view: true,
    edit: mocks.mayEdit,
    publish: mocks.mayEdit,
  }),
}));
vi.mock('../lib/ruleGuide', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/ruleGuide')>()),
  fetchTableRule: vi.fn(),
}));
vi.mock('../lib/workflowApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/workflowApi')>()),
  tenantPath: (p: string) => `/api/v1/workflow/tenants/t1${p}`,
}));
vi.mock('../pages/useLogicStudioReads', () => ({
  useLogicStudioReads: vi.fn(),
}));
vi.mock('../pages/useLogicStudioActions', () => ({
  useLogicStudioActions: () => ({
    busy: false,
    running: false,
    save: vi.fn(),
    check: vi.fn(),
    execute: vi.fn(),
    publish: vi.fn(),
    submit: vi.fn(),
    rollback: vi.fn(),
  }),
}));
vi.mock('../decision-table/useRuleRoles', () => ({
  useRuleRoles: () => ({ roles: [], loading: false, error: null }),
}));
vi.mock('../pages/LogicStudioTabs', () => ({
  RevisionsTab: ({ ruleKey }: { readonly ruleKey?: string }) => (
    <div data-testid="revisions-tab">{ruleKey}</div>
  ),
}));
vi.mock('../pages/LogicExecutionsTab', () => ({
  ExecutionsTab: ({
    onViewFlow,
  }: {
    readonly onViewFlow?: (run: {
      id: string;
      output: unknown;
      trace: unknown;
      durationMs: number;
    }) => void;
  }) => (
    <button
      tabIndex={0}
      type="button"
      onClick={() =>
        onViewFlow?.({
          id: 'exec-from-history',
          output: { approved: false },
          trace: [
            {
              nodeId: 't1',
              name: 'PO rules',
              type: 'decisionTableNode',
              order: 0,
              input: { total: 1500 },
              output: { approved: false },
              matchedRules: ['r1'],
            },
          ],
          durationMs: 14,
        })
      }
    >
      Jump history run
    </button>
  ),
}));

const TABLE_DOC = {
  contentType: 'application/vnd.gorules.decision',
  nodes: [
    { id: 'req', name: 'Request', type: 'inputNode', position: { x: 0, y: 0 } },
    {
      id: 't1',
      name: 'PO rules',
      type: 'decisionTableNode',
      position: { x: 260, y: 0 },
      content: {
        hitPolicy: 'first',
        inputs: [{ id: 'i1', field: 'total', name: 'Total' }],
        outputs: [{ id: 'o1', field: 'approved', name: 'Approved' }],
        rules: [{ _id: 'r1', i1: '> 1000', o1: 'false' }],
      },
    },
    { id: 'res', name: 'Response', type: 'outputNode', position: { x: 520, y: 0 } },
  ],
  edges: [
    { id: 'e1', sourceId: 'req', targetId: 't1', type: 'edge' },
    { id: 'e2', sourceId: 't1', targetId: 'res', type: 'edge' },
  ],
};

const BUNDLE: RuleBundle = {
  key: 'purchasing.po_policy',
  title: 'PO approval policy',
  description: 'Routes high-value purchase orders for approval.',
  source: 'company',
  hook: '',
  sample: { total: 1500 },
  required: [],
  steps: [],
  missingSteps: [],
  nodes: [],
  tables: [
    {
      id: 'tbl-po',
      name: 'PO rules',
      enabled: true,
      content: TABLE_DOC,
      updatedAt: '',
    },
  ],
  pendingRevisionId: null,
} as unknown as RuleBundle;

const EMPTY_READ = {
  data: undefined,
  error: null,
  errorStatus: null,
  lastError: null,
  lastErrorStatus: null,
  previous: undefined,
  loading: false,
  reload: vi.fn(),
  updatedAt: null,
};

const EMPTY_WORDS = {
  reads: [],
  answers: [],
  loose: false,
  hook: false,
  about: '',
  statusField: '',
  readByPath: new Map(),
  answerByPath: new Map(),
};

beforeEach(() => {
  mocks.mayEdit = true;
  vi.mocked(useLogicStudioReads).mockReturnValue({
    bundle: { ...EMPTY_READ, data: BUNDLE, updatedAt: Date.now() },
    guide: EMPTY_READ,
    gate: EMPTY_READ,
    revisions: { ...EMPTY_READ, data: [], updatedAt: Date.now() },
    executions: { ...EMPTY_READ, data: [], updatedAt: Date.now() },
    words: EMPTY_WORDS,
    ruleWords: EMPTY_WORDS,
    running: undefined,
    hook: undefined,
  } as unknown as ReturnType<typeof useLogicStudioReads>);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('LogicFlowDialog', () => {
  it('resolves table IDs to their rule, fetches execution trace lazily, and switches tabs', async () => {
    vi.mocked(fetchTableRule).mockResolvedValue('purchasing.po_policy');
    vi.mocked(erpRequest).mockResolvedValue({
      success: true,
      data: {
        output: { approved: false },
        durationMs: 22,
        trace: [
          {
            nodeId: 't1',
            name: 'PO rules',
            type: 'decisionTableNode',
            order: 0,
            input: { total: 1500 },
            output: { approved: false },
            matchedRules: ['r1'],
          },
        ],
      },
    });

    render(
      <MemoryRouter>
        <LogicFlowDialog
          stack={[
            {
              kind: 'table',
              id: 'tbl-po',
              executionId: 'exec-42',
            },
          ]}
          onPush={vi.fn()}
          onPop={vi.fn()}
          onJump={vi.fn()}
          onClose={vi.fn()}
        />
      </MemoryRouter>,
    );

    await waitFor(() => expect(fetchTableRule).toHaveBeenCalledWith('tbl-po', expect.anything()));
    await waitFor(() => expect(screen.getByText(/Path taken · 1 step · 22 ms/)).toBeTruthy());
    expect(screen.getByRole('heading', { name: 'PO approval policy', level: 2 })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Versions' }));
    expect(screen.getByTestId('revisions-tab').textContent).toBe('purchasing.po_policy');

    fireEvent.click(screen.getByRole('button', { name: 'History' }));
    fireEvent.click(screen.getByRole('button', { name: 'Jump history run' }));
    await waitFor(() => expect(screen.getByText(/Path taken · 1 step · 14 ms/)).toBeTruthy());
  });

  it('renders breadcrumb trail with Back and resets state when pushing a second view', async () => {
    const onPop = vi.fn();
    const onJump = vi.fn();
    const stack = [
      { kind: 'workflow' as const, id: 'wf-1', title: 'PO Workflow' },
      { kind: 'rule' as const, id: 'purchasing.po_policy', title: 'PO approval policy' },
    ];
    const { rerender } = render(
      <MemoryRouter>
        <LogicFlowDialog
          stack={stack}
          onPush={vi.fn()}
          onPop={onPop}
          onJump={onJump}
          onClose={vi.fn()}
        />
      </MemoryRouter>,
    );

    expect(screen.getByRole('navigation', { name: 'Logic flow trail' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'PO Workflow' }));
    expect(onJump).toHaveBeenCalledWith(0);
    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(onPop).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'Versions' }));
    expect(screen.getByTestId('revisions-tab')).toBeTruthy();

    rerender(
      <MemoryRouter>
        <LogicFlowDialog
          stack={[
            ...stack,
            {
              kind: 'rule',
              id: 'purchasing.po_policy',
              content: TABLE_DOC,
              contentLabel: 'Version 2',
              compareContent: TABLE_DOC,
              compareLabel: 'Version 1',
            },
          ]}
          onPush={vi.fn()}
          onPop={onPop}
          onJump={onJump}
          onClose={vi.fn()}
        />
      </MemoryRouter>,
    );

    // Pushed comparison view of the same rule starts fresh on Flow tab with Version segments.
    await waitFor(() => expect(screen.getByRole('button', { name: 'Version 1' })).toBeTruthy());
    expect(screen.queryByTestId('revisions-tab')).toBeNull();
  });
});
