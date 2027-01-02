// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import type { AutomationCatalog } from '../lib/automationCatalog';

const state = vi.hoisted(() => ({
  catalog: {
    data: null as AutomationCatalog | null,
    error: null as string | null,
    loading: false,
  },
  deps: {
    data: null as {
      workflows: {
        workflowId: string;
        name: string;
        enabled: boolean;
        draftStatus: string;
        inPublished: boolean;
        inDraft: boolean;
        nodeIds: string[];
        matchedAs: string;
        matchedValue: string;
      }[];
      entities: string[];
      module: string;
    } | null,
    error: null as string | null,
  },
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    if (key === null) return { data: undefined, error: null, loading: false };
    if (key.startsWith('workflow:dependencies:')) return state.deps;
    return state.catalog;
  },
  invalidateErpResources: vi.fn(),
}));

import { ErpRegistryContext } from '@erp/components/registryContext';
import { WhereUsedPanel } from '@erp/components/WhereUsedPanel';
import { EdgeFunctionPicker } from './EdgeFunctionPicker';
import { EntityTypePicker } from './EntityTypePicker';
import { LifecycleActionPicker } from './LifecycleActionPicker';

const MODULES = [
  { id: 'payroll', title: 'Payroll', backendModules: ['payroll', 'hr'] },
  { id: 'hr', title: 'People' },
] as unknown as readonly PlatformModule[];

const SAMPLE_CATALOG: AutomationCatalog = {
  stepTypes: {},
  entities: [
    {
      type: 'PurchaseOrder',
      module: 'purchasing',
      moduleEnabled: true,
      readable: true,
      creatable: true,
      updatable: true,
      deletable: false,
    },
    {
      type: 'LeaveRequest',
      module: 'hr',
      moduleEnabled: false,
      readable: true,
      creatable: false,
      updatable: false,
      deletable: false,
    },
  ],
  actions: [
    {
      entityType: 'PurchaseOrder',
      action: 'approve',
      function: 'approvePurchaseOrder',
      reason: 'optional',
      module: 'purchasing',
      moduleEnabled: true,
    },
    {
      entityType: 'PurchaseOrder',
      action: 'reject',
      function: 'approvePurchaseOrder',
      reason: 'required',
      module: 'purchasing',
      moduleEnabled: true,
    },
  ],
  triggers: [],
  rules: [],
  decisionTables: [],
  edgeFunctions: [
    {
      id: 'ef-1',
      name: 'score_order',
      description: 'Scores incoming orders',
      active: true,
      scriptSha256: '0123456789abcdef',
      updatedAt: '2026-12-22T00:00:00Z',
    },
    {
      id: 'ef-2',
      name: 'draft_hook',
      description: 'Unpublished draft',
      active: false,
      scriptSha256: 'fedcba9876543210',
      updatedAt: '2026-12-22T00:00:00Z',
    },
  ],
  modules: { purchasing: true, hr: false, edge_functions: true },
  generatedAt: '2026-12-22T00:00:00Z',
};

afterEach(() => {
  cleanup();
  state.catalog = { data: null, error: null, loading: false };
  state.deps = { data: null, error: null };
});

describe('dynamic automation pickers & WhereUsedPanel', () => {
  it('lists the edge functions and warns about one that is not published', () => {
    state.catalog = { data: SAMPLE_CATALOG, error: null, loading: false };
    const onValue = vi.fn();
    render(
      <MemoryRouter>
        <EdgeFunctionPicker label="Edge function" required value="draft_hook" onValue={onValue} />
      </MemoryRouter>,
    );
    expect(screen.getByText(/It is not published yet/)).toBeTruthy();
    expect(screen.queryByText(/sha256|outputs/)).toBeNull();
    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'score_order' } });
    expect(onValue).toHaveBeenCalledWith('score_order');
  });

  it('filters entities by capability and flags disabled modules', () => {
    state.catalog = { data: SAMPLE_CATALOG, error: null, loading: false };
    render(
      <ErpRegistryContext.Provider
        value={{ modules: MODULES, enabledModules: undefined, can: () => true }}
      >
        <EntityTypePicker
          label="Record type"
          required
          value="LeaveRequest"
          capability="any"
          onValue={vi.fn()}
        />
      </ErpRegistryContext.Provider>,
    );
    expect(
      screen.getByText(
        'The People app is turned off for this workspace. Turn it on before you publish.',
      ),
    ).toBeTruthy();
  });

  it('cascades lifecycle actions and says when a reason is needed', () => {
    state.catalog = { data: SAMPLE_CATALOG, error: null, loading: false };
    const onValue = vi.fn();
    render(
      <LifecycleActionPicker
        label="Action"
        required
        entityType="PurchaseOrder"
        value="reject"
        onValue={onValue}
      />,
    );
    expect(screen.queryByText(/approvePurchaseOrder/)).toBeNull();
    expect(screen.getByText(/needs a reason/i)).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'approve' } });
    expect(onValue).toHaveBeenCalledWith('approve');
  });

  it('renders referencing workflows and module hooks in WhereUsedPanel', () => {
    state.deps = {
      data: {
        module: 'sales',
        entities: ['Customer', 'SalesOrder'],
        workflows: [
          {
            workflowId: 'wf-live',
            name: 'VIP Checkout Router',
            enabled: true,
            draftStatus: 'published',
            inPublished: true,
            inDraft: true,
            nodeIds: ['n1'],
            matchedAs: 'rule',
            matchedValue: 'sales.credit_check',
          },
        ],
      },
      error: null,
    };
    render(
      <MemoryRouter>
        <WhereUsedPanel kind="rule" id="sales.credit_check" />
      </MemoryRouter>,
    );
    expect(screen.getByText('VIP Checkout Router')).toBeTruthy();
    expect(screen.getByText('Live')).toBeTruthy();
    expect(screen.getByText('customers, sales orders')).toBeTruthy();
  });
});
