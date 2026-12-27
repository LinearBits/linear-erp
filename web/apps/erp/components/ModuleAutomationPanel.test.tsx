/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { erpRequest, listEntities } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { ModuleAutomationPanel } from './ModuleAutomationPanel';
import { ErpRegistryContext } from './registryContext';

const mocks = vi.hoisted(() => ({ may: new Set<string>() }));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => mocks.may.has(permission),
  useErpCompanyId: () => 'c-1',
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  erpRequest: vi.fn(),
  listEntities: vi.fn(),
}));

const SALES = {
  id: 'sales',
  title: 'Sales',
  entities: [{ entity: 'Quotation' }, { entity: 'ExportLog' }],
} as unknown as PlatformModule;

const moments = (type: string) => [{ key: `record.${type.toLowerCase()}.create`, when: '' }];
let answers: Record<string, unknown>;
const asked = () =>
  vi.mocked(erpRequest).mock.calls.map(([path]) => path.replace(/^.*\/tenants\/t-1/, ''));

beforeEach(() => {
  localStorage.clear();
  resetErpSessionForTests();
  resetErpResourcesForTests();
  connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
  mocks.may = new Set(['workflowlogic:view', 'workflows:view', 'approval_chains:view']);
  answers = {
    '/logic/places': {
      records: [
        { type: 'SalesOrder', module: 'sales', moments: moments('SalesOrder') },
        { type: 'Quotation', module: 'crm', moments: moments('Quotation') },
        { type: 'Vendor', module: 'purchasing', moments: moments('Vendor') },
      ],
      actions: [],
    },
    '/logic/catalog': {
      entries: [
        {
          key: 'sales.credit_check',
          title: 'Sales credit check',
          module: 'sales',
          source: 'platform',
          published: true,
          tags: ['entity:SalesOrder'],
        },
        {
          key: 'record.salesorder.create',
          title: 'Big orders',
          module: 'sales',
          source: 'company',
          published: true,
          tags: ['entity:SalesOrder'],
          hook: { when: 'When a sales order is created' },
        },
        { key: 'hr.leave.policy', title: 'Leave request policy', module: 'hr', published: true },
      ],
    },
    '/dependencies': {
      workflows: [
        { workflowId: 'wf-1', name: 'Tell the kitchen', enabled: true, inPublished: true },
      ],
    },
  };
  vi.mocked(erpRequest).mockReset();
  vi.mocked(erpRequest).mockImplementation((async (path: string) => {
    const answer = answers[path.replace(/^.*\/tenants\/t-1/, '')];
    if (answer === null) throw new ErpApiError('no', 503);
    return answer ?? {};
  }) as typeof erpRequest);
  vi.mocked(listEntities).mockReset();
  vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0 } as never);
});
afterEach(() => {
  cleanup();
  resetErpSessionForTests();
});

const show = () =>
  render(
    <MemoryRouter>
      <ErpRegistryContext.Provider
        value={{ modules: [SALES], enabledModules: undefined, can: () => true }}
      >
        <ModuleAutomationPanel moduleId="sales" />
      </ErpRegistryContext.Provider>
    </MemoryRouter>,
  );
const open = () => fireEvent.click(screen.getByRole('button', { name: /^Rules and workflows/ }));

describe('ModuleAutomationPanel', () => {
  it('asks for nothing until it is opened', () => {
    show();
    expect(erpRequest).not.toHaveBeenCalled();
    expect(listEntities).not.toHaveBeenCalled();
  });

  it('shows the rules and workflows of the app, and each kind of record with its rules', async () => {
    show();
    open();
    const rules = within(await screen.findByRole('list', { name: 'Rules' }));
    // The company's own first, and none of another app.
    expect(rules.getAllByRole('listitem').map((row) => row.textContent)).toEqual([
      'When a sales order is createdBig ordersOnOpen',
      'Sales credit checkOnStandard versionOpen',
    ]);
    const workflows = within(await screen.findByRole('list', { name: 'Workflows' }));
    expect(workflows.getByRole('listitem').textContent).toBe('Tell the kitchenOnOpen');
    const records = within(await screen.findByRole('list', { name: 'Records of this app' }));
    expect(records.getAllByRole('listitem').map((row) => row.textContent)).toEqual([
      'QuotationsNo rules yetOpen',
      'Sales orders2 rules, 1 of your ownOpen',
    ]);
    expect(screen.getByRole('link', { name: 'Show in Connections' }).getAttribute('href')).toBe(
      '/erp/workflow/connections?app=sales',
    );
  });

  it('opens what acts on one kind of record', async () => {
    show();
    open();
    fireEvent.click(
      await screen.findByRole('button', { name: 'Open automations for sales orders' }),
    );
    expect(await screen.findByRole('dialog', { name: 'Automations · Sales orders' })).toBeTruthy();
  });

  it('says what could not be read, and shows the rest', async () => {
    answers['/logic/catalog'] = null;
    show();
    open();
    expect(await screen.findByText('Could not load rules')).toBeTruthy();
    expect(await screen.findByRole('list', { name: 'Workflows' })).toBeTruthy();
    expect(screen.queryByText(/No rule decides/)).toBeNull();
  });

  it('asks for only what the person may see, and is not there for one who may see none of it', async () => {
    mocks.may = new Set(['workflows:view']);
    show();
    open();
    await screen.findByRole('list', { name: 'Workflows' });
    expect(new Set(asked())).toEqual(new Set(['/dependencies']));
    expect(screen.queryByRole('region', { name: 'Rules' })).toBeNull();
    expect(screen.getByRole('list', { name: 'Records of this app' })).toBeTruthy();
    cleanup();

    mocks.may = new Set(['sales_orders:view']);
    expect(show().container.innerHTML).toBe('');
  });
});
