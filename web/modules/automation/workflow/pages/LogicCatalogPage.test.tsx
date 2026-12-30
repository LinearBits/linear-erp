// @vitest-environment happy-dom
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import {
  address,
  answers,
  button,
  carried,
  changedElsewhere,
  choose,
  entry,
  fails,
  openWorkspace,
  PLACES,
  press,
  refuse,
  settled,
  show,
  type,
} from './ruleServer.testkit';
import LogicCatalogPage from './LogicCatalogPage';

const PATH = '/erp/workflow/logic';
const open = (query = '') => show(PATH, <LogicCatalogPage />, `${PATH}${query}`);

const RULES = [
  entry('sales.credit_check', 'Credit check', {
    description: 'Whether a customer may buy on credit',
  }),
  entry('pricing.resolve', 'Price of a line', { source: 'company_override', published: true }),
  entry('pos.refund', 'Refunds at the till', { module: 'pos', source: 'tenant_override' }),
  entry('record.salesorder.create', 'Large orders need a manager', {
    source: 'company_override',
    published: false,
    hasUnpublishedChanges: true,
    hook: { when: 'When a sales order is created', entity: 'SalesOrder', moment: 'create' },
  }),
  entry('custom.carrier', 'Carrier by weight', {
    module: 'custom',
    source: 'company_override',
    published: true,
  }),
];

const list = (app: string) => screen.getByRole('list', { name: `${app}: rules` });
const row = (title: string) => {
  const found = screen.getByRole('link', { name: title }).closest('li');
  if (!found) throw new Error(`${title} is not in a list`);
  return found;
};
const titles = () =>
  screen
    .queryAllByRole('list', { name: /: rules$/ })
    .flatMap((each) => within(each).getAllByRole('link'))
    .map((link) => link.textContent);

beforeEach(() => {
  openWorkspace();
  answers({
    'GET /logic/catalog': () => ({ entries: RULES }),
    'GET /logic/places': () => PLACES,
  });
});
afterEach(() => {
  cleanup();
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
});

describe('the business rules of a company', () => {
  it('combines app and approval filters and clears both on an empty result', async () => {
    answers({
      'GET /logic/revisions/pending': () => [
        { id: 'r9', resourceId: 'sales.credit_check', revisionNumber: 4, content: {} },
      ],
    });
    await open('?app=pos');
    expect(titles()).toEqual(['Refunds at the till']);
    fireEvent.click(screen.getByRole('switch', { name: 'Awaiting approval' }));
    expect(titles()).toEqual([]);
    await press('Clear filters');
    expect(titles()).toHaveLength(RULES.length);
    fireEvent.click(screen.getByRole('switch', { name: 'Awaiting approval' }));
    expect(titles()).toEqual(['Credit check']);
  });

  it('clears rule data after a permission refusal on refresh', async () => {
    await open();
    answers({ 'GET /logic/catalog': fails('Access revoked', 403) });
    await changedElsewhere('logic');
    expect(titles()).toEqual([]);
    expect(screen.getByText('Could not load the business rules')).toBeTruthy();
  });

  it('lists them by app, each with when it is asked and whose version decides', async () => {
    await open();
    expect(within(list('Sales')).getAllByRole('listitem')).toHaveLength(3);
    expect(row('Credit check').textContent).toContain('Standard version');
    expect(row('Refunds at the till').textContent).toContain('The workspace’s version');
    expect(row('Price of a line').textContent).toContain('Your version');
    const own = row('Large orders need a manager').textContent;
    expect(own).toContain('When a sales order is created');
    expect(own).toContain('Off');
    expect(list('Tables of your own').textContent).toContain('Carrier by weight');
    expect(document.body.textContent).not.toContain('record.salesorder.create');
    expect(screen.getByRole('link', { name: 'Credit check' }).getAttribute('href')).toBe(
      '/erp/workflow/logic-studio?rule=sales.credit_check',
    );
  });

  it('says which only come with an example, until somebody publishes one', async () => {
    const tips = (over = {}) => ({
      entries: [entry('tips.guard_policy', 'Tips', { example: true, ...over })],
    });
    answers({ 'GET /logic/catalog': () => tips() });
    await open();
    expect(row('Tips').textContent).toContain('Only an example');
    answers({ 'GET /logic/catalog': () => tips({ source: 'company_override' }) });
    await changedElsewhere('logic');
    expect(row('Tips').textContent).toContain('Your version');
  });

  it('narrows them down to the company’s own, and by words', async () => {
    await open();
    await press(/^Yours/);
    expect(titles()).toEqual([
      'Large orders need a manager',
      'Price of a line',
      'Carrier by weight',
    ]);
    expect(address()).toBe(`${PATH}?show=own`);
    await press(/^All/);
    type('Search rules', 'credit');
    await settled();
    expect(titles()).toEqual(['Credit check']);
    type('Search rules', 'nothing like it');
    await settled();
    expect(titles()).toEqual([]);
    expect(screen.getByText(/nothing like it/)).toBeTruthy();
  });

  it('says which are switched off and which wait for a second person', async () => {
    answers({
      'GET /logic/catalog': () => ({
        entries: RULES.map((rule) =>
          rule.title === 'Price of a line'
            ? { ...rule, switch: { flag: 'pricing_rules', on: false, set: true } }
            : rule,
        ),
      }),
      'GET /logic/revisions/pending': () => [
        { id: 'r9', resourceId: 'sales.credit_check', revisionNumber: 4, content: {} },
      ],
    });
    await open();
    expect(row('Price of a line').textContent).toContain('Switched off');
    expect(row('Credit check').textContent).toContain('Waits for approval');
    expect(screen.getByText('1 change waits for approval')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'See what waits' }).getAttribute('href')).toBe(
      '/erp/workflow/logic-changes',
    );
  });

  it('never passes a failed read off as an empty list', async () => {
    answers({ 'GET /logic/catalog': fails('The server is away.') });
    await open();
    expect(screen.getByText('Could not load the business rules')).toBeTruthy();
    expect(screen.queryByText('No business rules')).toBeNull();
    answers({ 'GET /logic/catalog': () => ({ entries: [] }) });
    await press('Try again');
    expect(screen.getByText('No business rules')).toBeTruthy();
  });

  it('says it when only the waiting changes cannot be read', async () => {
    answers({ 'GET /logic/revisions/pending': fails('Away.') });
    await open();
    expect(screen.getByText(/the changes that wait for approval/)).toBeTruthy();
    expect(titles()).toHaveLength(RULES.length);
  });
});

describe('adding a rule from the list', () => {
  it('offers it only to who may write rules', async () => {
    refuse('workflowlogic:edit');
    await open('?new=record.customer.create');
    expect(button('Add a rule')).toBeNull();
    expect(button('New table for workflows')).toBeNull();
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getByText('Your role does not let you add rules')).toBeTruthy();
  });

  it('asks where, when and its name, then opens the editor with them', async () => {
    await open();
    await press('Add a rule');
    choose('What is it about?', /Sales order/);
    fireEvent.click(screen.getByRole('radio', { name: /^When a sales order is changed/ }));
    type(/What do you call it\?/, 'No changes after noon');
    await press('Write the rule');
    expect(address()).toBe('/erp/workflow/logic-studio?rule=record.salesorder.update');
    expect(carried()).toEqual({ newRule: { name: 'No changes after noon', shape: 'table' } });
  });

  it('opens with the place a link chose', async () => {
    await open('?new=record.customer.create');
    const sheet = screen.getByRole('dialog', { name: 'Add a rule' });
    expect(
      within(sheet).getByRole<HTMLInputElement>('combobox', { name: 'What is it about?' }).value,
    ).toBe('Customer');
    expect(within(sheet).getByText('When a customer is created')).toBeTruthy();
    type(/What do you call it\?/, 'Tax number');
    await press('Write the rule');
    expect(address()).toBe('/erp/workflow/logic-studio?rule=record.customer.create');
  });

  it('starts as a tree when the link asks for one', async () => {
    await open('?new=tree');
    choose('What is it about?', 'Sell membership');
    type(/What do you call it\?/, 'Members only');
    await press('Write the rule');
    expect(address()).toBe('/erp/workflow/logic-studio?rule=action.sellMembership');
    expect(carried()).toEqual({ newRule: { name: 'Members only', shape: 'tree' } });
  });

  it('starts a table for workflows under a key made from its name', async () => {
    await open();
    await press('New table for workflows');
    type(/What do you call it\?/, 'Carrier');
    await press('Write the table');
    expect(address()).toBe('/erp/workflow/logic-studio?rule=custom.carrier_2');
    expect(carried()).toEqual({ newRule: { name: 'Carrier', shape: 'table' } });
  });

  it('leads an old link to one rule on to that rule', async () => {
    await open('?rule=pricing.resolve');
    expect(address()).toBe('/erp/workflow/logic-studio?rule=pricing.resolve');
  });
});
