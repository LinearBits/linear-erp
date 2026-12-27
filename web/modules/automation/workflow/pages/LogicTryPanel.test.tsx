// @vitest-environment happy-dom
import { cleanup, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  answers,
  button,
  choose,
  entry,
  fails,
  openWorkspace,
  ORDER_GUIDE,
  PLACES,
  press,
  refuse,
  sent,
  show,
  stored,
  type,
  writes,
} from './ruleServer.testkit';
import LogicStudioPage from './LogicStudioPage';

const PATH = '/erp/workflow/logic-studio';
const open = (query: string) => show(PATH, <LogicStudioPage />, `${PATH}${query}`);

const UPDATE = 'record.salesorder.update';
const SELL = 'action.sellMembership';
const CREDIT = 'sales.credit_check';
const TRY = `POST /logic/${UPDATE}/try`;

const own = (key: string, title: string, when: string) =>
  entry(key, title, { source: 'company_override', hook: { when } });
const rule = (key: string, table: unknown) => ({
  key,
  source: 'company_override',
  tables: [table],
  publishedRevisionId: 'r1',
});
const outcome = () => screen.getByRole('status', { name: 'What the rule said' });
const trace = (...matchedRules: string[]) => ({
  trace: [
    { nodeId: 'table', nodeName: 'Large orders', nodeType: 'decisionTableNode', matchedRules },
  ],
});

beforeEach(() => {
  openWorkspace();
  answers({
    'GET /logic/catalog': () => ({
      entries: [
        own(UPDATE, 'Large orders', 'When a sales order is changed'),
        own(SELL, 'Members only', 'Before “Sell membership”'),
        entry(CREDIT, 'Credit check'),
      ],
    }),
    'GET /logic/places': () => PLACES,
    [`GET /logic/${UPDATE}`]: () =>
      rule(
        UPDATE,
        stored(
          't1',
          'Large orders',
          ['total', 'customer.tier'],
          ['allowed', 'message'],
          [
            ['> 1000', '"standard"', 'false', '"Ask the manager"'],
            ['', '', 'true', '""'],
          ],
        ),
      ),
    [`GET /logic/${UPDATE}/guide`]: () => ORDER_GUIDE,
  });
});
afterEach(cleanup);

describe('trying a rule on a record', () => {
  it('lets somebody who may only look try the saved rule, without sending one', async () => {
    refuse('workflowlogic:edit');
    answers({
      [`POST /logic/${UPDATE}/try`]: () => ({
        answered: true,
        allowed: false,
        facts: {},
        ...trace('row1'),
      }),
    });
    await open(`?rule=${UPDATE}&tab=simulator`);
    type('Which sales order?', 'so-7');
    await press('Try it', screen.getByRole('region', { name: 'Try it on a sales order' }));
    expect(sent(`POST /logic/${UPDATE}/try`)).toEqual({ recordId: 'so-7', changes: {} });
    expect(outcome().textContent).toContain('Refused');
    expect(outcome().textContent).toContain('Row 1 decided.');
  });

  it('asks for the record by name, with only the fields the rule reads', async () => {
    await open(`?rule=${UPDATE}&tab=simulator`);
    expect(screen.getByRole('heading', { name: 'Try it on a sales order' })).toBeTruthy();
    expect(screen.getByLabelText('Total')).toBeTruthy();
    expect(screen.queryByLabelText('Priority')).toBeNull();
    // What the rule reads of the customer comes from the record.
    expect(screen.queryByLabelText('Tier')).toBeNull();
    await press('Try it', screen.getByRole('region', { name: 'Try it on a sales order' }));
    expect(screen.getByText('Choose a sales order to try the rule on.')).toBeTruthy();
    expect(writes()).toEqual([]);
  });

  it('tries what is in the editor, and says who is refused, why, and by which row', async () => {
    answers({
      [TRY]: () => ({
        answered: true,
        allowed: false,
        message: 'Ask the manager',
        facts: { total: 5000 },
        ...trace('row1'),
      }),
    });
    await open(`?rule=${UPDATE}`);
    type('Row 1 Total value', '2000');
    await press('Try it');
    type('Which sales order?', 'so-7');
    type('Total', '5000');
    await press('Try it', screen.getByRole('region', { name: 'Try it on a sales order' }));

    expect(writes()).toEqual([TRY]);
    expect(sent(TRY)).toMatchObject({ recordId: 'so-7', changes: { total: 5000 } });
    expect(JSON.stringify(sent(TRY)?.['content'])).toContain('> 2000');
    expect(outcome().textContent).toContain('Refused');
    expect(outcome().textContent).toContain('The person reads: “Ask the manager”');
    expect(outcome().textContent).toContain(
      'Row 1 decided. If Total is more than 2,000 and Customer: Tier is Standard',
    );
  });

  it('says which role may do it, and what would be filled in', async () => {
    answers({
      [TRY]: () => ({ answered: true, allowed: false, roles: ['manager'], facts: {}, trace: [] }),
    });
    await open(`?rule=${UPDATE}&tab=simulator`);
    type('Which sales order?', 'so-7');
    await press('Try it', screen.getByRole('region', { name: 'Try it on a sales order' }));
    expect(outcome().textContent).toContain('Only for Manager');

    answers({
      [TRY]: () => ({
        answered: true,
        allowed: true,
        fills: { priority: 'urgent' },
        facts: {},
        trace: [],
      }),
    });
    await press('Try it', screen.getByRole('region', { name: 'Try it on a sales order' }));
    expect(outcome().textContent).toContain('Allowed');
    const fills = within(outcome()).getByLabelText('What it fills in');
    expect(fills.textContent).toContain('Priority');
    expect(fills.textContent).toContain('Urgent');
  });

  it('says that nothing is against it when no row fits', async () => {
    answers({ [TRY]: () => ({ answered: false, allowed: true, facts: {}, trace: [] }) });
    await open(`?rule=${UPDATE}&tab=simulator`);
    type('Which sales order?', 'so-7');
    await press('Try it', screen.getByRole('region', { name: 'Try it on a sales order' }));
    expect(outcome().textContent).toContain('No row fits, so the rule has nothing against it.');
    expect(outcome().textContent).not.toContain('decided.');
  });

  it('says that an answer is out of date once the rule was changed', async () => {
    answers({ [TRY]: () => ({ answered: false, allowed: true, facts: {}, trace: [] }) });
    await open(`?rule=${UPDATE}&tab=simulator`);
    type('Which sales order?', 'so-7');
    await press('Try it', screen.getByRole('region', { name: 'Try it on a sales order' }));
    expect(outcome().textContent).not.toContain('was changed after this try');
    await press('The rule');
    type('Row 1 Total value', '2000');
    await press('Try it');
    expect(outcome().textContent).toContain('The rule was changed after this try.');
  });

  it('tells the rule a field somebody adds, and leaves one out again', async () => {
    answers({ [TRY]: () => ({ answered: false, allowed: true, facts: {}, trace: [] }) });
    await open(`?rule=${UPDATE}&tab=simulator`);
    const form = screen.getByRole('region', { name: 'Try it on a sales order' });
    type('Which sales order?', 'so-7');
    type('Total', '5000');
    choose('Change another field', 'Priority');
    type('Priority', 'urgent');
    await press('Try it', form);
    expect(sent(TRY)).toMatchObject({ changes: { total: 5000, priority: 'urgent' } });

    await press('Leave Total out');
    expect(document.activeElement).toBe(screen.getByLabelText('Total'));
    await press('Try it', form);
    expect(sent(TRY)?.['changes']).toEqual({ priority: 'urgent' });
  });

  it('lets somebody switch a record off that has no other status', async () => {
    const STATUS = 'record.product.status';
    answers({
      'GET /logic/catalog': () => ({
        entries: [own(STATUS, 'Keep it on', 'When the status of a product changes')],
      }),
      [`GET /logic/${STATUS}`]: () =>
        rule(STATUS, stored('t1', 'Keep it on', ['new_status'], ['allowed'], [['', 'false']])),
      [`GET /logic/${STATUS}/guide`]: () => ({
        statusField: 'is_active',
        reads: [
          {
            name: '',
            label: 'Product',
            record: 'Product',
            fields: [
              { name: 'name', label: 'Name', kind: 'text' },
              { name: 'is_active', label: 'Active', kind: 'yes_no' },
            ],
          },
          {
            name: '',
            label: 'The change',
            fields: [{ name: 'new_status', label: 'Status after', kind: 'text' }],
          },
        ],
        answers: ORDER_GUIDE.answers,
      }),
    });
    await open(`?rule=${STATUS}&tab=simulator`);
    expect(screen.getByLabelText('Active')).toBeTruthy();
    expect(screen.queryByLabelText('Name')).toBeNull();
  });

  it('says who can try it when the person may not open the record', async () => {
    answers({
      [`GET /logic/${UPDATE}/guide`]: () => ({
        ...ORDER_GUIDE,
        reads: ORDER_GUIDE.reads.filter((group) => group.name !== ''),
      }),
    });
    await open(`?rule=${UPDATE}&tab=simulator`);
    expect(screen.getByText('You cannot try this rule')).toBeTruthy();
    expect(screen.queryByRole('region', { name: /^Try it/ })).toBeNull();
  });

  it('keeps what was filled in when the try fails', async () => {
    answers({ [TRY]: fails('That sales order is not there any more.', 404) });
    await open(`?rule=${UPDATE}&tab=simulator`);
    type('Which sales order?', 'so-7');
    await press('Try it', screen.getByRole('region', { name: 'Try it on a sales order' }));
    expect(screen.getByText('That sales order is not there any more.')).toBeTruthy();
    expect(screen.getByLabelText<HTMLInputElement>('Which sales order?').value).toBe('so-7');
  });
});

describe('trying a rule on an action', () => {
  it('fills in what the action is asked for', async () => {
    answers({
      [`GET /logic/${SELL}`]: () =>
        rule(
          SELL,
          stored('t2', 'Members only', ['request.months'], ['allowed'], [['> 12', 'false']]),
        ),
      [`GET /logic/${SELL}/guide`]: () => ({
        reads: [
          {
            name: 'request',
            label: 'What was asked',
            record: 'Membership',
            fields: [{ name: 'months', label: 'Months', kind: 'number' }],
          },
        ],
        answers: ORDER_GUIDE.answers,
      }),
      [`POST /logic/${SELL}/try`]: () => ({
        answered: true,
        allowed: false,
        facts: {},
        trace: [],
      }),
    });
    await open(`?rule=${SELL}&tab=simulator`);
    // It sells a new one: there is none to start from.
    expect(screen.queryByLabelText(/^Start from/)).toBeNull();
    type('Months', '24');
    await press('Try it', screen.getByRole('region', { name: 'Try it' }));
    expect(sent(`POST /logic/${SELL}/try`)).toMatchObject({ request: { months: 24 } });
    expect(outcome().textContent).toContain('Refused');
  });
});

describe('trying a rule the ERP asks', () => {
  const EVALUATE = `POST /logic/${CREDIT}/decision-tables/evaluate`;

  beforeEach(() => {
    answers({
      [`GET /logic/${CREDIT}`]: () => ({
        key: CREDIT,
        title: 'Credit check',
        source: 'platform_default',
        tables: [
          stored(
            'standard',
            'Credit check',
            ['amount'],
            ['allowed'],
            [
              ['> 500', 'false'],
              ['', 'true'],
            ],
          ),
        ],
        inputSchema: {
          required: ['amount'],
          properties: {
            amount: { type: 'number', title: 'Amount', examples: [120] },
            is_member: { type: 'boolean', title: 'Member' },
          },
        },
        outputSchema: { properties: { allowed: { type: 'boolean', title: 'Allowed' } } },
      }),
      [EVALUATE]: () => ({ result: { allowed: false }, ...trace('row1') }),
    });
  });

  it('starts from an ordinary case of its own, and asks what runs without keeping it', async () => {
    await open(`?rule=${CREDIT}&tab=simulator`);
    expect(screen.getByLabelText<HTMLInputElement>('Amount').value).toBe('120');
    type('Amount', '900');
    await press('Try it', screen.getByRole('region', { name: 'Try it' }));
    expect(writes()).toEqual([EVALUATE]);
    expect(sent(EVALUATE)).toMatchObject({ input: { amount: 900 } });
    expect(outcome().textContent).toContain('Allowed');
    expect(outcome().textContent).toContain('No');
    expect(outcome().textContent).toContain('Row 1 decided.');
  });

  it('lets somebody who may only look try it as it is saved', async () => {
    const SIMULATE = `POST /logic/${CREDIT}/simulate`;
    refuse('workflowlogic:edit');
    answers({
      [SIMULATE]: () => ({
        fallbackUsed: false,
        output: { allowed: false },
        trace: { mode: 'table_only', decision_path: trace('row1').trace },
      }),
    });
    await open(`?rule=${CREDIT}&tab=simulator`);
    type('Amount', '');
    await press('Try it', screen.getByRole('region', { name: 'Try it' }));
    expect(screen.getByRole('alert').textContent).toContain(
      'Fill in Amount. The rule cannot be asked without it.',
    );
    expect(writes()).toEqual([]);
    type('Amount', '900');
    await press('Try it', screen.getByRole('region', { name: 'Try it' }));
    expect(writes()).toEqual([SIMULATE]);
    expect(sent(SIMULATE)).toMatchObject({ input: { amount: 900 } });
    expect(sent(SIMULATE)).not.toHaveProperty('content');
    expect(outcome().textContent).toContain('Row 1 decided.');
    expect(button('Ask the version in use')).toBeNull();
  });

  it('asks the version in use only after saying that it is no try', async () => {
    answers({ [`POST /logic/${CREDIT}/execute`]: () => ({ output: {} }) });
    await open(`?rule=${CREDIT}&tab=simulator`);
    await press('Ask the version in use');
    expect(writes()).toEqual([]);
    const ask = screen.getByRole('alertdialog');
    expect(ask.textContent).toContain('This is not a try.');
    await press('Run it', ask);
    expect(writes()).toEqual([`POST /logic/${CREDIT}/execute`]);
    expect(button('Ask the version in use')).toBeTruthy();
  });
});
