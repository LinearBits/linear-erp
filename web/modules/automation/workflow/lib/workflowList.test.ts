import { describe, expect, it } from 'vitest';
import type { CatalogEntity, CatalogTrigger } from './automationCatalog';
import type { WorkflowSummary } from './workflowApi';
import {
  filterWorkflows,
  isWorkflowSort,
  lastRunFailed,
  sortWorkflows,
  workflowRows,
  workflowStateCounts,
  type WorkflowFilter,
  type WorkflowRow,
} from './workflowList';

const summary = (
  patch: Partial<WorkflowSummary> & Pick<WorkflowSummary, 'id'>,
): WorkflowSummary => ({
  name: patch.id,
  description: '',
  enabled: false,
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

const ended = (status: string) => ({ id: 'run', status, at: '', test: false });

const entity = (type: string, module: string): CatalogEntity => ({
  type,
  module,
  moduleEnabled: true,
  readable: true,
  creatable: true,
  updatable: true,
  deletable: true,
});
const event = (eventName: string, module: string): CatalogTrigger => ({
  type: 'receive-erp-event',
  eventName,
  label: eventName,
  category: 'erp',
  module,
  moduleEnabled: true,
});

const CATALOG = {
  entities: [
    entity('Invoice', 'finance'),
    entity('SalesOrder', 'sales'),
    entity('Product', 'catalog'),
  ],
  triggers: [event('invoice.paid', 'finance'), event('pos.session.opened', 'pos')],
};

const rows = workflowRows(
  [
    summary({
      id: 'invoice-reminders',
      enabled: true,
      trigger: 'invoice.paid',
      lastRun: ended('completed'),
    }),
    summary({
      id: 'stock-alerts',
      enabled: true,
      description: 'Warehouse',
      trigger: 'entity.updated',
      triggerEntityType: 'Product',
      lastRun: ended('error'),
    }),
    summary({
      id: 'order-desk',
      tags: ['entity:SalesOrder'],
      lastRun: ended('exhausted'),
    }),
    summary({ id: 'till-opened', trigger: 'pos.session.opened' }),
    summary({ id: 'welcome-mail', trigger: 'scheduled' }),
  ],
  CATALOG,
  [{ workflowId: 'order-desk' }],
);

const EVERY: WorkflowFilter = { query: '', state: 'all', module: '', recordType: '' };
const ids = (list: readonly WorkflowSummary[]) => list.map((row) => row.id);
const found = (filter: Partial<WorkflowFilter>) =>
  ids(filterWorkflows(rows, { ...EVERY, ...filter }));

describe('workflowRows', () => {
  it('says what starts a workflow and which record and app it is about', () => {
    expect(rows.map((row) => [row.recordType, row.module, row.starts])).toEqual([
      ['Invoice', 'finance', 'When an invoice is paid'],
      ['Product', 'catalog', 'When a product is changed'],
      ['SalesOrder', 'sales', 'Started by hand'],
      ['CashierSession', 'pos', 'When a till is opened'],
      ['', '', 'On a schedule'],
    ]);
    expect(ids(rows.filter((row) => row.waits))).toEqual(['order-desk']);
  });

  it('leaves the app out while nobody knows which apps there are', () => {
    expect(workflowRows([summary({ id: 'a', trigger: 'invoice.paid' })], undefined)).toMatchObject([
      { recordType: 'Invoice', module: '' },
    ]);
  });
});

describe('lastRunFailed', () => {
  it('is true only for a failed last run', () => {
    expect(rows.map(lastRunFailed)).toEqual([false, true, true, false, false]);
  });
});

describe('workflowStateCounts', () => {
  it('counts every state', () => {
    expect(workflowStateCounts(rows)).toEqual({ all: 5, on: 2, off: 3, failing: 2 });
    expect(workflowStateCounts([])).toEqual({ all: 0, on: 0, off: 0, failing: 0 });
  });
});

describe('filterWorkflows', () => {
  it('narrows by state', () => {
    expect(found({})).toHaveLength(5);
    expect(found({ state: 'on' })).toEqual(['invoice-reminders', 'stock-alerts']);
    expect(found({ state: 'off' })).toEqual(['order-desk', 'till-opened', 'welcome-mail']);
    expect(found({ state: 'failing' })).toEqual(['stock-alerts', 'order-desk']);
  });

  it('narrows by app and by kind of record, in upper or lower case', () => {
    expect(found({ module: 'finance' })).toEqual(['invoice-reminders']);
    expect(found({ module: 'pos' })).toEqual(['till-opened']);
    expect(found({ recordType: 'SalesOrder' })).toEqual(['order-desk']);
    expect(found({ recordType: 'salesorder' })).toEqual(['order-desk']);
    expect(found({ recordType: 'SalesOrder', module: 'finance' })).toEqual([]);
  });

  it('searches the name, the description, what starts it and the record, within the state', () => {
    expect(found({ query: '  WAREHOUSE ' })).toEqual(['stock-alerts']);
    expect(found({ query: 'warehouse  STOCK', state: 'failing' })).toEqual(['stock-alerts']);
    expect(found({ query: 'warehouse  STOCK', state: 'off' })).toEqual([]);
    expect(found({ query: 'invoice is paid' })).toEqual(['invoice-reminders']);
    expect(found({ query: 'sales order' })).toEqual(['order-desk']);
  });
});

describe('sorting the workflow list', () => {
  const dated = workflowRows(
    [
      summary({ id: 'b', name: 'Beta 10', updatedAt: '2026-11-02T00:00:00Z' }),
      summary({ id: 'a', name: 'alpha', updatedAt: '2026-11-03T00:00:00Z' }),
      summary({ id: 'c', name: 'Beta 9', updatedAt: '2026-11-01T00:00:00Z' }),
    ],
    undefined,
  );

  it('keeps the server order without a sort', () => {
    expect(sortWorkflows(dated, '')).toBe(dated);
  });

  it('orders names alphabetically, ignoring case and reading numbers as numbers', () => {
    expect(ids(sortWorkflows(dated, 'name'))).toEqual(['a', 'c', 'b']);
    expect(ids(sortWorkflows(dated, '-name'))).toEqual(['b', 'c', 'a']);
  });

  it('orders by the last change', () => {
    expect(ids(sortWorkflows(dated, 'updatedAt'))).toEqual(['c', 'b', 'a']);
    expect(ids(sortWorkflows(dated, '-updatedAt'))).toEqual(['a', 'b', 'c']);
  });

  it('puts a workflow without a readable change time last, either way', () => {
    const undated: readonly WorkflowRow[] = [
      ...workflowRows([summary({ id: 'x' })], undefined),
      ...dated,
    ];
    expect(ids(sortWorkflows(undated, 'updatedAt'))).toEqual(['c', 'b', 'a', 'x']);
    expect(ids(sortWorkflows(undated, '-updatedAt'))).toEqual(['a', 'b', 'c', 'x']);
  });

  it('knows which sorts exist', () => {
    expect(isWorkflowSort('-name')).toBe(true);
    expect(isWorkflowSort('trigger')).toBe(false);
    expect(isWorkflowSort(undefined)).toBe(false);
  });
});
