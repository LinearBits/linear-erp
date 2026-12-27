// @vitest-environment happy-dom
import { cleanup, fireEvent, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  answers,
  button,
  callsOf,
  changedElsewhere,
  entry,
  fails,
  press,
  refuse,
  sent,
  settled,
  stored,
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
  region,
  said,
} from './rulePage.testkit';
import { keepPriceRule, price, PRICES, ran } from './stepRule.testkit';

const picture = () => screen.getByRole('list', { name: 'How this rule works' });
/** One part of the picture, by its heading. */
const part = (title: string) => {
  const found = within(picture()).getByRole('heading', { name: title }).closest('li');
  if (!found) throw new Error(`“${title}” is not in the list`);
  return found;
};
const items = (name: string) =>
  within(screen.getByRole('list', { name }))
    .getAllByRole('listitem')
    .map((item) => item.textContent);

beforeEach(keepTwoRules);
afterEach(cleanup);

describe('how a rule works', () => {
  it('goes from the question to what happens with the answer, in an ordered list', async () => {
    await openRule(`?rule=${ORDERS}`);
    expect(picture().tagName).toBe('OL');
    expect(
      within(picture())
        .getAllByRole('heading')
        .map((heading) => heading.textContent),
    ).toEqual([
      'When it is asked',
      'What it looks at',
      'What decides',
      'What happens with each answer',
    ]);
    expect(part('When it is asked').textContent).toContain('When a sales order is created.');
    expect(items('What the rule looks at')).toEqual(['Total']);
    expect(part('What it looks at').textContent).toContain(
      'It can also ask about: Sales order, Customer, Who makes the change.',
    );
    expect(part('What decides').textContent).toContain(
      'Your version decides: a table with 1 row. It is read from the top, and the first row that fits decides.',
    );
    expect(items('What the rule answers')).toEqual([
      'Decision: “No” refuses: it is not done. “Yes” lets it go on.',
      'Message when refused: The person reads it when the rule refuses.',
    ]);
    expect(part('What happens with each answer').textContent).toContain(
      'When no row fits, the rule has nothing against it.',
    );
    expect(items('What else it can answer')).toEqual([
      'Ask for a role: Only somebody with this role may do it. Everybody else is refused.',
    ]);
  });

  it('says what the ERP tells a rule of its own and does with each answer', async () => {
    answers({
      'GET /logic/catalog': () => ({
        entries: [
          entry(CREDIT, 'Credit check', { hook: { when: 'When a customer buys on credit' } }),
        ],
      }),
    });
    kept.credit = {
      ...CREDIT_RULE,
      inputSchema: {
        properties: {
          ...CREDIT_RULE.inputSchema.properties,
          open_invoices: { type: 'number', title: 'Open invoices', description: 'Not paid yet' },
        },
      },
      outputSchema: {
        properties: {
          ...CREDIT_RULE.outputSchema.properties,
          allowed: { type: 'boolean', title: 'Allowed', description: 'False stops the sale' },
          limit: { type: 'number', title: 'New limit', description: 'Counts from now on' },
        },
      },
    };
    await openRule(`?rule=${CREDIT}`);
    expect(part('When it is asked').textContent).toContain('When a customer buys on credit.');
    expect(items('What the rule looks at')).toEqual(['Amount of the sale', 'Customer tier']);
    expect(items('What else it can ask about')).toEqual(['Open invoices: Not paid yet.']);
    expect(items('What the rule answers')).toEqual(['Allowed: “No” stops the sale.', 'Message']);
    expect(items('What else it can answer')).toEqual(['New limit: Counts from now on.']);
    expect(part('What decides').textContent).toContain(
      'The standard version decides: a table with 2 rows.',
    );
    expect(part('What happens with each answer').textContent).toContain(
      'When no row fits, the ERP does what it does without the rule.',
    );

    await press('Change the table');
    expect(cell('Row 1 Amount of the sale value').value).toBe('500');
    expect(document.activeElement?.closest('#rule-editor')).toBeTruthy();
    expect(part('What decides').textContent).toContain(
      'Your draft: a table with 2 rows. It decides nothing until you publish it.',
    );
    expect(button('Change the table')).toBeNull();
    expect(button('Go to the table')).toBeTruthy();
    expect(writes()).toEqual([]);
  });

  it('says that an example decides nothing, and whose version decides', async () => {
    kept.credit = { ...CREDIT_RULE, example: true };
    await openRule(`?rule=${CREDIT}`);
    expect(part('What decides').textContent).toContain(
      'The standard version is only an example: a table with 2 rows. Only a version of your own decides, once you publish it.',
    );
    kept.credit = {
      ...CREDIT_RULE,
      switch: { flag: 'loyalty_rules', on: false, set: false },
    };
    await changedElsewhere('logic');
    expect(part('When it is asked').textContent).toContain(
      'Here the ERP asks only a version of your own, once you publish one.',
    );
    expect(part('What decides').textContent).toContain(
      'The standard version: a table with 2 rows. The ERP does not ask it now.',
    );
    kept.credit = { ...CREDIT_RULE, source: 'tenant_override' };
    await changedElsewhere('logic');
    expect(part('What decides').textContent).toContain(
      'The version your workspace set for all its companies decides: a table with 2 rows.',
    );
    kept.credit = {
      ...CREDIT_RULE,
      source: 'company_override',
      tables: [creditTable('t9')],
      publishedRevisionId: 'r1',
      hasUnpublishedChanges: true,
    };
    answers({ [`GET /logic/${CREDIT}/revisions`]: () => ({ revisions: [] }) });
    await changedElsewhere('logic');
    expect(part('What decides').textContent).toContain(
      'Your version, with changes that are not published: a table with 2 rows. Until you publish them, the version before goes on deciding.',
    );
  });

  it('says what a workflow does with the answer of a table of its own', async () => {
    const CARRIER = 'custom.carrier';
    answers({
      'GET /logic/catalog': () => ({
        entries: [entry(CARRIER, 'Carrier', { source: 'company_override' })],
      }),
      [`GET /logic/${CARRIER}`]: () => ({
        key: CARRIER,
        source: 'company_override',
        hook: { when: 'When a workflow asks it' },
        tables: [stored('t1', 'Carrier', ['weight'], ['carrier'], [['> 5', '"parcel"']])],
        publishedRevisionId: 'r1',
      }),
    });
    await openRule(`?rule=${CARRIER}`);
    expect(items('What the rule looks at')).toEqual(['Weight']);
    expect(items('What the rule answers')).toEqual(['Carrier']);
    expect(part('What happens with each answer').textContent).toContain(
      'The workflow that asked goes on with the answer. When no row fits, there is none.',
    );
  });

  it('stays folded while the rule is only being written down', async () => {
    kept.orders = null;
    await openRule(`?rule=${ORDERS}`);
    const heading = screen.getByRole('button', { name: /^How this rule works/ });
    expect(heading.getAttribute('aria-expanded')).toBe('false');
    fireEvent.click(heading);
    expect(part('What it looks at').textContent).toContain('Nothing yet.');
    expect(part('What decides').textContent).toContain(
      'Nobody has written this rule yet, so nothing decides.',
    );
  });

  it('follows the table while it is written, and makes a tree of it', async () => {
    await openRule(`?rule=${ORDERS}`);
    await press('Go to the table');
    expect(document.activeElement?.closest('#rule-editor')).toBeTruthy();
    type('Row 1 Total value', '2000');
    expect(part('What decides').textContent).toContain('with changes that are not published');
    expect(part('What decides').textContent).toContain('go different ways?');
    await press('Make it a tree');
    expect(part('What decides').textContent).toContain('a tree with 1 step');
    expect(button('Make it a tree')).toBeNull();
    expect(button('Go to the tree')).toBeTruthy();
    expect(document.activeElement?.closest('#rule-editor')).toBeTruthy();
    expect(writes()).toEqual([]);
  });

  it('makes a tree of the version that comes with the ERP, as a draft of the company', async () => {
    await openRule(`?rule=${CREDIT}`);
    await press('Make it a tree');
    expect(part('What decides').textContent).toContain('Your draft: a tree with 1 step.');
    expect(writes()).toEqual([]);
    await press('Save');
    const saved = JSON.stringify(sent(`POST /logic/${CREDIT}/decision-tables`));
    expect(saved).toContain('> 500');
  });

  it('can be read by somebody who may only look, and leads to the table', async () => {
    refuse('workflowlogic:edit', 'workflowlogic:publish');
    await openRule(`?rule=${ORDERS}`);
    expect(items('What the rule looks at')).toEqual(['Total']);
    expect(button('Make it a tree')).toBeNull();
    await press('See the table');
    expect(document.activeElement?.closest('#rule-running')).toBeTruthy();

    kept.orders = { ...ORDER_RULE, tables: [orderTable(3000)], hasUnpublishedChanges: true };
    answers({
      [`GET /logic/${ORDERS}/revisions`]: () => ({
        revisions: [{ id: 'r1', status: 'published', content: { tables: [orderTable()] } }],
      }),
    });
    await changedElsewhere('logic');
    await press('See the table');
    expect(document.activeElement?.closest('#rule-draft')).toBeTruthy();
  });

  it('shows what the last try came to, and leads to the row that decided', async () => {
    answers({
      [`POST /logic/${ORDERS}/try`]: () => ({
        facts: { total: 5000 },
        answered: true,
        allowed: false,
        message: 'Ask the manager',
        trace: [
          {
            nodeId: 'table',
            name: 'Large orders',
            type: 'decisionTableNode',
            matchedRules: ['row1'],
          },
        ],
      }),
    });
    await openRule(`?rule=${ORDERS}&tab=simulator`);
    type('Total', '5000');
    await press('Try it', region('Try it on a sales order'));
    await press('The rule');
    expect(part('What happens with each answer').textContent).toContain('In the last tryRefused.');
    await press('Row 1 decided');
    expect(document.activeElement).toBe(
      region('The rule').querySelector('[data-rule-row="1"] input, [data-rule-row="1"] select'),
    );
    type('Row 1 Total value', '2000');
    expect(said(/In the last try/)).toBe(false);
    expect(button('Row 1 decided')).toBeNull();
  });
});

describe('the steps of a rule', () => {
  const steps = () => screen.getByRole('list', { name: 'Steps of the rule' });
  const step = (title: string) => {
    const found = [...steps().children].find((each) => each.textContent?.includes(title));
    if (!(found instanceof HTMLElement)) throw new Error(`There is no step “${title}”`);
    return found;
  };
  const switches = () =>
    within(steps())
      .queryAllByRole('switch')
      .map((each) => [each.getAttribute('aria-label'), each.getAttribute('aria-checked')]);
  const flip = async (title: string) => {
    const pressed = screen.getByRole('switch', { name: `${title}: run this step` });
    pressed.focus();
    fireEvent.click(pressed);
    await settled();
  };
  const GRAPH = `PUT /logic/${PRICES}/graph`;
  const RESET = `POST /logic/${PRICES}/steps/reset`;
  const OWN = { own: true, version: 3, published: price.steps };

  it('read in the order they run, and only an optional one has a switch', async () => {
    keepPriceRule();
    await openRule(`?rule=${PRICES}`);
    expect(steps().tagName).toBe('OL');
    expect([...steps().children].map((each) => each.textContent?.slice(0, 40))).toEqual([
      '1What is pricedThe product, the quantity',
      '2Product priceTakes the price of the pro',
      '3Variant priceTakes the price of the var',
      '4Price listTakes the price of the price ',
      '5The tableGoes through the rows from the',
      '6Final priceWorks out what the whole lin',
      '7The priceThe line is sold at it.',
    ]);
    expect(step('Variant price').textContent).toContain(
      'Without it: A variant costs what its product costs.',
    );
    expect(switches()).toEqual([
      ['Variant price: run this step', 'true'],
      ['Price list: run this step', 'true'],
    ]);
    expect(step('The table').textContent).toContain('The standard version decides');
    expect(
      within(step('The table')).getByRole('button', { name: 'Change the table' }),
    ).toBeTruthy();
    expect(button('Back to the standard steps')).toBeNull();
    // The table is told more than the rule: what the steps before it came to.
    expect(items('What the rule looks at')).toEqual([
      'Quantity: How many are sold.',
      'Price so far: What the steps before the table came to.',
    ]);
  });

  it('can be left out, which counts once the rule is published', async () => {
    keepPriceRule();
    await openRule(`?rule=${PRICES}`);
    await flip('Price list');
    expect(writes()).toEqual([GRAPH]);
    const { version, graph } = sent(GRAPH) as {
      version: string;
      graph: { nodes: { id: string }[]; edges: unknown[] };
    };
    expect(version).toBe('');
    expect(graph.nodes.map((node) => node.id)).toEqual([
      'in',
      'base',
      'variant',
      'breaks',
      'guard',
      'out',
    ]);
    expect(graph.edges).toHaveLength(1);
    expect(lastToast()).toEqual([
      '“Price list” is left out. It counts once you publish the rule.',
      'success',
    ]);
    expect(step('Price list').textContent).toContain('Not published yet');
    expect(step('Price list').textContent).toContain('Left out. Price lists do not count.');
    expect([...steps().children].indexOf(step('Price list'))).toBe(3);
    expect(switches()[1]).toEqual(['Price list: run this step', 'false']);
    expect(document.activeElement).toBe(
      screen.getByRole('switch', { name: 'Price list: run this step' }),
    );

    await press('Publish…');
    await press('Publish', screen.getByRole('dialog', { name: 'Publish Price of a line' }));
    expect(lastToast()?.[0]).toBe('Published. Your version decides from now on.');
    expect(step('Price list').textContent).not.toContain('Not published yet');
  });

  it('are put back one by one, and what else is left out stays out', async () => {
    keepPriceRule({ ...OWN, steps: ['in', 'base', 'breaks', 'guard', 'out'] });
    await openRule(`?rule=${PRICES}`);
    await flip('Variant price');
    expect(sent(RESET)).toEqual({ leaveOut: ['pricing-apply-price-list'], version: 'v3' });
    expect(lastToast()?.[0]).toBe('“Variant price” is back. It counts once you publish the rule.');
    expect(switches()).toEqual([
      ['Variant price: run this step', 'true'],
      ['Price list: run this step', 'false'],
    ]);
  });

  it('go back to the standard ones after a confirmation, and the table stays', async () => {
    keepPriceRule({ ...OWN, steps: ['in', 'base', 'breaks', 'guard', 'out'] });
    await openRule(`?rule=${PRICES}`);
    await press('Back to the standard steps');
    const ask = screen.getByRole('alertdialog', { name: 'Go back to the standard steps?' });
    expect(ask.textContent).toContain('Your table stays as it is.');
    expect(writes()).toEqual([]);
    await press('Go back', ask);
    expect(sent(RESET)).toEqual({ leaveOut: [], version: 'v3' });
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(switches().map(([, on]) => on)).toEqual(['true', 'true']);
    expect(button('Back to the standard steps')).toBeNull();
  });

  it('are read again when somebody else changed them, and nothing is overwritten', async () => {
    keepPriceRule({ ...OWN });
    await openRule(`?rule=${PRICES}`);
    price.version = 4;
    price.steps = price.steps.filter((id) => id !== 'variant');
    await flip('Price list');
    expect(lastToast()).toEqual([
      'Somebody changed the steps of this rule after you opened it. They stand here as they are now. Look at them, then try again.',
      'error',
    ]);
    expect(switches()).toEqual([
      ['Variant price: run this step', 'false'],
      ['Price list: run this step', 'true'],
    ]);
  });

  it('are saved with what is written in the table', async () => {
    keepPriceRule({ ...OWN });
    answers({
      'PUT /decision-tables/t1': ({ content }) => {
        price.version += 1;
        return { id: 't1', version: 2, content };
      },
    });
    await openRule(`?rule=${PRICES}`);
    type('Row 1 Quantity value', '20');
    await flip('Price list');
    expect(writes()).toEqual(['PUT /decision-tables/t1', GRAPH]);
    expect(sent(GRAPH)?.['version']).toBe('v4');
  });

  it('say which one the company added, which only goes after a confirmation', async () => {
    keepPriceRule({ ...OWN, steps: ['in', 'base', 'variant', 'http', 'breaks', 'guard', 'out'] });
    await openRule(`?rule=${PRICES}`);
    expect(step('Ask the supplier').textContent).toContain('Added by your company');
    // Putting a standard step back takes the added one away, so that is asked too.
    await flip('Price list');
    const ask = screen.getByRole('alertdialog', { name: 'Put “Price list” back?' });
    expect(ask.textContent).toContain(
      '“Ask the supplier”, which your company added, goes with it.',
    );
    await press('Cancel', ask);
    await press('Take “Ask the supplier” out');
    await press('Take it out', screen.getByRole('alertdialog'));
    expect(writes()).toEqual([GRAPH]);
    expect(price.steps).toEqual(['in', 'base', 'variant', 'breaks', 'guard', 'out']);
  });

  it('can be read and not changed by somebody who may only look', async () => {
    refuse('workflowlogic:edit', 'workflowlogic:publish');
    keepPriceRule({ ...OWN, steps: price.steps.filter((id) => id !== 'variant') });
    await openRule(`?rule=${PRICES}`);
    expect(switches()).toEqual([]);
    expect(step('Variant price').textContent).toContain('Left out');
    expect(button('Back to the standard steps')).toBeNull();
    expect(button('See the table')).toBeTruthy();
    // Its steps can only be tried by who may edit the rule.
    expect(button('Try it')).toBeNull();
  });

  it('cannot be changed while the standard ones cannot be read, and that is said', async () => {
    keepPriceRule({ ...OWN, steps: ['in', 'base', 'breaks', 'guard', 'out'] });
    answers({ [`GET /logic/${PRICES}/platform-default`]: fails('The server is away.') });
    await openRule(`?rule=${PRICES}`);
    expect(switches()).toEqual([]);
    expect(said(/the standard steps, so the steps cannot be changed now/)).toBe(true);
    expect(step('Final price')).toBeTruthy();
  });

  it('say after a try what each of them changed, and lead to the row that decided', async () => {
    keepPriceRule({ ...OWN });
    answers({
      [`POST /logic/${PRICES}/simulate`]: () => ({
        fallbackUsed: false,
        output: { final_price: 7.65, line_total: 91.8 },
        trace: {
          mode: 'hybrid',
          graph_steps: [
            ran('in'),
            ran('base', { changed: [{ field: 'base_price', after: 10 }] }),
            ran('variant'),
            ran('list', { changed: [{ field: 'base_price', before: 10, after: 8.5 }] }),
            ran('breaks', { changed: [{ field: 'unit_price', after: 7.65 }] }),
            ran('guard', { changed: [{ field: 'line_total', after: 91.8 }] }),
            ran('out'),
          ],
          decision_path: [
            {
              nodeId: 'breaks/table',
              name: 'The table · Quantity breaks',
              type: 'decisionTableNode',
              matchedRules: ['row1'],
            },
          ],
        },
      }),
    });
    await openRule(`?rule=${PRICES}&tab=simulator`);
    await press('Try it', region('Try it'));
    expect(sent(`POST /logic/${PRICES}/simulate`)).toEqual({ input: { quantity: 12 } });
    expect(items('What each step did')).toContain('3. Price listPrice so far: 10.00 →is now 8.50');
    await press('The rule');
    expect(step('Price list').textContent).toContain(
      'In the last tryPrice so far: 10.00 →is now 8.50',
    );
    expect(step('Variant price').textContent).toContain('In the last tryIt changed nothing.');
    expect(step('What is priced').textContent).not.toContain('In the last try');
    expect(part('What happens with each answer').textContent).toContain('Line total91.8');

    await press('Row 1 decided');
    expect(document.activeElement?.closest('[data-rule-row="1"]')).toBeTruthy();
    // What a try said holds only for the steps it went through.
    await flip('Variant price');
    expect(said(/In the last try/)).toBe(false);
    expect(callsOf(`POST /logic/${PRICES}/simulate`)).toBe(1);
  });
});
