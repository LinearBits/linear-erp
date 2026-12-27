import { describe, expect, it } from 'vitest';
import type { CatalogEntity, CatalogTrigger } from './automationCatalog';
import {
  appsOff,
  filterTemplates,
  groupTemplates,
  templateNeeds,
  type KnownApps,
  type ListedTemplate,
} from './templateNeeds';
import type { TemplateSource, WorkflowTemplate } from './templates';
import type { WorkflowNodeData, WorkflowNodeKind } from './types';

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

const CATALOG: KnownApps = {
  entities: [
    entity('Invoice', 'finance'),
    entity('Task', 'collaboration'),
    entity('Product', 'catalog'),
  ],
  triggers: [event('invoice.overdue', 'finance'), event('pos.session.closed', 'pos')],
  modules: { finance: true, collaboration: true, catalog: true, pos: false },
};

const step = (kind: WorkflowNodeKind, data: Partial<WorkflowNodeData>) => ({
  id: `${kind}-${JSON.stringify(data).length}`,
  title: kind,
  kind,
  data: { title: kind, ...data },
});

const template = (
  id: string,
  steps: WorkflowTemplate['steps'],
  extra: Partial<WorkflowTemplate> = {},
): WorkflowTemplate => ({
  id,
  name: id,
  description: '',
  tags: [],
  trigger: 'manual',
  source: 'builtin',
  steps,
  ...extra,
});

const overdue = template('Chase overdue invoices', [
  step('trigger', { event: 'invoice.overdue' }),
  step('action', { actionType: 'create_task', params: { title: 'Call them' } }),
  step('action', {
    actionType: 'request_approval',
    params: { title: 'Write it off?', approverType: 'role', approverRole: '' },
  }),
]);

const title = (app: string) =>
  ({ finance: 'Finance', catalog: 'Catalog', pos: 'Point of sale', collaboration: 'Teamwork' })[
    app
  ] ?? app;

const listed = (...templates: readonly WorkflowTemplate[]): ListedTemplate[] =>
  templates.map((one) => ({ template: one, needs: templateNeeds(one, CATALOG) }));

describe('templateNeeds', () => {
  it('names the apps and records its start and its steps use', () => {
    const needs = templateNeeds(overdue, CATALOG);
    expect(needs.app).toBe('finance');
    expect(needs.apps).toEqual(['finance', 'collaboration']);
    expect(needs.records).toEqual(['Invoice', 'Task']);
  });

  it('lists what a step needs and the template leaves empty, only while it applies', () => {
    expect(templateNeeds(overdue, CATALOG).toFillIn).toEqual(['Role']);
    const byPerson = template('Ask one person', [
      step('action', {
        actionType: 'request_approval',
        params: { title: 'Fine?', approverType: 'user', approverUserId: '' },
      }),
    ]);
    expect(templateNeeds(byPerson, CATALOG).toFillIn).toEqual(['Person']);
  });

  it('reads the records its steps work on, and not one that a step before it decides', () => {
    const restock = template('Restock', [
      step('trigger', { event: 'cron.daily' }),
      step('action', { actionType: 'find_record', params: { entityType: 'product' } }),
      step('action', { actionType: 'update_record', params: { entityType: '{{entity.type}}' } }),
    ]);
    expect(templateNeeds(restock, CATALOG)).toMatchObject({
      app: 'catalog',
      apps: ['catalog'],
      records: ['Product'],
    });
  });

  it('is listed under the app its tags name', () => {
    const tagged = template('Close the till', overdue.steps, { tags: ['money', 'pos'] });
    expect(templateNeeds(tagged, CATALOG).app).toBe('pos');
  });
});

describe('appsOff', () => {
  it('names the apps a template needs that are off', () => {
    const till = template('Till report', [step('trigger', { event: 'pos.session.closed' })]);
    expect(appsOff(templateNeeds(till, CATALOG), CATALOG.modules)).toEqual(['pos']);
    expect(appsOff(templateNeeds(overdue, CATALOG), CATALOG.modules)).toEqual([]);
  });

  it('hides nothing while nobody knows which apps are on', () => {
    const till = template('Till report', [step('trigger', { event: 'pos.session.closed' })]);
    expect(appsOff(templateNeeds(till, undefined), undefined)).toEqual([]);
  });
});

describe('filterTemplates', () => {
  const all = listed(
    { ...overdue, tags: ['collections'] },
    template('Welcome a customer', [], { source: 'company', description: 'Send a hello email' }),
    template('From the library', [], { source: 'platform' }),
  );
  const names = (query: string, source: 'all' | 'builtin' | 'library' | 'own') =>
    filterTemplates(all, query, source, title).map((one) => one.template.name);

  it('finds a template by its name, its words, its app and its records', () => {
    expect(names('COLLECTIONS chase', 'all')).toEqual(['Chase overdue invoices']);
    expect(names('finance', 'all')).toEqual(['Chase overdue invoices']);
    expect(names('invoice', 'all')).toEqual(['Chase overdue invoices']);
    expect(names('email welcome', 'all')).toEqual(['Welcome a customer']);
  });

  it('narrows to where the templates come from', () => {
    expect(names('', 'builtin')).toEqual(['Chase overdue invoices']);
    expect(names('', 'library')).toEqual(['From the library']);
    expect(names('', 'own')).toEqual(['Welcome a customer']);
    expect(names('email', 'builtin')).toEqual([]);
  });
});

describe('groupTemplates', () => {
  it('puts the templates under their app, the apps by name and those for any app last', () => {
    const plain = (id: string, source: TemplateSource = 'builtin') => template(id, [], { source });
    const restock = template('Restock', [
      step('action', { actionType: 'find_record', params: { entityType: 'Product' } }),
    ]);
    const remind = template('Remind', [
      step('action', { actionType: 'create_task', params: { title: 'Call' } }),
    ]);
    expect(
      groupTemplates(listed(plain('Say hello'), remind, overdue, restock), title).map((group) => [
        group.app,
        group.title,
        group.templates.map((one) => one.template.name),
      ]),
    ).toEqual([
      ['catalog', 'Catalog', ['Restock']],
      ['finance', 'Finance', ['Chase overdue invoices']],
      ['collaboration', 'Teamwork', ['Remind']],
      ['', 'For any app', ['Say hello']],
    ]);
  });
});
