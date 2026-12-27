/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction, erpRequest, getEntity, listEntities } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { EntityAutomationsSheet } from './EntityAutomations';
import type { AutomationAccess } from './automationAccess';

const ALL: AutomationAccess = {
  any: true,
  rules: true,
  editRules: true,
  workflows: true,
  createWorkflows: true,
  editWorkflows: true,
  runWorkflows: true,
  chains: true,
  createChains: true,
};
const mocks = vi.hoisted(() => ({ access: {} as AutomationAccess }));
vi.mock('./automationAccess', () => ({ useAutomationAccess: () => mocks.access }));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCompanyId: () => 'c-1',
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  erpRequest: vi.fn(),
  callErpFunction: vi.fn(),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));

const CATALOG = {
  entries: [
    {
      key: 'record.salesorder.create',
      title: 'Big orders',
      source: 'company',
      published: true,
      hook: { when: 'When a sales order is created' },
    },
    {
      key: 'record.salesorder.delete',
      title: 'Keep sent orders',
      source: 'company',
      published: false,
      hook: { when: 'When a sales order is deleted' },
    },
    { key: 'sales.credit_check', title: 'Sales credit check', source: 'platform', published: true },
    {
      key: 'pricing.resolve',
      title: 'Pricing resolution',
      source: 'platform_default',
      published: true,
      example: true,
      switch: { flag: 'pricing_rules', on: true, set: false },
      hook: { when: 'When an item is priced' },
    },
    {
      key: 'promotions.apply',
      title: 'Promotion apply',
      source: 'company_override',
      published: true,
      switch: { flag: 'promotion_rules', on: false, set: true },
    },
  ],
};
const PLACES = {
  records: [
    {
      type: 'SalesOrder',
      title: 'Sales order',
      module: 'sales',
      moments: [
        { key: 'record.salesorder.create', when: 'When a sales order is created' },
        { key: 'record.salesorder.update', when: 'When a sales order is changed' },
        { key: 'record.salesorder.delete', when: 'When a sales order is deleted' },
      ],
    },
  ],
  actions: [
    {
      key: 'action.approveSalesOrder',
      title: 'Approve sales order',
      when: 'Before a sales order is approved',
      record: 'SalesOrder',
    },
    {
      key: 'action.openTill',
      title: 'Open till',
      when: 'Before “Open till”',
      record: 'POSSession',
    },
  ],
};
const WORKFLOWS = {
  documents: [
    {
      id: 'wf-1',
      name: 'Tell the kitchen',
      enabled: true,
      trigger: 'sales_order.created',
      lastRun: { status: 'completed' },
    },
    { id: 'wf-2', name: 'Old reminder', enabled: false, trigger: 'scheduled' },
  ],
};
const RUNS = {
  executions: [
    {
      id: 'run-1',
      workflowName: 'Tell the kitchen',
      status: 'error',
      error: 'The printer did not answer',
      startedAt: '2026-12-20T10:00:00Z',
    },
  ],
};
const DECISIONS = {
  decisions: [
    {
      id: 'd-1',
      logicKey: 'record.salesorder.create',
      title: 'Big orders',
      when: 'When a sales order is created',
      status: 'completed',
      output: { allowed: true, require_role: ['store_manager', 'accountant'] },
      createdAt: '2026-12-20T10:00:00Z',
    },
  ],
};
const CHAIN = {
  id: 'ch-1',
  name: 'Large orders',
  record_type: 'sales_order',
  min_amount: '1000',
  is_active: true,
  stages: '[{"role":"accountant"},{"role":"admin"}]',
};

/** What each address answers; `null` fails. */
let answers: Record<string, unknown>;
const asked = (): string[] =>
  vi.mocked(erpRequest).mock.calls.map(([path]) => path.replace(/^.*\/tenants\/t-1/, ''));

beforeEach(() => {
  resetErpSessionForTests();
  resetErpResourcesForTests();
  mocks.access = ALL;
  answers = {
    '/logic/catalog': CATALOG,
    '/logic/places': PLACES,
    '/canvas/documents': WORKFLOWS,
    '/executions': RUNS,
    '/logic-executions': DECISIONS,
  };
  vi.mocked(erpRequest).mockReset();
  vi.mocked(erpRequest).mockImplementation((async (path: string) => {
    const answer = answers[path.replace(/^.*\/tenants\/t-1/, '')];
    if (answer === null) throw new ErpApiError('no', 503);
    return answer;
  }) as typeof erpRequest);
  vi.mocked(listEntities).mockReset();
  vi.mocked(listEntities).mockResolvedValue({ items: [CHAIN], total: 1 } as never);
  vi.mocked(getEntity).mockReset();
  vi.mocked(getEntity).mockResolvedValue({ id: 'o1', raw_payload: null } as never);
  vi.mocked(callErpFunction).mockReset();
  connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
});
afterEach(() => {
  cleanup();
  resetErpSessionForTests();
});

const show = (props: Partial<Parameters<typeof EntityAutomationsSheet>[0]> = {}) =>
  render(
    <MemoryRouter>
      <EntityAutomationsSheet open entity="SalesOrder" onClose={() => {}} {...props} />
    </MemoryRouter>,
  );
const section = (name: string) => within(screen.getByRole('region', { name }));
const hrefOf = (name: string | RegExp) =>
  screen.getByRole('link', { name }).getAttribute('href') ?? '';

describe('EntityAutomationsSheet', () => {
  it('lists each moment of a record with its rule, on or off, or the way to add one', async () => {
    show();
    const own = within(await screen.findByRole('list', { name: 'Your own rules' }));
    const rows = own.getAllByRole('listitem').map((row) => row.textContent);
    expect(rows).toEqual([
      'When a sales order is createdBig ordersOnOpen',
      'When a sales order is changedAdd a rule',
      'When a sales order is deletedKeep sent ordersOffNot published, so it decides nothingOpen',
    ]);
    expect(hrefOf('Add a rule. When a sales order is changed')).toBe(
      '/erp/workflow/logic-studio?new=record.salesorder.update',
    );
    expect(hrefOf('Open Big orders')).toBe(
      '/erp/workflow/logic-studio?rule=record.salesorder.create',
    );
    const builtIn = within(screen.getByRole('list', { name: 'Built-in rules' }));
    expect(builtIn.getAllByRole('listitem').map((row) => row.textContent)).toEqual([
      'Sales credit checkOnStandard versionOpen',
      'When an item is pricedPricing resolutionOffComes as an example: a version of your own decides once you publish itOpen',
      'Promotion applyOffYour company switched it offOpen',
    ]);
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('offers a rule before the actions of this record only', async () => {
    show();
    expect((await screen.findByText('Before an action')).closest('details')?.open).toBe(false);
    expect(hrefOf('Add a rule. Before a sales order is approved')).toBe(
      '/erp/workflow/logic-studio?new=action.approveSalesOrder',
    );
    expect(screen.queryByText('Before “Open till”')).toBeNull();
  });

  it('says of every workflow what starts it, whether it is on and how it last ended', async () => {
    show();
    const list = within(await screen.findByRole('list', { name: 'Workflows' }));
    expect(list.getAllByRole('listitem').map((row) => row.textContent)).toEqual([
      'Tell the kitchenOnWhen a sales order is created. Last run: succeeded.Edit',
      'Old reminderOffOn a schedule. It has not run yet.Edit',
    ]);
    expect(hrefOf('Edit Tell the kitchen')).toBe('/erp/workflow/canvas/wf-1');
    expect(hrefOf('Add a workflow')).toContain('SalesOrder');
  });

  it('says who approves the record, from what amount and in how many steps', async () => {
    show();
    const chains = within(await screen.findByRole('list', { name: 'Approval chains' }));
    expect(chains.getByRole('listitem').textContent).toBe(
      'Large ordersOnFrom 1,000, in 2 stepsOpen',
    );
    expect(vi.mocked(listEntities).mock.calls[0]?.[1]).toMatchObject({
      filter: { record_type: { $in: ['sales_order'] } },
    });
  });

  it('tells for one record what rules decided and which workflows ran, in words', async () => {
    show({ recordId: 'o1', recordLabel: 'SO-7' });
    const decided = within(await screen.findByRole('list', { name: 'Rule decisions' }));
    expect(decided.getByText('Only for store manager or accountant')).toBeTruthy();
    const ran = within(await screen.findByRole('list', { name: 'Workflow runs' }));
    expect(ran.getByText('Failed')).toBeTruthy();
    expect(ran.getByText('The printer did not answer')).toBeTruthy();
    expect(hrefOf('Tell the kitchen')).toBe('/erp/workflow/executions/run-1');
    const about = { entityType: 'SalesOrder', entityId: 'o1' };
    expect(erpRequest).toHaveBeenCalledWith(
      '/api/v1/workflow/tenants/t-1/logic-executions',
      expect.objectContaining({ query: { ...about, limit: 50 } }),
    );
    expect(erpRequest).toHaveBeenCalledWith(
      '/api/v1/workflow/tenants/t-1/executions',
      expect.objectContaining({ query: { ...about, size: 12 } }),
    );
  });

  it('tells what a built-in rule answered and who had it asked', async () => {
    const at = '2026-12-20T10:00:00Z';
    answers['/logic-executions'] = {
      decisions: [
        {
          id: 'd-2',
          logicKey: 'sales.credit_check',
          title: 'Sales credit check',
          when: 'When a sale on account is completed',
          status: 'success',
          answers: [
            { field: 'approved', title: 'Approved', value: false },
            { field: 'rejection_reason', title: 'Reason', value: 'Over the limit' },
          ],
          askedBy: { name: 'Mona Adel', workflowId: 'wf-1', workflowName: 'Nightly', runId: 'r-9' },
          createdAt: at,
        },
        {
          id: 'd-1',
          logicKey: 'finance.payment_terms',
          title: 'Finance payment terms',
          when: 'When a sales invoice is written',
          status: 'success',
          answers: [{ field: 'due_days', title: 'Days to pay', value: 15 }],
          askedBy: { userId: 'u-1', name: 'Mona Adel' },
          createdAt: at,
        },
      ],
    };
    show({ recordId: 'o1' });
    const decided = within(await screen.findByRole('list', { name: 'Rule decisions' }));
    const [credit, terms] = decided.getAllByRole('listitem').map((row) => row.textContent);
    expect(credit).toMatch(/^Sales credit checkRefusedReason: Over the limit/);
    expect(credit).toContain('Asked by the workflow Nightly');
    expect(hrefOf('Nightly')).toBe('/erp/workflow/executions/r-9');
    expect(terms).toMatch(/^Finance payment termsAnsweredDays to pay: 15/);
    expect(terms).toContain('Asked by Mona Adel');
  });

  it('does not pass the latest runs off as all of them', async () => {
    const run = RUNS.executions[0];
    show({ recordId: 'o1' });
    expect(await screen.findByRole('heading', { name: 'Workflow runs (1)' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'All runs' })).toBeNull();
    cleanup();
    resetErpResourcesForTests();
    answers['/executions'] = {
      executions: Array.from({ length: 12 }, (_, i) => ({ ...run, id: `run-${i}` })),
      meta: { total: 48 },
    };
    show({ recordId: 'o1' });
    expect(await screen.findByRole('heading', { name: 'Workflow runs (48)' })).toBeTruthy();
    expect(screen.getByText('These are the latest 12.')).toBeTruthy();
    expect(hrefOf('All runs')).toBe('/erp/workflow/executions?record=SalesOrder&id=o1');
  });

  it('keeps what the record itself stores about rules when their history cannot be read', async () => {
    answers['/logic-executions'] = null;
    const decision = {
      key: 'sales.credit_check',
      source: 'company_published',
      revision: 4,
      outcome: 'manager_required',
    };
    show({
      recordId: 'o1',
      record: { id: 'o1', raw_payload: { logic_applied: { decisions: [decision] } } },
    });
    const decided = section('Decided by rules');
    expect(await decided.findByText('Could not load rule decisions')).toBeTruthy();
    expect(decided.getByRole('listitem').textContent).toBe(
      'Sales credit checkNeeds a managerDecided by your version 4Open rule',
    );
    expect(getEntity).not.toHaveBeenCalled();
  });

  it('starts a workflow for the record only after it was confirmed', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({ Queued: true });
    show({ recordId: 'o1', recordLabel: 'SO-7' });
    fireEvent.click(await screen.findByRole('button', { name: 'Run Tell the kitchen' }));
    // One that is turned off cannot run: the server refuses it.
    expect(screen.queryByRole('button', { name: 'Run Old reminder' })).toBeNull();
    const dialog = within(
      screen.getByRole('alertdialog', { name: 'Run “Tell the kitchen” for SO-7?' }),
    );
    expect(callErpFunction).not.toHaveBeenCalledWith('executeWorkflow', expect.anything());
    fireEvent.click(dialog.getByRole('button', { name: 'Run it now' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('executeWorkflow', {
        tenant_id: 't-1',
        company_id: 'c-1',
        workflow_id: 'wf-1',
        entity_type: 'SalesOrder',
        entity_id: 'o1',
      }),
    );
  });

  it('runs nothing from a list: there is no record to run it for', async () => {
    show();
    await screen.findByRole('list', { name: 'Workflows' });
    expect(screen.queryByRole('button', { name: /^Run / })).toBeNull();
    expect(asked()).not.toContain('/logic-executions');
  });

  it('never shows a failed read as nothing there', async () => {
    answers['/logic/catalog'] = null;
    answers['/canvas/documents'] = null;
    show();
    expect(await screen.findByText('Could not load rules')).toBeTruthy();
    expect(await screen.findByText('Could not load workflows')).toBeTruthy();
    expect(screen.queryByText(/yet\./)).toBeNull();
  });

  it('shows and asks for only what the person may see', async () => {
    mocks.access = {
      ...ALL,
      rules: false,
      editRules: false,
      createWorkflows: false,
      editWorkflows: false,
      runWorkflows: false,
      chains: false,
      createChains: false,
    };
    show({ recordId: 'o1' });
    await screen.findByRole('list', { name: 'Workflows' });
    expect(new Set(asked())).toEqual(new Set(['/canvas/documents', '/executions']));
    expect(listEntities).not.toHaveBeenCalled();
    expect(screen.queryByRole('region', { name: 'Rules' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Add a workflow' })).toBeNull();
    expect(screen.queryByRole('button', { name: /^Run / })).toBeNull();
    expect(screen.getByRole('link', { name: 'Open Tell the kitchen' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'All rules' })).toBeNull();
  });

  it('reads everything again on Refresh', async () => {
    show({ recordId: 'o1' });
    await screen.findByRole('list', { name: 'Workflow runs' });
    await screen.findByRole('list', { name: 'Approval chains' });
    vi.mocked(erpRequest).mockClear();
    vi.mocked(listEntities).mockClear();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    });
    await waitFor(() =>
      expect(new Set(asked())).toEqual(
        new Set([
          '/logic/catalog',
          '/logic/places',
          '/canvas/documents',
          '/executions',
          '/logic-executions',
        ]),
      ),
    );
    expect(listEntities).toHaveBeenCalled();
  });
});
