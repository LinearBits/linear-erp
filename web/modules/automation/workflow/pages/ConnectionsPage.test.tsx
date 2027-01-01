// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import type {
  ApprovalChainEntry,
  RuleIndexEntry,
  RulePlaces,
} from '@erp/components/automationIndex';
import type { AutomationCatalog } from '../lib/automationCatalog';
import type { WorkflowSummary } from '../lib/workflowApi';

interface Read {
  readonly data?: unknown;
  readonly error?: string;
  readonly loading?: boolean;
}

const mocks = vi.hoisted(() => ({
  reads: {} as Record<string, Read>,
  asked: new Set<string>(),
  denied: new Set<string>(),
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key) mocks.asked.add(key);
    const read = key ? mocks.reads[key] : undefined;
    return {
      data: read?.data,
      error: read?.error ?? null,
      errorStatus: null,
      lastError: read?.error ?? null,
      lastErrorStatus: null,
      previous: undefined,
      loading: read?.loading ?? false,
      reload: () => mocks.reload(key),
      updatedAt: read?.data === undefined ? null : Date.now() - 60_000,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpSession: () => ({ status: 'idle', epoch: 0 }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import { ErpRegistryContext } from '@erp/components/registryContext';
import ConnectionsPage from './ConnectionsPage';

const CATALOG_KEY = 'workflow:automation-catalog';
const WORKFLOWS = 'workflow:documents';
const PLACES = 'entity-automations:places';
const RULES = 'entity-automations:logic:all';
const CHAINS = 'entity-automations:chains:all';
const USES = 'workflow:dependencies:entity:SalesOrder';

const MODULES = [
  { id: 'sales', title: 'Sales', backendModules: ['sales'] },
  { id: 'finance', title: 'Accounting', backendModules: ['finance'] },
  { id: 'inventory', title: 'Stock', backendModules: ['inventory'] },
  { id: 'pos', title: 'Point of sale', backendModules: ['pos'] },
  { id: 'workflow', title: 'Workflows', backendModules: ['workflow'] },
] as unknown as readonly PlatformModule[];

const PLACE_LIST: RulePlaces = {
  records: [
    {
      type: 'SalesOrder',
      title: 'Sales order',
      module: 'sales',
      moments: [
        { key: 'record.salesorder.create', when: 'When a sales order is created' },
        { key: 'record.salesorder.status', when: 'When a sales order changes status' },
      ],
    },
    {
      type: 'Quotation',
      title: 'Quotation',
      module: 'sales',
      moments: [{ key: 'record.quotation.create', when: 'When a quotation is created' }],
    },
    {
      type: 'Warehouse',
      title: 'Warehouse',
      module: 'inventory',
      moments: [{ key: 'record.warehouse.create', when: 'When a warehouse is created' }],
    },
  ],
  actions: [
    {
      key: 'action.confirmSalesOrder',
      title: 'Confirm sales order',
      when: 'Before a sales order is confirmed',
      module: 'sales',
      record: 'SalesOrder',
    },
    {
      key: 'action.closeDay',
      title: 'Close day',
      when: 'Before “Close day”',
      module: 'inventory',
      record: '',
    },
  ],
};

const entity = (type: string, module: string, moduleEnabled = true) => ({
  type,
  module,
  moduleEnabled,
  readable: true,
  creatable: true,
  updatable: true,
  deletable: true,
});
const event = (eventName: string, module: string, moduleEnabled = true) => ({
  type: 'receive-erp-event',
  eventName,
  label: eventName,
  category: 'erp' as const,
  module,
  moduleEnabled,
});
const CATALOG: AutomationCatalog = {
  stepTypes: {},
  entities: [
    entity('SalesOrder', 'sales'),
    entity('Quotation', 'sales'),
    entity('Warehouse', 'inventory'),
    entity('CashierSession', 'pos', false),
  ],
  actions: [],
  triggers: [event('sales_order.confirmed', 'sales'), event('pos.session.closed', 'pos', false)],
  rules: [],
  decisionTables: [],
  edgeFunctions: [],
  modules: { sales: true, inventory: true, pos: false },
  generatedAt: '',
};

const rule = (key: string, patch: Partial<RuleIndexEntry> = {}): RuleIndexEntry => ({
  key,
  title: key,
  module: 'sales',
  description: '',
  source: 'company',
  published: true,
  unpublishedChanges: false,
  entities: [],
  when: '',
  ...patch,
});
const RULE_LIST: readonly RuleIndexEntry[] = [
  rule('record.salesorder.create', {
    title: 'Large orders need a manager',
    when: 'When a sales order is created',
    entities: ['SalesOrder'],
  }),
  rule('sales.credit_check', {
    title: 'Credit check',
    source: 'platform',
    entities: ['SalesOrder'],
  }),
  rule('custom.shipping', { title: 'Shipping prices', module: 'custom' }),
];

const workflow = (
  id: string,
  name: string,
  patch: Partial<WorkflowSummary> = {},
): WorkflowSummary => ({
  id,
  name,
  description: '',
  enabled: true,
  trigger: 'manual',
  triggerEntityType: '',
  tags: [],
  updatedAt: '',
  canChange: true,
  canShare: true,
  ownerName: '',
  recent: { runs: 0, failed: 0 },
  ...patch,
});
const WORKFLOW_LIST: readonly WorkflowSummary[] = [
  workflow('w1', 'Thank for the order', {
    trigger: 'entity.created',
    triggerEntityType: 'SalesOrder',
    enabled: false,
    lastRun: { id: 'run-1', status: 'error', at: '', test: false },
  }),
  workflow('w2', 'Book the van', { trigger: 'sales_order.confirmed' }),
  workflow('w3', 'Nightly report', { trigger: 'scheduled' }),
  workflow('w4', 'Count the till', { trigger: 'pos.session.closed' }),
];
const CHAIN_LIST: readonly ApprovalChainEntry[] = [
  {
    id: 'c1',
    name: 'Big orders',
    recordType: 'sales_order',
    from: 1000,
    upTo: null,
    active: true,
    steps: 2,
  },
];

const everything = (): Record<string, Read> => ({
  [CATALOG_KEY]: { data: CATALOG },
  [WORKFLOWS]: { data: WORKFLOW_LIST },
  [PLACES]: { data: PLACE_LIST },
  [RULES]: { data: RULE_LIST },
  [CHAINS]: { data: CHAIN_LIST },
});

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderPage(at = '/erp/workflow/connections') {
  render(
    <ErpRegistryContext.Provider
      value={{ modules: MODULES, enabledModules: undefined, can: () => true }}
    >
      <MemoryRouter initialEntries={[at]}>
        <Routes>
          <Route path="/erp/workflow/connections" element={<ConnectionsPage />} />
          <Route path="*" element={null} />
        </Routes>
        <Where />
      </MemoryRouter>
    </ErpRegistryContext.Provider>,
  );
}

const where = () => screen.getByRole('status', { name: 'Location' }).textContent;
const order = () => screen.getByRole('button', { name: /^Sales order/ });
const open = () => {
  fireEvent.click(order());
  return within(screen.getByRole('region', { name: 'Sales order' }));
};
const href = (link: HTMLElement) => link.getAttribute('href');

beforeEach(() => {
  mocks.reads = everything();
});
afterEach(() => {
  cleanup();
  mocks.asked.clear();
  mocks.denied.clear();
  mocks.reload.mockClear();
});

describe('ConnectionsPage', () => {
  it('shows first what is in use, how much acts on it, and the rest of an app on request', () => {
    renderPage();
    expect(order().textContent).toContain(
      '1 rule of your own · 1 built-in rule · 2 workflows · 1 approval chain · 1 off',
    );
    expect(screen.getByText('1 of 3 kinds of record in use')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Quotation/ })).toBeNull();
    const more = screen.getByRole('button', { name: 'Show 1 more record in Sales' });
    fireEvent.click(more);
    expect(screen.getByRole('button', { name: /^Quotation/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show only what is in use in Sales' }));
    expect(screen.queryByRole('button', { name: /^Quotation/ })).toBeNull();
    const idle = within(screen.getByRole('region', { name: 'Other apps' }));
    expect(idle.getByText('Nothing connected yet')).toBeTruthy();
    expect(idle.getByRole('heading', { name: 'Stock' })).toBeTruthy();
    fireEvent.click(idle.getByRole('button', { name: 'Show 1 record in Stock' }));
    expect(idle.getAllByRole('button').map(({ textContent }) => textContent)).toEqual([
      'Show only what is in use',
      'Warehouse',
      'Other events and actions',
    ]);
  });

  it('counts a rule that decides nothing as off', () => {
    const rules = RULE_LIST.map((each) =>
      each.key === 'sales.credit_check' ? { ...each, example: true } : each,
    );
    mocks.reads = { ...everything(), [RULES]: { data: rules } };
    renderPage();
    expect(order().textContent).toContain('1 built-in rule');
    expect(order().textContent).toContain('2 off');
    const asked = open().getByRole('list', { name: 'Rules the app asks about sales orders' });
    expect(asked.textContent).toContain('Credit checkOffComes as an example');
  });

  it('says what acts when, whether it runs, and how to add to it', () => {
    renderPage();
    const details = open();
    const created = details.getByRole('list', { name: 'When a sales order is created' });
    expect(href(within(created).getByRole('link', { name: 'Large orders need a manager' }))).toBe(
      '/erp/workflow/logic-studio?rule=record.salesorder.create',
    );
    expect(href(within(created).getByRole('link', { name: 'Thank for the order' }))).toBe(
      '/erp/workflow/canvas/w1',
    );
    expect(created.textContent).toContain('Its last run failed');
    expect(
      href(details.getByRole('link', { name: 'Add a rule. When a sales order changes status' })),
    ).toBe('/erp/workflow/logic-studio?new=record.salesorder.status');
    expect(
      href(
        details.getByRole('link', { name: 'Add a workflow. When a sales order changes status' }),
      ),
    ).toBe('/erp/workflow?new=SalesOrder&on=entity.status_changed');
    expect(
      details.getByRole('list', { name: 'Approval chains for sales orders' }).textContent,
    ).toContain('Big orders');
    expect(
      details.getByRole('list', { name: 'Rules the app asks about sales orders' }).textContent,
    ).toContain('Credit check');
    expect(screen.getByRole('region', { name: 'Connections' }).textContent).not.toMatch(
      /record\.salesorder|entity\.created|SalesOrder/,
    );
  });

  it('offers the actions nothing stands before yet in a part of their own', () => {
    renderPage();
    const details = open();
    const part = details.getByText('Before an action').closest('details');
    expect(part?.open).toBe(false);
    expect(
      href(details.getByRole('link', { name: 'Add a rule. Before a sales order is confirmed' })),
    ).toBe('/erp/workflow/logic-studio?new=action.confirmSalesOrder');
  });

  it('offers only a workflow for a record its app keeps to itself', () => {
    mocks.reads[CATALOG_KEY] = {
      data: {
        ...CATALOG,
        entities: [
          ...CATALOG.entities,
          { ...entity('Invitation', 'sales'), creatable: false, updatable: false, announced: true },
        ],
      },
    };
    renderPage('/erp/workflow/connections?record=Invitation');
    const details = within(screen.getByRole('region', { name: 'Invitation' }));
    expect(
      details.getByText(
        'The app writes invitations itself, so no rule of your own can stand before them.',
      ),
    ).toBeTruthy();
    expect(href(details.getByRole('link', { name: 'Add a workflow' }))).toBe(
      '/erp/workflow?new=Invitation',
    );
    expect(details.queryByRole('link', { name: /Add a rule/ })).toBeNull();
  });

  it('names the other workflows that read or change the record once it is opened', () => {
    mocks.reads[USES] = {
      data: {
        kind: 'entity',
        id: 'SalesOrder',
        entities: [],
        module: 'sales',
        workflows: [{ workflowId: 'w1' }, { workflowId: 'w3' }],
      },
    };
    renderPage();
    expect(mocks.asked.has(USES)).toBe(false);
    const others = open().getByRole('list', {
      name: 'Other workflows that read or change sales orders',
    });
    expect(others.textContent).toContain('Nightly report');
    expect(others.textContent).not.toContain('Thank for the order');
  });

  it('answers what happens when, by the words of the question', async () => {
    renderPage();
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'order confirmed' } });
    expect(order().textContent).toMatch(/confirmed/i);
    expect(screen.queryByRole('heading', { name: 'Stock' })).toBeNull();
    expect(screen.getByText(/^Showing 1 of 3/)).toBeTruthy();
    await waitFor(() => expect(where()).toBe('/erp/workflow/connections?q=order+confirmed'));
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'spaceship' } });
    expect(screen.getByText('No matches for “spaceship”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(order()).toBeTruthy();
  });

  it('shows every record of the one app that is chosen, and only it', () => {
    renderPage();
    fireEvent.change(screen.getByRole('combobox', { name: 'App' }), {
      target: { value: 'inventory' },
    });
    expect(where()).toBe('/erp/workflow/connections?app=inventory');
    expect(screen.getByRole('button', { name: /^Warehouse/ })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Sales order/ })).toBeNull();
    expect(screen.queryByText('Nightly report')).toBeNull();
  });

  it('filters by recorded connections and collapses opened records in one action', () => {
    renderPage();
    const filter = screen.getByRole('combobox', { name: 'Record coverage' });
    fireEvent.change(filter, { target: { value: 'unused' } });
    expect(screen.queryByRole('button', { name: /^Sales order/ })).toBeNull();
    expect(screen.getByRole('button', { name: /^Warehouse/ })).toBeTruthy();
    fireEvent.change(filter, { target: { value: 'approval' } });
    expect(where()).toContain('coverage=approval');
    fireEvent.click(order());
    expect(screen.getByRole('region', { name: 'Sales order' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Collapse all' }));
    expect(screen.queryByRole('region', { name: 'Sales order' })).toBeNull();
    expect(where()).not.toContain('record=');
  });

  it('opens on the record a link names, also one nothing acts on, and keeps it in the address', () => {
    renderPage('/erp/workflow/connections?record=Quotation');
    expect(screen.getByRole('region', { name: 'Quotation' })).toBeTruthy();
    fireEvent.click(order());
    expect(where()).toBe('/erp/workflow/connections?record=SalesOrder');
    fireEvent.click(screen.getByRole('button', { name: /^Quotation/ }));
    expect(screen.queryByRole('region', { name: 'Quotation' })).toBeNull();
    expect(where()).toBe('/erp/workflow/connections?record=SalesOrder');
    fireEvent.click(order());
    expect(where()).toBe('/erp/workflow/connections');
  });

  it('lists what belongs to no record, and what waits for an app that is off', () => {
    renderPage();
    expect(screen.getByRole('list', { name: 'About no kind of record' }).textContent).toContain(
      'Nightly report',
    );
    expect(screen.getByRole('list', { name: 'Tables of your own' }).textContent).toContain(
      'Shipping prices',
    );
    const paused = screen.getByRole('list', { name: 'For apps that are turned off' });
    expect(paused.textContent).toContain('Count the till');
    expect(screen.queryByRole('heading', { name: 'Point of sale' })).toBeNull();
  });

  it('says that a schedule still starts a workflow about an app that is off', () => {
    const asleep = 'Nothing starts them while the app is off.';
    renderPage();
    expect(screen.getByText(asleep)).toBeTruthy();
    cleanup();
    mocks.reads[WORKFLOWS] = {
      data: [
        ...WORKFLOW_LIST,
        workflow('w5', 'Nightly till report', {
          trigger: 'scheduled',
          tags: ['entity:CashierSession'],
        }),
      ],
    };
    renderPage();
    expect(
      screen.getByRole('list', { name: 'For apps that are turned off' }).textContent,
    ).toContain('Nightly till report');
    expect(screen.queryByText(asleep)).toBeNull();
    expect(screen.getByText(/A schedule, a person or another system still does\.$/)).toBeTruthy();
  });

  it('neither reads nor lists what the role may not see, and says so', () => {
    mocks.denied.add('workflowlogic:view').add('approval_chains:view');
    renderPage();
    expect([...mocks.asked]).not.toContain(PLACES);
    expect([...mocks.asked]).not.toContain(RULES);
    expect([...mocks.asked]).not.toContain(CHAINS);
    expect(
      screen.getByText(
        'Your role does not let you see rules or approval chains, so they are not listed here.',
      ),
    ).toBeTruthy();
    expect(order().textContent).toContain('2 workflows');
    expect(screen.queryByRole('link', { name: /^Add a rule/ })).toBeNull();
  });

  it('offers no way to add to somebody who may only look', () => {
    mocks.denied.add('workflowlogic:edit').add('workflows:create').add('approval_chains:create');
    renderPage();
    const details = open();
    expect(details.queryByRole('link', { name: /^Add/ })).toBeNull();
    expect(details.getByRole('link', { name: 'Thank for the order' })).toBeTruthy();
  });

  it('names the part it could not read and does not call the rest empty', () => {
    mocks.reads[RULES] = { error: 'Offline' };
    renderPage();
    const notice = screen.getByText(/Could not load the rules/).closest('p');
    if (!notice) throw new Error('no notice');
    expect(screen.queryByText('Nothing connected yet')).toBeNull();
    expect(order().textContent).toContain('2 workflows');
    fireEvent.click(within(notice).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalledWith(RULES);
  });

  it('says once that nothing could be read, with a retry of everything', () => {
    mocks.reads = Object.fromEntries(
      Object.keys(everything()).map((key) => [key, { error: 'Offline' }]),
    );
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Connections could not be loaded');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload.mock.calls.map(([key]) => key)).toEqual(
      expect.arrayContaining([CATALOG_KEY, WORKFLOWS, PLACES, RULES, CHAINS]),
    );
  });

  it('waits for every part before it says what is there', () => {
    mocks.reads[RULES] = { loading: true };
    renderPage();
    expect(screen.getByRole('status', { name: 'Loading connections' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Sales order/ })).toBeNull();
  });
});
