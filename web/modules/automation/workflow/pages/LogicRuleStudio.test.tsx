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

  it('renames and deletes a saved company example, without offering those on built-ins', async () => {
    answers({
      'GET /logic/templates': () => ({
        templates: [
          {
            id: 'variant:simple',
            logicKey: PRICES,
            name: 'Simple prices',
            hasTable: true,
            installable: true,
          },
          {
            id: 'tenant:saved-1',
            logicKey: PRICES,
            name: 'Holiday pricing',
            hasTable: true,
            installable: true,
          },
        ],
      }),
      'PATCH /logic/templates/tenant%3Asaved-1': () => ({
        id: 'tenant:saved-1',
        name: 'Winter pricing',
      }),
      'DELETE /logic/templates/tenant%3Asaved-1': () => ({ deleted: true }),
    });
    await openRule(`?rule=${PRICES}`);
    expect(screen.queryByRole('button', { name: 'Rename Simple prices' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete Simple prices' })).toBeNull();

    await press('Rename Holiday pricing');
    const dialog = screen.getByRole('dialog', { name: 'Rename saved example' });
    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'Winter pricing' } });
    await press('Save name', dialog);
    expect(writes()).toContain('PATCH /logic/templates/tenant%3Asaved-1');

    await press('Delete Holiday pricing');
    const confirm = screen.getByRole('alertdialog');
    await press('Delete', confirm);
    expect(writes()).toContain('DELETE /logic/templates/tenant%3Asaved-1');
  });

  /** A rule of the ERP that the company can have asked or not. */
  const switchable = (key: string, flag: string, over: () => object) =>
    answers({
      'GET /logic/catalog': () => ({ entries: [entry(key, 'Points of a sale')] }),
      [`GET /logic/${key}`]: () => ({
        ...CREDIT_RULE,
        key,
        switch: { flag, on: true, set: true },
        ...over(),
      }),
      [`GET /logic/${key}/platform-default`]: () => ({ ...CREDIT_RULE, key }),
    });
  const ask = () => screen.getByRole<HTMLButtonElement>('switch', { name: /^Ask this rule/ });
  const asked = () => ask().getAttribute('aria-checked') === 'true';

  it('stops asking the rule, and says that the version is kept', async () => {
    let on = true;
    switchable('promotions.apply', 'promotion_rules', () => ({
      switch: { flag: 'promotion_rules', on, set: true },
    }));
    answers({
      setWorkflowRuleSwitches: (body) => {
        on = body['promotion_rules'] === true;
        return {};
      },
    });
    await openRule('?rule=promotions.apply');
    expect(asked()).toBe(true);
    fireEvent.click(ask());
    await settled();
    expect(sent('setWorkflowRuleSwitches')).toEqual({ promotion_rules: false });
    expect(asked()).toBe(false);
    expect(screen.getByText('Switched off')).toBeTruthy();
    expect(said(/What you wrote is kept\./)).toBe(true);
    expect(region('How this rule works').textContent).toContain(
      'It is switched off now, so the ERP decides without it.',
    );
  });

  // Nobody set the switch of the points rule: the ERP then asks only a version of the company's own.
  it('asks a rule nobody switched once a version of the company is published', async () => {
    const POINTS = 'loyalty.calculate';
    let live = false;
    switchable(POINTS, 'loyalty_rules', () => ({
      switch: { flag: 'loyalty_rules', on: false, set: false },
      source: 'company_override',
      tables: [creditTable('t9')],
      publishedRevisionId: live ? 'r1' : '',
      hasUnpublishedChanges: !live,
    }));
    answers({
      [`POST /logic/${POINTS}/publish`]: () => {
        live = true;
        return { revision: { id: 'r1', status: 'published' } };
      },
      [`POST /logic/${POINTS}/unpublish`]: () => {
        live = false;
        return {};
      },
    });
    await openRule(`?rule=${POINTS}`);
    expect(asked()).toBe(false);
    expect(screen.getByText('Not asked')).toBeTruthy();
    expect(screen.getByText('This is what would run')).toBeTruthy();
    expect(screen.queryByText('This is what runs now')).toBeNull();

    await press('Publish…');
    const sheet = screen.getByRole('dialog', { name: 'Publish Points of a sale' });
    expect(sheet.textContent).not.toContain('This rule is not asked now');
    await press('Publish', sheet);
    expect(lastToast()?.[0]).toBe('Published. Your version decides from now on.');
    expect(asked()).toBe(true);
    expect(screen.queryByText('Not asked')).toBeNull();

    await press('Stop using your version');
    await press('Stop using it', screen.getByRole('alertdialog'));
    expect(asked()).toBe(false);
  });

  it('offers to switch a rule on where it is published', async () => {
    const PROMOTIONS = 'promotions.apply';
    let on = false;
    switchable(PROMOTIONS, 'promotion_rules', () => ({
      switch: { flag: 'promotion_rules', on, set: true },
      source: 'company_override',
      tables: [creditTable('t9')],
      hasUnpublishedChanges: true,
    }));
    answers({
      setWorkflowRuleSwitches: () => {
        on = true;
        return {};
      },
      [`POST /logic/${PROMOTIONS}/publish`]: () => ({
        revision: { id: 'r1', status: 'published' },
      }),
    });
    await openRule(`?rule=${PROMOTIONS}`);
    await press('Publish…');
    const sheet = screen.getByRole('dialog', { name: 'Publish Points of a sale' });
    expect(sheet.textContent).toContain('What you publish decides once the rule is switched on.');
    await press('Switch it on', sheet);
    expect(sent('setWorkflowRuleSwitches')).toEqual({ promotion_rules: true });
    expect(sheet.textContent).not.toContain('This rule is not asked now');
    await press('Publish', sheet);
    expect(lastToast()?.[0]).toBe('Published. Your version decides from now on.');
  });

  it('leaves the switch to who may set it, and says who can', async () => {
    refuse('workflows:configure');
    switchable('promotions.apply', 'promotion_rules', () => ({
      switch: { flag: 'promotion_rules', on: false, set: true },
      source: 'company_override',
      tables: [creditTable('t9')],
      hasUnpublishedChanges: true,
    }));
    await openRule('?rule=promotions.apply');
    expect(ask().disabled).toBe(true);
    expect(said(/Somebody who may set up workflows can change this\./)).toBe(true);
    await press('Publish…');
    const sheet = screen.getByRole('dialog', { name: 'Publish Points of a sale' });
    expect(sheet.textContent).toContain('once somebody who may set up workflows switches');
    expect(button('Switch it on')).toBeNull();
  });

  it('has no switch for a rule that is always asked', async () => {
    await openRule(`?rule=${CREDIT}`);
    expect(screen.queryByRole('switch', { name: /^Ask this rule/ })).toBeNull();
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
    expect(button('Make it a tree')).toBeNull();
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
