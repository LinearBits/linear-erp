// @vitest-environment happy-dom
import { cleanup, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  answers,
  button,
  entry,
  openWorkspace,
  ORDER_GUIDE,
  press,
  refuse,
  sent,
  show,
  stored,
  toast,
  type,
  writes,
} from './ruleServer.testkit';
import LogicStudioPage from './LogicStudioPage';

const ORDERS = 'record.salesorder.create';
const PATH = '/erp/workflow/logic-studio';
const open = (tab = 'revisions') =>
  show(PATH, <LogicStudioPage />, `${PATH}?rule=${ORDERS}&tab=${tab}`);

const table = (limit: string) =>
  stored(
    't1',
    'Large orders',
    ['total'],
    ['allowed', 'message'],
    [[limit, 'false', '"Ask the manager"']],
  );
const version = (number: number, status: string, limit: string, over = {}) => ({
  id: `r${number}`,
  revisionNumber: number,
  status,
  changeSummary: `Limit ${number}`,
  submittedById: 'mona',
  createdAt: `2026-12-${10 + number}T10:00:00Z`,
  content: { tables: [table(limit)] },
  ...over,
});
const versions = () =>
  within(screen.getByRole('list', { name: 'Versions' })).getAllByRole('listitem');

let rule: Record<string, unknown>;

beforeEach(() => {
  openWorkspace();
  rule = {
    key: ORDERS,
    source: 'company_override',
    tables: [table('> 2000')],
    publishedRevisionId: 'r3',
    hasUnpublishedChanges: false,
  };
  answers({
    'GET /logic/catalog': () => ({
      entries: [
        entry(ORDERS, 'Large orders', {
          source: 'company_override',
          hook: { when: 'When a sales order is created' },
        }),
      ],
    }),
    [`GET /logic/${ORDERS}`]: () => rule,
    [`GET /logic/${ORDERS}/guide`]: () => ORDER_GUIDE,
    [`GET /logic/${ORDERS}/revisions`]: () => ({
      revisions: [
        version(3, 'published', '> 2000', { approvedById: 'omar', approvedByName: 'Omar Said' }),
        version(2, 'rejected', '> 10', {
          changeSummary: '',
          submittedByName: 'Lina Haddad',
          rejectedById: 'omar',
          rejectedByName: 'Omar Said',
          rejectionReason: 'Too low',
        }),
        version(1, 'superseded', '> 1000'),
      ],
    }),
  });
});
afterEach(cleanup);

describe('the versions of a rule', () => {
  it('says who sent each and who decided, and what it changed against the one before it', async () => {
    await open();
    const [live, sentBack] = versions();
    expect(live?.textContent).toContain('Published');
    expect(live?.textContent).toContain('Limit 3 · by Mona Adel · approved by Omar Said');
    expect(sentBack?.textContent).toContain('By Lina Haddad · sent back by Omar Said');
    expect(sentBack?.textContent).toContain('“Too low”');
    await press('What version 3 changed');
    const sheet = screen.getByRole('dialog', { name: 'What version 3 changed' });
    const changes = within(sheet).getByRole('list', { name: 'What changes' });
    expect(changes.textContent).toContain('Total is more than 10');
    expect(changes.textContent).toContain('Total is more than 2,000');
  });

  // The draft is what somebody wrote: it is not replaced without a word.
  it('puts an earlier version into the editor after asking, in place of what was there', async () => {
    const restore = `POST /logic/${ORDERS}/revisions/r1/restore-draft`;
    answers({
      [restore]: () => {
        rule = {
          ...rule,
          tables: [{ ...table('> 1000'), version: 2 }],
          hasUnpublishedChanges: true,
        };
        return {};
      },
    });
    await open('tables');
    type('Row 1 Total value', '7777');
    await press('Versions');
    await press('Write on from version 1');
    const ask = screen.getByRole('alertdialog');
    expect(ask.textContent).toContain('It takes the place of what you wrote for this rule');
    expect(writes()).toEqual([]);
    await press('Write on from it', ask);
    expect(writes()).toEqual([restore]);
    await press('The rule');
    expect(screen.getByLabelText<HTMLInputElement>('Row 1 Total value').value).toBe('1000');
  });

  it('puts only a version that decided before back into use', async () => {
    const back = `POST /logic/${ORDERS}/revisions/r1/request-live-restore`;
    answers({ [back]: () => ({}) });
    await open();
    expect(button('Put version 3 back into use')).toBeNull();
    expect(button('Put version 2 back into use')).toBeNull();
    await press('Put version 1 back into use');
    await press('Put it back', screen.getByRole('alertdialog'));
    expect(writes()).toEqual([back]);
    expect(sent(back)).toEqual({ changeSummary: 'Back to version 1' });
    expect(toast).toHaveBeenLastCalledWith('Version 1 decides again.', 'success');
  });

  it('leaves somebody who may only look with looking', async () => {
    refuse('workflowlogic:edit', 'workflowlogic:publish');
    await open();
    expect(button('What version 3 changed')).toBeTruthy();
    expect(button(/^Write on from/)).toBeNull();
    expect(button(/back into use$/)).toBeNull();
  });
});
