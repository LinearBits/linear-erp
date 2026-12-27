import { describe, expect, it } from 'vitest';
import type {
  ApprovalChainEntry,
  RuleIndexEntry,
  RulePlaces,
} from '@erp/components/automationIndex';
import type { CatalogEntity, CatalogTrigger } from './automationCatalog';
import { connect, findConnections, type ConnectedApp, type ConnectionSources } from './connections';
import type { WorkflowSummary } from './workflowApi';
import { workflowRows } from './workflowList';

const APPS: Readonly<Record<string, string>> = {
  sales: 'Sales',
  finance: 'Accounting',
  accounting: 'Accounting',
  inventory: 'Inventory',
  pos: 'Point of sale',
};
const appTitle = (code: string) => APPS[code] ?? code;

const places: RulePlaces = {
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
      type: 'Invoice',
      title: 'Invoice',
      module: 'finance',
      moments: [{ key: 'record.invoice.create', when: 'When an invoice is created' }],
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
      module: 'sales',
      record: '',
    },
  ],
};

const entity = (type: string, module: string, on = true): CatalogEntity => ({
  type,
  module,
  moduleEnabled: on,
  readable: true,
  creatable: true,
  updatable: true,
  deletable: true,
});
const event = (eventName: string, module: string, on = true): CatalogTrigger => ({
  type: 'erp',
  eventName,
  label: eventName,
  category: 'erp',
  module,
  moduleEnabled: on,
});

const catalog: NonNullable<ConnectionSources['catalog']> = {
  entities: [
    entity('SalesOrder', 'sales'),
    entity('Invoice', 'finance'),
    entity('JournalEntry', 'accounting'),
    entity('Warehouse', 'inventory'),
    entity('CashierSession', 'pos', false),
  ],
  triggers: [
    event('sales_order.confirmed', 'sales'),
    event('invoice.created', 'finance'),
    event('approval.requested', ''),
    event('pos.session.closed', 'pos', false),
    event('entity.created', ''),
  ],
  modules: { sales: true, finance: true, accounting: true, inventory: true, pos: false },
};

const rule = (key: string, over: Partial<RuleIndexEntry> = {}): RuleIndexEntry => ({
  key,
  title: key,
  module: 'sales',
  description: '',
  source: 'platform',
  published: true,
  unpublishedChanges: false,
  entities: [],
  when: '',
  ...over,
});

const workflow = (id: string, over: Partial<WorkflowSummary> = {}): WorkflowSummary => ({
  id,
  name: id,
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
  ...over,
});

const chain = (id: string, recordType: string): ApprovalChainEntry => ({
  id,
  name: id,
  recordType,
  from: null,
  upTo: null,
  active: true,
  steps: 1,
});

const join = (
  over: Partial<Omit<ConnectionSources, 'workflows'>> = {},
  list: WorkflowSummary[] = [],
) => {
  const sources = { places, catalog, rules: [], chains: [], ...over };
  return connect({ ...sources, workflows: workflowRows(list, sources.catalog) }, appTitle);
};
const find = (apps: readonly ConnectedApp[], id: string) => {
  const found = apps.flatMap(({ records }) => records).find((each) => each.id === id);
  if (!found) throw new Error(`no ${id}`);
  return found;
};

describe('connect', () => {
  it('puts the rules and workflows at the moment they act, and offers the free places', () => {
    const { apps } = join(
      { rules: [rule('record.salesorder.create', { when: 'When a sales order is created' })] },
      [
        workflow('thanks', { trigger: 'entity.created', triggerEntityType: 'SalesOrder' }),
        workflow('ship', { trigger: 'sales_order.confirmed' }),
      ],
    );
    const order = find(apps, 'SalesOrder');
    expect(
      order.moments.map(({ when, rules, workflows, ruleAt, startsOn }) => [
        when,
        rules.map((each) => each.key),
        workflows.map((each) => each.id),
        ruleAt,
        startsOn,
      ]),
    ).toEqual([
      [
        'When a sales order is created',
        ['record.salesorder.create'],
        ['thanks'],
        '',
        'entity.created',
      ],
      [
        'When a sales order changes status',
        [],
        [],
        'record.salesorder.status',
        'entity.status_changed',
      ],
      ['When a sales order is confirmed', [], ['ship'], '', 'sales_order.confirmed'],
    ]);
    expect(order.actions).toMatchObject([
      {
        when: 'Before a sales order is confirmed',
        ruleAt: 'action.confirmSalesOrder',
        startsOn: '',
      },
    ]);
    expect(order.own).toBe(3);
  });

  it('reads the event an app has for a moment as that moment', () => {
    const { apps } = join({}, [workflow('greet', { trigger: 'invoice.created' })]);
    const { moments } = find(apps, 'Invoice');
    expect(moments).toHaveLength(1);
    expect(moments[0]).toMatchObject({
      id: 'record.invoice.create',
      ruleAt: 'record.invoice.create',
      workflows: [{ id: 'greet' }],
    });
  });

  it('lists built-in rules and approval chains with their records', () => {
    const { apps } = join({
      rules: [
        rule('sales.credit_check', {
          entities: ['SalesOrder', 'Invoice'],
          when: 'When an order on account is confirmed or an invoice is issued',
        }),
        rule('sales.day', { entities: [] }),
      ],
      chains: [chain('Large orders', 'sales_order'), chain('Bills', 'supplier_bill')],
    });
    expect(find(apps, 'SalesOrder').rules.map(({ key }) => key)).toEqual(['sales.credit_check']);
    expect(find(apps, 'Invoice').rules).toHaveLength(1);
    expect(find(apps, 'SalesOrder').chains.map(({ id }) => id)).toEqual(['Large orders']);
    expect(find(apps, 'Invoice').chains.map(({ id }) => id)).toEqual(['Bills']);
    expect(find(apps, 'app:Sales').rules.map(({ key }) => key)).toEqual(['sales.day']);
  });

  it('puts what is about a record no rule can stand at under the app of the record', () => {
    const { apps } = join({
      rules: [
        rule('sales.posting', { entities: ['JournalEntry'] }),
        rule('sales.points', { entities: ['LoyaltyCard'] }),
      ],
      chains: [chain('Postings', 'journal_entry')],
    });
    const entry = find(apps, 'JournalEntry');
    expect(entry).toMatchObject({ title: 'Journal entry', kept: false });
    expect(entry.rules.map(({ key }) => key)).toEqual(['sales.posting']);
    expect(entry.chains.map(({ id }) => id)).toEqual(['Postings']);
    const titleOf = (id: string) =>
      apps.find(({ records }) => records.some((record) => record.id === id))?.title;
    expect(titleOf('JournalEntry')).toBe('Accounting');
    // Nobody lists a record of that type: it stands with the app of its rule.
    expect(find(apps, 'LoyaltyCard')).toMatchObject({ title: 'Loyalty card', kept: false });
    expect(titleOf('LoyaltyCard')).toBe('Sales');
  });

  it('leaves out the records of an app that is off, and keeps what else is linked to them', () => {
    const { apps, workflows, paused } = join(
      {
        rules: [rule('sales.till', { entities: ['CashierSession'] })],
        chains: [chain('Tills', 'CashierSession')],
      },
      [
        workflow('count', { trigger: 'scheduled', tags: ['entity:CashierSession'] }),
        workflow('both', {
          trigger: 'scheduled',
          tags: ['entity:Invoice', 'entity:CashierSession'],
        }),
      ],
    );
    const ids = apps.flatMap(({ records }) => records.map(({ id }) => id));
    expect(ids).not.toContain('CashierSession');
    expect(find(apps, 'app:Sales').rules.map(({ key }) => key)).toEqual(['sales.till']);
    expect(find(apps, 'Invoice').workflows.map(({ id }) => id)).toEqual(['both']);
    expect(paused.map(({ id }) => id)).toEqual(['count']);
    expect(workflows).toEqual([]);
  });

  it('shows what the company made first, then what is built in, and joins codes of one app', () => {
    const { apps } = join(
      { rules: [rule('finance.payment_terms', { module: 'finance', entities: ['Invoice'] })] },
      [workflow('count', { trigger: 'entity.created', triggerEntityType: 'Warehouse' })],
    );
    expect(apps.map(({ title, used }) => [title, used])).toEqual([
      ['Inventory', 1],
      ['Accounting', 1],
      ['General', 0],
      ['Sales', 0],
    ]);
    const sales = apps.find(({ title }) => title === 'Sales');
    expect(sales?.records.map(({ title }) => title)).toEqual([
      'Sales order',
      'Other events and actions',
    ]);
    const accounting = apps.find(({ title }) => title === 'Accounting');
    expect(accounting?.records.map(({ id }) => id)).toEqual(['Invoice']);
    expect(accounting?.modules).toEqual(['finance']);
  });

  it('keeps apart what is about no record, and what waits for an app that is off', () => {
    const { apps, workflows, paused, rules } = join(
      { rules: [rule('custom.bands', { module: 'custom', source: 'company' })] },
      [
        workflow('nightly', { trigger: 'scheduled' }),
        workflow('any', { trigger: 'entity.created' }),
        workflow('till', { trigger: 'pos.session.closed' }),
        workflow('welcome', { trigger: 'manual', tags: ['entity:Invoice'] }),
        workflow('ask', { trigger: 'approval.requested' }),
      ],
    );
    expect(workflows.map(({ id }) => id)).toEqual(['nightly', 'any']);
    expect(paused.map(({ id }) => id)).toEqual(['till']);
    expect(rules.map(({ key }) => key)).toEqual(['custom.bands']);
    expect(find(apps, 'Invoice').workflows.map(({ id }) => id)).toEqual(['welcome']);
    expect(find(apps, 'app:General').moments).toMatchObject([
      { when: 'When somebody asks for approval', workflows: [{ id: 'ask' }] },
    ]);
    expect(apps.flatMap(({ records }) => records).some(({ id }) => id === 'CashierSession')).toBe(
      false,
    );
  });

  it('still lists the records and their workflows for somebody who may not read rules', () => {
    const changedOnly = { ...entity('Counter', 'sales'), creatable: false };
    const readOnly = { ...changedOnly, type: 'Reading', updatable: false };
    const seen = { ...catalog, entities: [...catalog.entities, changedOnly, readOnly] };
    const { apps } = join({ places: undefined, catalog: seen }, [
      workflow('thanks', { trigger: 'entity.created', triggerEntityType: 'SalesOrder' }),
    ]);
    expect(find(apps, 'Counter').own).toBe(0);
    expect(apps.flatMap(({ records }) => records).some(({ id }) => id === 'Reading')).toBe(false);
    const order = find(apps, 'SalesOrder');
    expect(order.moments.map(({ when, ruleAt }) => [when, ruleAt])).toEqual([
      ['When a sales order is confirmed', ''],
      ['When a sales order is created', ''],
    ]);
    expect(find(apps, 'JournalEntry').own).toBe(0);
  });

  it('lists what an app keeps to itself, where only workflows can act', () => {
    const invitation: CatalogEntity = {
      ...entity('Invitation', 'invitations'),
      readable: false,
      creatable: false,
      updatable: false,
      deletable: false,
      announced: true,
    };
    const off = { ...invitation, type: 'Attachment', module: 'files', moduleEnabled: false };
    const kept = { ...catalog, entities: [...catalog.entities, invitation, off] };
    const { apps } = join({ catalog: kept }, [
      workflow('welcome', { trigger: 'entity.created', triggerEntityType: 'Invitation' }),
    ]);
    expect(find(apps, 'Invitation')).toMatchObject({
      title: 'Invitation',
      kept: true,
      own: 1,
      moments: [
        {
          when: 'When an invitation is created',
          ruleAt: '',
          startsOn: 'entity.created',
          workflows: [{ id: 'welcome' }],
        },
      ],
    });
    expect(find(apps, 'SalesOrder').kept).toBe(false);
    expect(apps.flatMap(({ records }) => records).some(({ id }) => id === 'Attachment')).toBe(
      false,
    );
  });

  it('keeps a rule at a place the server no longer lists', () => {
    const { apps } = join({
      rules: [rule('record.warehouse.void', { when: 'When a warehouse is voided', module: '' })],
    });
    expect(find(apps, 'Warehouse').moments.at(-1)).toMatchObject({
      when: 'When a warehouse is voided',
      ruleAt: '',
      startsOn: 'entity.voided',
      rules: [{ key: 'record.warehouse.void' }],
    });
  });
});

describe('findConnections', () => {
  const { apps } = join(
    { rules: [rule('sales.credit_check', { title: 'Credit check', entities: ['SalesOrder'] })] },
    [workflow('Thank the customer', { trigger: 'sales_order.confirmed' })],
  );
  const ids = (query: string) =>
    findConnections(apps, query).flatMap(({ records }) =>
      records.map(({ record, found }) => [record.id, ...found]),
    );

  it('finds records by their name or their app, and by what happens or acts', () => {
    expect(ids('warehouse')).toEqual([['Warehouse']]);
    expect(ids('order confirmed')).toEqual([
      [
        'SalesOrder',
        'When a sales order is confirmed',
        'Thank the customer',
        'Before a sales order is confirmed',
      ],
    ]);
    expect(ids('credit')).toEqual([['SalesOrder', 'Credit check']]);
    expect(ids('thank')).toEqual([['SalesOrder', 'Thank the customer']]);
    expect(ids('nothing like it')).toEqual([]);
  });

  it('keeps to the app that was chosen', () => {
    expect(
      findConnections(apps, '', ({ title }) => title === 'Inventory').map(({ app }) => app.title),
    ).toEqual(['Inventory']);
  });
});
