// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  address,
  answers,
  button,
  callsOf,
  changedElsewhere,
  clickLink,
  entry,
  fails,
  follow,
  openWorkspace,
  press,
  refuse,
  sent,
  settled,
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

describe('the examples and the switch of a rule', () => {
  const PRICES = 'pricing.resolve';
  beforeEach(() => {
    answers({
      'GET /logic/catalog': () => ({ entries: [entry(PRICES, 'Price of a line')] }),
      [`GET /logic/${PRICES}`]: () => ({ ...kept.credit, key: PRICES, title: 'Price of a line' }),
      'GET /logic/templates': () => ({
        templates: [
          {
            id: 'variant:simple',
            logicKey: PRICES,
            name: 'Simple prices',
            hasTable: true,
            installable: true,
          },
          { id: 'tenant-tier:1', logicKey: PRICES, name: 'Workspace prices', installable: false },
        ],
      }),
    });
  });

  // One click used to put an example in place of a table somebody had written.
  it('takes an example only after saying that it replaces what was written', async () => {
    const install = 'POST /logic/templates/variant%3Asimple/install';
    kept.credit = { ...CREDIT_RULE, source: 'company_override', tables: [creditTable('t9')] };
    answers({
      [install]: () => {
        kept.credit = {
          ...kept.credit,
          tables: [{ ...creditTable('t9', [['> 1', '', 'true', '""']]), version: 2 }],
        };
        return {};
      },
    });
    await openRule(`?rule=${PRICES}`);
    expect(screen.queryByText('Workspace prices')).toBeNull();
    await press('Use Simple prices');
    const ask = screen.getByRole('alertdialog');
    expect(ask.textContent).toContain('It takes the place of what you wrote for this rule');
    expect(writes()).toEqual([]);
    await press('Use it', ask);
    expect(writes()).toEqual([install]);
    expect(cell('Row 1 Amount of the sale value').value).toBe('1');
  });

  it('stops asking the rule, and says that the version is kept', async () => {
    let on = true;
    answers({
      getWorkflowSettingsInfo: () => ({ pricing_rules: on }),
      setWorkflowRuleSwitches: (body) => {
        on = body['pricing_rules'] === true;
        return {};
      },
    });
    await openRule(`?rule=${PRICES}`);
    const ask = () => screen.getByRole('switch', { name: /^Ask this rule/ });
    expect(ask().getAttribute('aria-checked')).toBe('true');
    fireEvent.click(ask());
    await settled();
    expect(sent('setWorkflowRuleSwitches')).toEqual({ pricing_rules: false });
    expect(ask().getAttribute('aria-checked')).toBe('false');
    expect(screen.getByText('Switched off')).toBeTruthy();
    expect(said(/What you wrote is kept\./)).toBe(true);
  });

  // The switch of the points rule is off until a company publishes a rule of its own.
  it('reads the switch again once a version is published, or taken out of use', async () => {
    const POINTS = 'loyalty.calculate';
    let live = false;
    const rule = () => ({
      ...CREDIT_RULE,
      key: POINTS,
      source: 'company_override',
      tables: [creditTable('t9')],
      publishedRevisionId: live ? 'r1' : '',
      hasUnpublishedChanges: !live,
    });
    answers({
      'GET /logic/catalog': () => ({ entries: [entry(POINTS, 'Points of a sale')] }),
      [`GET /logic/${POINTS}`]: rule,
      [`GET /logic/${POINTS}/platform-default`]: () => ({ ...CREDIT_RULE, key: POINTS }),
      getWorkflowSettingsInfo: () => ({ loyalty_rules: live }),
      [`POST /logic/${POINTS}/publish`]: () => {
        live = true;
        return { revision: { id: 'r1', status: 'published' } };
      },
      [`POST /logic/${POINTS}/unpublish`]: () => {
        live = false;
        return {};
      },
    });
    const on = () =>
      screen.getByRole('switch', { name: /^Ask this rule/ }).getAttribute('aria-checked');
    await openRule(`?rule=${POINTS}`);
    expect(on()).toBe('false');
    expect(screen.getByText('This is what would run')).toBeTruthy();
    expect(screen.queryByText('This is what runs now')).toBeNull();

    await press('Publish…');
    const sheet = screen.getByRole('dialog', { name: 'Publish Points of a sale' });
    expect(sheet.textContent).toContain('This rule is not asked now');
    await press('Publish', sheet);
    expect(lastToast()?.[0]).toBe('Published. It decides once “Ask this rule” is on.');
    expect(on()).toBe('true');
    expect(screen.queryByText('Switched off')).toBeNull();

    await press('Stop using your version');
    await press('Stop using it', screen.getByRole('alertdialog'));
    expect(on()).toBe('false');
  });

  it('leaves the switch to who may set it, and says when it cannot be read', async () => {
    refuse('workflows:configure');
    await openRule(`?rule=${PRICES}`);
    expect(screen.getByRole<HTMLButtonElement>('switch', { name: /^Ask this rule/ }).disabled).toBe(
      true,
    );
    cleanup();
    openWorkspace();
    answers({
      'GET /logic/catalog': () => ({ entries: [entry(PRICES, 'Price of a line')] }),
      [`GET /logic/${PRICES}`]: () => ({ ...kept.credit, key: PRICES }),
      getWorkflowSettingsInfo: fails('Forbidden', 403),
    });
    await openRule(`?rule=${PRICES}`);
    expect(screen.queryByRole('switch', { name: /^Ask this rule/ })).toBeNull();
    expect(said(/Whether your company switched it off could not be read\./)).toBe(true);
  });
});

describe('who may do what', () => {
  it('reads a rule out to somebody who may only look, without a button to change it', async () => {
    refuse('workflowlogic:edit', 'workflowlogic:publish', 'workflows:configure');
    await openRule(`?rule=${ORDERS}`);
    expect(region('This is what runs now').textContent).toContain('If Total is more than 1,000');
    for (const name of ['Change it', 'Save', 'Publish…', 'Turn it off', 'Turn it on']) {
      expect(button(name)).toBeNull();
    }
    expect(button('Try it')).toBeNull();
    kept.orders = { ...ORDER_RULE, publishedRevisionId: '' };
    await changedElsewhere('logic');
    expect(screen.getByText('Off')).toBeTruthy();
    expect(button(/^(Turn it on|Delete)/)).toBeNull();
  });

  it('lets somebody write who may not publish, and says who can', async () => {
    refuse('workflowlogic:publish');
    await openRule(`?rule=${ORDERS}`);
    type('Row 1 Total value', '2000');
    expect(button('Save')).toBeTruthy();
    expect(button('Publish…')).toBeNull();
    expect(button('Turn it off')).toBeNull();
    expect(said(/Somebody who may publish them puts this one into use/)).toBe(true);
  });
});

describe('work that is not saved', () => {
  it('is asked about before the page is left, and dropped on purpose', async () => {
    await openRule(`?rule=${ORDERS}`);
    type('Row 1 Total value', '2000');
    await clickLink('All rules');
    expect(address()).toBe(`${PATH}?rule=${ORDERS}`);
    await press('Keep editing', screen.getByRole('alertdialog'));
    expect(cell('Row 1 Total value').value).toBe('2000');
    await press('Discard changes');
    expect(cell('Row 1 Total value').value).toBe('1000');
    await clickLink('All rules');
    expect(address()).toBe('/erp/workflow/logic');
  });

  it('is asked about before another rule opens in its place', async () => {
    await openRule(`?rule=${ORDERS}`);
    type('Row 1 Total value', '2000');
    await follow(`${PATH}?rule=${CREDIT}`);
    await press('Keep editing', screen.getByRole('alertdialog'));
    expect(address()).toBe(`${PATH}?rule=${ORDERS}`);
    expect(cell('Row 1 Total value').value).toBe('2000');

    await follow(`${PATH}?rule=${CREDIT}`);
    await press('Discard changes', screen.getByRole('alertdialog'));
    expect(region('This is what runs now')).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'Credit check' })).toBeTruthy();
    await follow(`${PATH}?rule=${ORDERS}`);
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(cell('Row 1 Total value').value).toBe('1000');
  });

  it('stays while the person tries the rule or looks at its versions', async () => {
    answers({ [`GET /logic/${ORDERS}/revisions`]: () => ({ revisions: [] }) });
    await openRule(`?rule=${ORDERS}`);
    type('Row 1 Total value', '2000');
    await press('Versions');
    expect(screen.getByText('No version yet')).toBeTruthy();
    await press('The rule');
    expect(cell('Row 1 Total value').value).toBe('2000');
  });
});

describe('what somebody else does with the rule', () => {
  const somebodySaves = (limit: number, version: number) => {
    kept.orders = {
      ...ORDER_RULE,
      tables: [orderTable(limit, version)],
      hasUnpublishedChanges: true,
    };
    return changedElsewhere('logic');
  };

  it('shows on the open page', async () => {
    await openRule(`?rule=${ORDERS}`);
    expect(screen.queryByText('Changes not published')).toBeNull();
    await somebodySaves(3000, 2);
    expect(screen.getByText('Changes not published')).toBeTruthy();
    expect(cell('Row 1 Total value').value).toBe('3000');
  });

  it('never takes the place of what is being written, and is said when that is saved', async () => {
    const save = 'PUT /decision-tables/t1';
    answers({ [save]: fails('The table was changed', 409) });
    await openRule(`?rule=${ORDERS}`);
    type('Row 1 Total value', '2000');
    await somebodySaves(3000, 2);
    expect(cell('Row 1 Total value').value).toBe('2000');
    await press('Save');
    expect(sent(save)).toMatchObject({ version: 1 });
    expect(lastToast()?.[0]).toMatch(/^Somebody saved this rule after you opened it/);
    expect(cell('Row 1 Total value').value).toBe('2000');
    await press('Discard changes');
    expect(cell('Row 1 Total value').value).toBe('3000');
  });
});

describe('finding the rule', () => {
  it('says a rule was not found instead of opening another one', async () => {
    await openRule('?rule=pricing.gone');
    expect(screen.getByText('This rule was not found')).toBeTruthy();
    expect(callsOf('GET /logic/pricing.gone')).toBe(0);
    expect(screen.queryByText('Credit check')).toBeNull();
  });

  it('says it when the rule cannot be read, and tries again', async () => {
    answers({ [`GET /logic/${CREDIT}`]: fails('The server is away.') });
    await openRule(`?rule=${CREDIT}`);
    expect(screen.getByText('Could not load this rule.')).toBeTruthy();
    expect(screen.queryByText('This rule says nothing yet')).toBeNull();
    answers({ [`GET /logic/${CREDIT}`]: () => CREDIT_RULE });
    await press('Try again');
    expect(region('This is what runs now')).toBeTruthy();
  });

  it('goes from a stored table to its rule', async () => {
    answers({ 'GET /decision-tables/t1': () => ({ id: 't1', logicKey: ORDERS }) });
    await openRule('?id=t1');
    expect(address()).toBe(`${PATH}?rule=${ORDERS}`);
    expect(cell('Row 1 Total value').value).toBe('1000');
  });

  it('leads a link to add a rule, or one to no rule, to the list', async () => {
    await openRule('?new=record.customer.create');
    expect(address()).toBe('/erp/workflow/logic?new=record.customer.create');
    cleanup();
    await openRule('');
    expect(address()).toBe('/erp/workflow/logic');
  });
});
