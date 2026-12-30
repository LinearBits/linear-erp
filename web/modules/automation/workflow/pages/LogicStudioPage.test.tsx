// @vitest-environment happy-dom
import { cleanup, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  address,
  answers,
  button,
  changedElsewhere,
  entry,
  fails,
  press,
  sent,
  type,
  writes,
} from './ruleServer.testkit';
import {
  cell,
  CREDIT,
  CREDIT_RULE,
  creditTable,
  keepTwoRules,
  kept,
  lastToast,
  openRule,
  ORDER_RULE,
  ORDERS,
  orderTable,
  PATH,
  region,
  said,
} from './rulePage.testkit';

beforeEach(keepTwoRules);
afterEach(cleanup);

const NEW_RULE = { newRule: { name: 'Large orders', shape: 'table' } };

describe('a rule that comes with the ERP', () => {
  it('copies the rule key and sample input and opens its filtered review queue', async () => {
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    try {
      await openRule(`?rule=${CREDIT}`);
      await press('Copy rule key');
      expect(write).toHaveBeenCalledWith(CREDIT);
      await press('Copy sample input');
      expect(Object.keys(JSON.parse(write.mock.calls.at(-1)![0]))).toContain('amount');
      const link = screen.getByRole('link', { name: 'Review changes for this rule' });
      expect(
        new URL(link.getAttribute('href')!, window.location.origin).searchParams.get('q'),
      ).toBe(CREDIT);
    } finally {
      write.mockRestore();
    }
  });

  it('reads out what runs now, and changes a copy of it', async () => {
    answers({
      [`POST /logic/${CREDIT}/decision-tables`]: () => {
        kept.credit = {
          ...CREDIT_RULE,
          source: 'company_override',
          tables: [creditTable('t9')],
          hasUnpublishedChanges: true,
        };
        return { id: 't9', version: 1 };
      },
      [`GET /logic/${CREDIT}/platform-default`]: () => CREDIT_RULE,
    });
    await openRule(`?rule=${CREDIT}`);
    const now = region('This is what runs now');
    expect(now.textContent).toContain(
      'If Amount of the sale is more than 500 and Customer tier is Standard',
    );
    expect(now.textContent).toContain('Ask the office first');
    expect(screen.queryByRole('button', { name: /^New/ })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull();

    await press('Change it');
    expect(cell('Row 1 Amount of the sale value').value).toBe('500');
    expect(cell('Row 1 Customer tier value').value).toBe('standard');
    expect(cell('Row 1 Amount of the sale operator')).toBe(document.activeElement);
    expect(writes()).toEqual([]);

    type('Row 1 Amount of the sale value', '800');
    await press('Save');
    expect(writes()).toEqual([`POST /logic/${CREDIT}/decision-tables`]);
    expect(JSON.stringify(sent(`POST /logic/${CREDIT}/decision-tables`))).toContain('> 800');
    expect(lastToast()).toEqual([
      'Saved as a draft. It decides nothing until you publish it.',
      'success',
    ]);
    // It stays in the editor, and what runs is still the version of the ERP.
    expect(cell('Row 1 Amount of the sale value').value).toBe('800');
    expect(screen.getByText('This is what runs now')).toBeTruthy();
  });

  it('says that the version of the ERP is an example where the ERP does not act on it', async () => {
    const TIPS = 'tips.guard_policy';
    answers({
      'GET /logic/catalog': () => ({ entries: [entry(TIPS, 'Tips', { example: true })] }),
      [`GET /logic/${TIPS}`]: () => ({ ...CREDIT_RULE, key: TIPS, example: true }),
      [`GET /logic/${TIPS}/executions`]: () => ({ executions: [] }),
    });
    await openRule(`?rule=${TIPS}`);
    expect(screen.getByText('Only an example')).toBeTruthy();
    expect(said(/^Nothing here decides yet\. The standard version is an example/)).toBe(true);
    expect(screen.queryByText('This is what runs now')).toBeNull();
    await press('What it decided');
    expect(said(/What the example answered changed nothing\.$/)).toBe(true);
    await press('The rule');
    await press('Change it', region('An example to start from'));
    expect(screen.queryByRole('region', { name: 'An example to start from' })).toBeNull();
    expect(screen.getByText('An example to start from')).toBeTruthy();
  });

  it('shows a table no step reads as not used, with the way out', async () => {
    kept.credit = {
      ...CREDIT_RULE,
      source: 'company_override',
      tables: [creditTable('old'), creditTable('t9')],
      graph: { nodes: [{ id: 's', type: 'decision-table', metadata: { tableId: 't9' } }] },
      publishedRevisionId: 'r1',
      hasUnpublishedChanges: true,
    };
    answers({
      [`GET /logic/${CREDIT}/revisions`]: () => ({ revisions: [] }),
      'DELETE /decision-tables/old': () => {
        kept.credit = { ...kept.credit, tables: [creditTable('t9')] };
        return {};
      },
    });
    await openRule(`?rule=${CREDIT}`);
    const unused = region(/^Not used by the rule/);
    await press('Delete Credit check', unused);
    await press('Delete the table', screen.getByRole('alertdialog'));
    expect(writes()).toEqual(['DELETE /decision-tables/old']);
    expect(screen.queryByRole('region', { name: /^Not used by the rule/ })).toBeNull();
    expect(document.activeElement).not.toBe(document.body);
  });

  it('goes back to the version of the ERP, and keeps what was written', async () => {
    kept.credit = {
      ...CREDIT_RULE,
      source: 'company_override',
      tables: [creditTable('t9')],
      publishedRevisionId: 'r1',
    };
    answers({ [`POST /logic/${CREDIT}/unpublish`]: () => ({}) });
    await openRule(`?rule=${CREDIT}`);
    await press('Stop using your version');
    const ask = screen.getByRole('alertdialog');
    expect(ask.textContent).toContain('What you wrote is kept as a draft');
    await press('Stop using it', ask);
    expect(writes()).toEqual([`POST /logic/${CREDIT}/unpublish`]);
  });

  it('decides as it came once the draft is deleted', async () => {
    kept.credit = {
      ...CREDIT_RULE,
      source: 'company_override',
      tables: [creditTable('t9', [['> 900', '', 'false', '""']])],
      hasUnpublishedChanges: true,
    };
    answers({
      [`GET /logic/${CREDIT}/platform-default`]: () => CREDIT_RULE,
      [`POST /logic/${CREDIT}/reset`]: () => {
        kept.credit = CREDIT_RULE;
        return CREDIT_RULE;
      },
    });
    await openRule(`?rule=${CREDIT}`);
    expect(cell('Row 1 Amount of the sale value').value).toBe('900');
    type('Row 1 Amount of the sale value', '950');
    await press('Delete your draft');
    const ask = screen.getByRole('alertdialog');
    expect(ask.textContent).toContain('It is not in use, so nothing decides differently.');
    await press('Delete the draft', ask);
    expect(writes()).toEqual([`POST /logic/${CREDIT}/reset`]);
    expect(lastToast()).toEqual(['Your draft was deleted.', 'success']);
    expect(region('This is what runs now').textContent).toContain('is more than 500');
    expect(button('Delete your draft')).toBeNull();
    expect(document.activeElement).not.toBe(document.body);
  });

  it('says that an approval chain comes before the routing of approvals', async () => {
    answers({
      'GET /logic/approval.route': () => ({
        ...CREDIT_RULE,
        key: 'approval.route',
        title: 'Approval routing',
      }),
      'GET /logic/catalog': () => ({
        entries: [entry('approval.route', 'Approval routing', { module: 'system' })],
      }),
    });
    await openRule('?rule=approval.route');
    expect(screen.getByText('An approval chain comes before this rule')).toBeTruthy();
    expect(
      screen.getByRole('link', { name: 'See the approval chains' }).getAttribute('href'),
    ).toContain('approval-chains');
    cleanup();
    await openRule(`?rule=${CREDIT}`);
    expect(screen.queryByText('An approval chain comes before this rule')).toBeNull();
  });
});

describe('a rule of the company’s own', () => {
  it('opens a new one with its name and first columns, and stores nothing by itself', async () => {
    kept.orders = null;
    answers({
      [`POST /logic/${ORDERS}/decision-tables`]: () => {
        kept.orders = { ...ORDER_RULE, publishedRevisionId: '', hasUnpublishedChanges: true };
        return { id: 't1', version: 1 };
      },
    });
    await openRule(`?rule=${ORDERS}`, NEW_RULE);
    expect(screen.getByRole('heading', { name: 'Large orders' })).toBeTruthy();
    expect(said(/^When a sales order is created$/)).toBe(true);
    expect(screen.getByRole('columnheader', { name: /Total/ })).toBeTruthy();
    expect(screen.getByRole('columnheader', { name: /Message when refused/ })).toBeTruthy();
    expect(writes()).toEqual([]);

    type('Row 1 Total value', '1000');
    type('Row 1 output Message when refused', 'Ask the manager');
    await press('Save');
    expect(sent(`POST /logic/${ORDERS}/decision-tables`)).toMatchObject({ name: 'Large orders' });
    expect(JSON.stringify(sent(`POST /logic/${ORDERS}/decision-tables`))).toContain(
      String.raw`\"Ask the manager\"`,
    );
  });

  it('starts from the first columns when the link carried no name', async () => {
    kept.orders = null;
    await openRule(`?rule=${ORDERS}`);
    expect(screen.getByText('This rule says nothing yet')).toBeTruthy();
    await press('Write the rule');
    expect(screen.getByRole('columnheader', { name: /Total/ })).toBeTruthy();
  });

  it('is turned off, and on again by publishing it', async () => {
    answers({
      [`POST /logic/${ORDERS}/unpublish`]: () => {
        kept.orders = { ...ORDER_RULE, publishedRevisionId: '' };
        return {};
      },
      [`POST /logic/${ORDERS}/publish`]: () => {
        kept.orders = { ...ORDER_RULE, publishedRevisionId: 'r2' };
        return { revision: { id: 'r2', status: 'published' } };
      },
    });
    await openRule(`?rule=${ORDERS}`);
    expect(screen.getByText('On')).toBeTruthy();
    await press('Turn it off');
    await press('Turn it off', screen.getByRole('alertdialog'));
    expect(lastToast()?.[0]).toBe('The rule is off and decides nothing. What you wrote is kept.');
    expect(screen.getByText('Off')).toBeTruthy();
    expect(document.activeElement).not.toBe(document.body);
    expect(cell('Row 1 Total value').value).toBe('1000');

    await press('Turn it on');
    await press('Publish', screen.getByRole('dialog', { name: 'Publish Large orders' }));
    expect(writes()).toEqual([`POST /logic/${ORDERS}/unpublish`, `POST /logic/${ORDERS}/publish`]);
    expect(lastToast()?.[0]).toBe('Published. The rule is on and decides from now on.');
    expect(screen.getByText('On')).toBeTruthy();
  });
});

describe('deleting a rule of the company’s own', () => {
  const RESET = `POST /logic/${ORDERS}/reset`;

  it('is offered once the rule is off, and leads back to the list', async () => {
    await openRule(`?rule=${ORDERS}`);
    expect(button('Delete it')).toBeNull();

    kept.orders = { ...ORDER_RULE, publishedRevisionId: '', hasUnpublishedChanges: true };
    await changedElsewhere('logic');
    answers({
      [RESET]: () => {
        kept.orders = null;
        return { logicKey: ORDERS, inherited: true };
      },
    });
    type('Row 1 Total value', '2000');
    await press('Delete it');
    await press('Delete the rule', screen.getByRole('alertdialog'));
    expect(writes()).toEqual([RESET]);
    expect(lastToast()).toEqual(['The rule was deleted.', 'success']);
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(address()).toBe('/erp/workflow/logic');
  });

  it('keeps the rule and what is written when the server refuses', async () => {
    kept.orders = { ...ORDER_RULE, publishedRevisionId: '', hasUnpublishedChanges: true };
    answers({ [RESET]: fails('You may not delete this rule.', 403) });
    await openRule(`?rule=${ORDERS}`);
    type('Row 1 Total value', '2000');
    await press('Delete it');
    await press('Delete the rule', screen.getByRole('alertdialog'));
    expect(lastToast()?.[1]).toBe('error');
    expect(address()).toBe(`${PATH}?rule=${ORDERS}`);
    expect(cell('Row 1 Total value').value).toBe('2000');
  });

  it('is not offered while a change waits, which turning the rule off takes back', async () => {
    kept.orders = {
      ...ORDER_RULE,
      publishedRevisionId: '',
      pendingRevisionId: 'r5',
      hasUnpublishedChanges: true,
    };
    await openRule(`?rule=${ORDERS}`);
    expect(screen.getByText('Waits for approval')).toBeTruthy();
    expect(button('Delete it')).toBeNull();

    kept.orders = { ...kept.orders, publishedRevisionId: 'r1' };
    await changedElsewhere('logic');
    await press('Turn it off');
    expect(screen.getByRole('alertdialog').textContent).toContain(
      'The change that waits for approval is taken back too.',
    );
  });
});

describe('publishing a rule', () => {
  const publishAnswers = (status = 'published') => ({
    'PUT /decision-tables/t1': () => {
      kept.orders = { ...ORDER_RULE, tables: [orderTable()], hasUnpublishedChanges: true };
      return { id: 't1', version: 2 };
    },
    [`POST /logic/${ORDERS}/publish`]: () => ({ revision: { id: 'r2', status } }),
    [`GET /logic/${ORDERS}/revisions`]: () => ({ revisions: [] }),
  });
  const sheet = () => screen.getByRole('dialog', { name: 'Publish Large orders' });

  it('saves what is not saved first', async () => {
    answers({
      ...publishAnswers(),
      [`POST /logic/${ORDERS}/publish`]: () => {
        kept.orders = { ...ORDER_RULE, publishedRevisionId: 'r2' };
        return { revision: { id: 'r2', status: 'published' } };
      },
    });
    await openRule(`?rule=${ORDERS}`);
    expect(button('Publish…')).toBeNull();
    type('Row 1 Total value', '2000');
    await press('Publish…');
    expect(sheet().textContent).toContain('Your changes are saved first.');
    type('What did you change?', 'From two thousand on');
    await press('Save and publish', sheet());
    expect(writes()).toEqual(['PUT /decision-tables/t1', `POST /logic/${ORDERS}/publish`]);
    expect(JSON.stringify(sent('PUT /decision-tables/t1'))).toContain('> 2000');
    expect(sent('PUT /decision-tables/t1')).toMatchObject({ version: 1 });
    expect(sent(`POST /logic/${ORDERS}/publish`)).toEqual({
      changeSummary: 'From two thousand on',
    });
    expect(button('Publish…')).toBeNull();
    expect(document.activeElement).not.toBe(document.body);
  });

  it('publishes nothing when the save fails', async () => {
    answers({ ...publishAnswers(), 'PUT /decision-tables/t1': fails('changed', 409) });
    await openRule(`?rule=${ORDERS}`);
    type('Row 1 Total value', '2000');
    await press('Publish…');
    await press('Save and publish', sheet());
    expect(writes()).toEqual(['PUT /decision-tables/t1']);
    expect(lastToast()?.[0]).toContain('Somebody saved this rule after you opened it.');
    expect(cell('Row 1 Total value').value).toBe('2000');
  });

  it('lists what stops it, each with the way to its place', async () => {
    answers(publishAnswers());
    await openRule(`?rule=${ORDERS}`);
    type('Row 1 Total value', 'a lot');
    await press('Publish…');
    const list = within(sheet()).getByRole('list', { name: 'Before you publish' });
    expect(list.textContent).toMatch(/Row 1/);
    const go = within(sheet()).getByRole<HTMLButtonElement>('button', { name: 'Save and publish' });
    expect(go.disabled).toBe(true);
    await press(/^Show Row 1/, sheet());
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(cell('Row 1 Total value').closest('td')?.contains(document.activeElement)).toBe(true);
    expect(writes()).toEqual([]);
  });

  it('puts what the server refuses into words', async () => {
    answers({
      ...publishAnswers(),
      [`POST /logic/${ORDERS}/publish`]: fails('refused', 422, {
        valid: false,
        checks: [
          {
            id: 'tables',
            label: 'Tables',
            status: 'fail',
            issues: [
              {
                code: 'unreachable_row',
                severity: 'error',
                table: 'Large orders',
                row: 1,
                message: 'Row 1 can never be reached.',
              },
            ],
          },
        ],
      }),
    });
    kept.orders = { ...ORDER_RULE, publishedRevisionId: '' };
    await openRule(`?rule=${ORDERS}`);
    await press('Publish…');
    await press('Publish', sheet());
    expect(lastToast()?.[0]).toBe(
      'It was not published: something in the rule has to be put right first.',
    );
    expect(within(sheet()).getByRole('list', { name: 'Before you publish' })).toBeTruthy();
    // Another change may have put it right, so it does not stop the next one.
    await press('Cancel', sheet());
    type('Row 1 Total value', '3000');
    await press('Publish…');
    const again = within(sheet()).getByRole<HTMLButtonElement>('button', {
      name: 'Save and publish',
    });
    expect(again.disabled).toBe(false);
  });

  it('sends it for approval where a second person has to agree', async () => {
    answers({
      ...publishAnswers('pending_approval'),
      'GET /logic/approval-gate': () => ({ enabled: true, canChange: false }),
    });
    await openRule(`?rule=${ORDERS}`);
    type('Row 1 Total value', '2000');
    await press('Publish…');
    expect(sheet().textContent).toContain('Somebody else has to approve it');
    await press('Send for approval', sheet());
    expect(lastToast()?.[0]).toBe('Sent for approval. It decides once somebody else approves it.');
  });

  it('sends no second change while one waits', async () => {
    kept.orders = { ...ORDER_RULE, pendingRevisionId: 'r5', hasUnpublishedChanges: true };
    answers(publishAnswers());
    await openRule(`?rule=${ORDERS}`);
    expect(screen.getByText('Waits for approval')).toBeTruthy();
    await press('Publish…');
    expect(sheet().textContent).toContain('A change of this rule already waits for approval');
    expect(
      within(sheet()).getByRole<HTMLButtonElement>('button', { name: 'Publish' }).disabled,
    ).toBe(true);
  });
});
