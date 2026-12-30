// @vitest-environment happy-dom
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  answers,
  button,
  callsOf,
  changedElsewhere,
  entry,
  fails,
  openWorkspace,
  ORDER_GUIDE,
  press,
  refuse,
  sent,
  settled,
  show,
  stored,
  toast,
  type,
  writes,
} from './ruleServer.testkit';
import LogicChangesPage from './LogicChangesPage';

const PATH = '/erp/workflow/logic-changes';
const open = () => show(PATH, <LogicChangesPage />);

const ORDERS = 'record.salesorder.create';
const table = (limit: string, message: string) =>
  stored('t1', 'Large orders', ['total'], ['allowed', 'message'], [[limit, 'false', message]]);
const waiting = (over: Readonly<Record<string, unknown>> = {}) => ({
  id: 'r2',
  resourceId: ORDERS,
  revisionNumber: 2,
  status: 'pending_approval',
  changeSummary: 'From two thousand on',
  submittedById: 'mona',
  submittedAt: '2026-12-26T10:00:00Z',
  content: { tables: [table('> 2000', '"Ask the manager"')] },
  ...over,
});
const firstOf = (list: string) => {
  const [first] = within(screen.getByRole('list', { name: list })).getAllByRole('listitem');
  if (!first) throw new Error('No change waits');
  return first;
};
const change = () => firstOf('Business rules that wait for approval');
const version = () => firstOf('Workflows that wait for approval');

const flow = (limit: number) => ({
  name: 'Chase invoices',
  description: '',
  nodes: [
    { id: 'start', type: 'receive-manual-trigger', name: 'Start', inputs: [] },
    {
      id: 'large',
      type: 'erp-condition',
      name: 'Is it large?',
      inputs: [
        { name: 'field', value: 'balance_due' },
        { name: 'operator', value: 'gt' },
        { name: 'value', value: limit },
      ],
    },
  ],
  edges: [{ id: 'e1', source: 'start', target: 'large' }],
});
const waitingVersion = (over: Readonly<Record<string, unknown>> = {}) => ({
  id: 'v4',
  resourceId: 'w1',
  revisionNumber: 4,
  status: 'pending_approval',
  changeSummary: 'Only the large ones',
  submittedById: 'mona',
  submittedByName: 'Mona Adel',
  createdAt: '2026-12-26T10:00:00Z',
  content: flow(700),
  ...over,
});

let pending: readonly unknown[];
let versions: readonly unknown[];

beforeEach(() => {
  openWorkspace();
  pending = [waiting()];
  versions = [];
  answers({
    'GET /logic/catalog': () => ({
      entries: [
        entry(ORDERS, 'Large orders', {
          source: 'company_override',
          hook: { when: 'When a sales order is created', entity: 'SalesOrder' },
        }),
      ],
    }),
    'GET /logic/revisions/pending': () => pending,
    'GET /workflows/revisions/pending': () => ({ revisions: versions }),
    'GET /workflows/w1/revisions': () => ({
      revisions: [
        waitingVersion(),
        { id: 'v3', revisionNumber: 3, status: 'published', content: flow(600) },
      ],
    }),
    'GET /logic/approval-gate': () => ({ enabled: true, canChange: false }),
    [`GET /logic/${ORDERS}`]: () => ({
      key: ORDERS,
      source: 'company_override',
      tables: [table('> 1000', '"Ask the manager"')],
      publishedRevisionId: 'r1',
      pendingRevisionId: 'r2',
      hasUnpublishedChanges: false,
    }),
    [`GET /logic/${ORDERS}/guide`]: () => ORDER_GUIDE,
  });
});
afterEach(cleanup);

describe('the changes that wait for a second person', () => {
  it('filters by sender and summary and moves the oldest submission to the top', async () => {
    pending = [
      waiting(),
      waiting({ id: 'r3', changeSummary: 'Seasonal limit', submittedAt: '2026-12-20T10:00:00Z' }),
    ];
    await open();
    fireEvent.click(screen.getByRole('switch', { name: 'Oldest first' }));
    expect(change().textContent).toContain('Seasonal limit');
    fireEvent.change(screen.getByLabelText('Search changes'), { target: { value: 'thousand' } });
    expect(change().textContent).toContain('From two thousand on');
    fireEvent.change(screen.getByLabelText('Submitted by'), { target: { value: 'mine' } });
    expect(screen.getByText('No matching changes')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(change().textContent).toContain('Seasonal limit');
  });

  it('says what each is, who sent it, and what would change', async () => {
    await open();
    const item = change();
    expect(within(item).getByRole('link', { name: 'Large orders' })).toBeTruthy();
    expect(item.textContent).toContain('When a sales order is created');
    expect(item.textContent).toContain('Mona Adel sent it');
    expect(item.textContent).toContain('“From two thousand on”');
    const changes = within(item).getByRole('list', { name: 'What changes' });
    expect(changes.textContent).toContain('Total is more than 1,000');
    expect(changes.textContent).toContain('Total is more than 2,000');
  });

  it('shows the whole rule where nothing decides yet', async () => {
    answers({
      [`GET /logic/${ORDERS}`]: () => ({
        key: ORDERS,
        source: 'company_override',
        tables: [table('> 2000', '"Ask the manager"')],
        publishedRevisionId: '',
        pendingRevisionId: 'r2',
        hasUnpublishedChanges: true,
      }),
    });
    await open();
    expect(change().textContent).toContain('Nothing decides here yet. This is the whole rule:');
    expect(change().textContent).toContain('Total is more than 2,000');
  });

  it('shows the whole rule where all there is besides is an example', async () => {
    const TIPS = 'tips.guard_policy';
    const tips = (id: string, limit: string) =>
      stored(id, 'Tips', ['tip_pct'], ['allowed'], [[limit, 'false']]);
    pending = [waiting({ resourceId: TIPS, content: { tables: [tips('t1', '> 40')] } })];
    const rule = {
      key: TIPS,
      example: true,
      inputSchema: { properties: { tip_pct: { type: 'number', title: 'Tip in percent' } } },
      outputSchema: { properties: { allowed: { type: 'boolean', title: 'Allowed' } } },
      publishedRevisionId: '',
    };
    answers({
      [`GET /logic/${TIPS}`]: () => ({
        ...rule,
        source: 'company_override',
        tables: [tips('t1', '> 40')],
        pendingRevisionId: 'r2',
        hasUnpublishedChanges: true,
      }),
      [`GET /logic/${TIPS}/platform-default`]: () => ({
        ...rule,
        source: 'platform_default',
        tables: [tips('platform-tips', '> 30')],
      }),
    });
    await open();
    expect(change().textContent).toContain('Nothing decides here yet. This is the whole rule:');
    expect(change().textContent).toContain('Tip in percent is more than 40');
    expect(change().textContent).not.toContain('30');
  });

  it('follows what somebody else does with a change', async () => {
    await open();
    await changedElsewhere('workflow');
    expect(callsOf('GET /logic/revisions/pending')).toBe(1);
    pending = [];
    await changedElsewhere('logic');
    expect(screen.getByText('Nothing waits for approval')).toBeTruthy();
  });

  it('is approved after a question, and leaves the list', async () => {
    answers({
      [`POST /logic/${ORDERS}/revisions/r2/approve`]: () => {
        pending = [];
        return {};
      },
    });
    await open();
    await press('Approve the change of Large orders');
    expect(writes()).toEqual([]);
    await press('Approve', screen.getByRole('alertdialog'));
    expect(writes()).toEqual([`POST /logic/${ORDERS}/revisions/r2/approve`]);
    expect(toast).toHaveBeenLastCalledWith(
      'Approved. It decides from now on, everywhere the rule is asked.',
      'success',
    );
    expect(screen.getByText('Nothing waits for approval')).toBeTruthy();
  });

  it('moves on to the next change once one is decided', async () => {
    const other = waiting({ id: 'r3', changeSummary: 'And for the season' });
    pending = [waiting(), other];
    answers({
      [`POST /logic/${ORDERS}/revisions/r2/approve`]: () => {
        pending = [other];
        return {};
      },
    });
    await open();
    const first = within(change()).getByRole('button', { name: /^Approve/ });
    act(() => first.focus());
    fireEvent.click(first);
    await press('Approve', screen.getByRole('alertdialog'));
    expect(change().textContent).toContain('And for the season');
    expect(change().contains(document.activeElement)).toBe(true);
  });

  it('goes back with the reason', async () => {
    const reject = `POST /logic/${ORDERS}/revisions/r2/reject`;
    answers({ [reject]: () => ({}) });
    await open();
    await press('Send the change of Large orders back');
    type(/Why does it go back\?/, 'Too low for the season');
    await press('Send it back');
    expect(sent(reject)).toEqual({ reason: 'Too low for the season' });
  });

  it('is taken back by who sent it, who cannot approve it', async () => {
    const withdraw = `POST /logic/${ORDERS}/revisions/r2/withdraw`;
    pending = [waiting({ submittedById: 'me' })];
    answers({ [withdraw]: () => ({}) });
    await open();
    expect(change().textContent).toContain('You sent it');
    expect(button(/^Approve/)).toBeNull();
    expect(button(/^Send .* back$/)).toBeNull();
    await press('Take it back');
    await press('Take it back', screen.getByRole('alertdialog'));
    expect(writes()).toEqual([withdraw]);
  });

  it('offers nothing to somebody whose role may not approve', async () => {
    refuse('workflowlogic:approve', 'config_revision:approve');
    await open();
    expect(button(/^Approve/)).toBeNull();
    expect(change().textContent).toContain('whose role may approve business rules, decides on it');
  });

  it('says why the server refused, and keeps the change', async () => {
    answers({ [`POST /logic/${ORDERS}/revisions/r2/approve`]: fails('forbidden', 403) });
    await open();
    await press('Approve the change of Large orders');
    await press('Approve', screen.getByRole('alertdialog'));
    expect(toast.mock.calls.at(-1)?.[0]).toMatch(/^You cannot decide on this change\./);
    expect(change()).toBeTruthy();
  });

  it('never passes a failed read off as nothing waiting', async () => {
    answers({ 'GET /logic/revisions/pending': fails('The server is away.') });
    await open();
    expect(
      screen.getByText('Could not load the changes of business rules that wait.'),
    ).toBeTruthy();
    expect(screen.queryByText('Nothing waits for approval')).toBeNull();
  });
});

describe('the workflow versions that wait for a second person', () => {
  const APPROVE = 'POST /workflows/w1/revisions/v4/approve';
  beforeEach(() => {
    pending = [];
    versions = [waitingVersion()];
  });

  it('stand beside the rules, with who sent each and what it would change', async () => {
    pending = [waiting()];
    await open();
    expect(change()).toBeTruthy();
    const item = version();
    expect(within(item).getByRole('link', { name: 'Chase invoices' }).getAttribute('href')).toBe(
      '/erp/workflow/canvas/w1?versions=1',
    );
    expect(item.textContent).toContain('Version 4 · Mona Adel sent it');
    expect(item.textContent).toContain('“Only the large ones”');
    const changes = within(item).getByRole('list', { name: 'What would change' });
    expect(changes.textContent).toContain('Was: Balance due is more than 600');
    expect(changes.textContent).toContain('Becomes: Balance due is more than 700');
  });

  it('are approved after a question, and leave the list', async () => {
    answers({
      [APPROVE]: () => {
        versions = [];
        return { id: 'w1', name: 'Chase invoices', enabled: true, nodes: [], edges: [] };
      },
    });
    await open();
    await press('Approve the version of Chase invoices');
    expect(writes()).toEqual([]);
    await press(
      'Approve',
      screen.getByRole('alertdialog', { name: 'Approve version 4 of Chase invoices?' }),
    );
    expect(writes()).toEqual([APPROVE]);
    expect(toast).toHaveBeenLastCalledWith(
      'Version 4 of Chase invoices is approved and is the one that runs.',
      'success',
    );
    expect(screen.getByText('Nothing waits for approval')).toBeTruthy();
  });

  it('say when the approved workflow is turned off', async () => {
    answers({
      [APPROVE]: () => ({ id: 'w1', name: 'Chase', enabled: false, nodes: [], edges: [] }),
    });
    await open();
    await press('Approve the version of Chase invoices');
    await press('Approve', screen.getByRole('alertdialog'));
    expect(toast).toHaveBeenLastCalledWith(
      'Version 4 of Chase invoices is approved. It runs once the workflow is turned on.',
      'success',
    );
  });

  it('go back with the reason', async () => {
    const reject = 'POST /workflows/w1/revisions/v4/reject';
    answers({ [reject]: () => ({}) });
    await open();
    await press('Send the version of Chase invoices back');
    type(/Why it goes back/, 'Too many');
    await press('Send it back');
    expect(sent(reject)).toEqual({ reason: 'Too many' });
  });

  it('are taken back by who sent them, who cannot approve them', async () => {
    const withdraw = 'POST /workflows/w1/revisions/v4/withdraw';
    answers({ [withdraw]: () => ({}) });
    versions = [waitingVersion({ submittedById: 'me' })];
    await open();
    expect(version().textContent).toContain('You sent it');
    expect(button(/^Approve/)).toBeNull();
    await press('Take the version of Chase invoices back');
    await press('Take it back', screen.getByRole('alertdialog'));
    expect(writes()).toEqual([withdraw]);
  });

  it('offer no decision without the right to change workflows', async () => {
    refuse('workflows:edit');
    await open();
    expect(button(/^Approve/)).toBeNull();
    expect(version().textContent).toContain('edit workflows, decides on it');
  });

  it('are not asked for without the right to see workflows', async () => {
    refuse('workflows:view');
    await open();
    expect(callsOf('GET /workflows/revisions/pending')).toBe(0);
    expect(screen.getByText('Nothing waits for approval')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'All workflows' })).toBeNull();
  });

  it('follow what somebody else does with them', async () => {
    await open();
    versions = [];
    await changedElsewhere('workflow');
    expect(screen.getByText('Nothing waits for approval')).toBeTruthy();
  });

  it('are never passed off as none after a failed read', async () => {
    answers({ 'GET /workflows/revisions/pending': fails('The server is away.') });
    await open();
    expect(screen.getByText('Could not load the workflow versions that wait.')).toBeTruthy();
    expect(screen.queryByText('Nothing waits for approval')).toBeNull();
  });
});

describe('who has to approve', () => {
  const setting = () =>
    screen.queryByRole('switch', { name: /^Have a second person approve every change of a rule/ });

  it('is a switch only for who may set it', async () => {
    await open();
    expect(setting()).toBeNull();
    expect(screen.getByRole('region', { name: 'Who approves' }).textContent).toContain(
      'A second person approves every change of a rule or workflow before it takes effect.',
    );
  });

  it('is changed there, and what it means for an empty list is said', async () => {
    pending = [];
    let enabled = false;
    answers({
      'GET /logic/approval-gate': () => ({ enabled, canChange: true }),
      'PUT /logic/approval-gate': (body) => {
        enabled = body['enabled'] === true;
        return {};
      },
    });
    await open();
    expect(document.body.textContent).toContain('Your company does not ask a second person');
    fireEvent.click(setting()!);
    await settled();
    expect(sent('PUT /logic/approval-gate')).toEqual({ enabled: true });
    expect(setting()?.getAttribute('aria-checked')).toBe('true');
  });
});
