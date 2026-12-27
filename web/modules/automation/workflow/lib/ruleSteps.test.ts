import { describe, expect, it } from 'vitest';
import {
  readRuleNodes,
  readRuleSteps,
  sentence,
  stepChanges,
  stepLines,
  stepsApart,
  withoutStep,
  type RuleStep,
} from './ruleSteps';

/** The steps of `pricing.resolve` as the server answers them. */
const PRICE_STEPS = readRuleSteps([
  { id: 'in', type: 'logic-input', title: 'What is priced', what: 'The product', optional: false },
  {
    id: 'base',
    type: 'pricing-get-product-base',
    title: 'Product price',
    what: 'Takes the price of the product',
    optional: false,
  },
  {
    id: 'variant',
    type: 'pricing-resolve-variant',
    title: 'Variant price',
    what: 'Takes the price of the variant instead',
    optional: true,
    without: 'A variant costs what its product costs',
  },
  {
    id: 'list',
    type: 'pricing-apply-price-list',
    title: 'Price list',
    what: 'Takes the price of the price list instead',
    optional: true,
    without: 'Price lists do not count',
  },
  {
    id: 'qty-table',
    type: 'decision-table',
    title: 'The table',
    what: 'Goes through the rows from the top',
    optional: false,
    table: 'platform-default',
  },
  { id: 'out', type: 'logic-output', title: 'The price', what: 'Sold at it', optional: false },
]);
const STANDARD = PRICE_STEPS.map((step) => step.type);

const only = (...ids: readonly string[]) => PRICE_STEPS.filter((step) => ids.includes(step.id));
const without = (...ids: readonly string[]) => PRICE_STEPS.filter((step) => !ids.includes(step.id));
const places = (lines: ReturnType<typeof stepLines>) => lines.map((line) => [line.id, line.place]);

const CALCULATION: RuleStep = {
  id: 'mine',
  type: 'cel-expression',
  title: 'Calculation',
  what: 'Works out a value with a formula of your own',
  optional: true,
  without: '',
  tableId: '',
};

describe('the steps of a rule', () => {
  it('are read as the server says them', () => {
    expect(PRICE_STEPS[3]).toEqual({
      id: 'list',
      type: 'pricing-apply-price-list',
      title: 'Price list',
      what: 'Takes the price of the price list instead',
      optional: true,
      without: 'Price lists do not count',
      tableId: '',
    });
    expect(PRICE_STEPS[4]?.tableId).toBe('platform-default');
    expect(readRuleSteps(undefined)).toEqual([]);
    expect(readRuleSteps([{ id: '', type: 'x' }, 'nonsense'])).toEqual([]);
  });

  it('tell what the rule needs from what may be left out', () => {
    expect(places(stepLines(PRICE_STEPS, [], undefined))).toEqual([
      ['in', 'needs'],
      ['base', 'needs'],
      ['variant', 'optional'],
      ['list', 'optional'],
      ['qty-table', 'needs'],
      ['out', 'needs'],
    ]);
  });

  it('show what was left out where it would stand', () => {
    const lines = stepLines(without('variant', 'list'), only('variant', 'list'), STANDARD);
    expect(places(lines)).toEqual([
      ['in', 'needs'],
      ['base', 'needs'],
      ['variant', 'out'],
      ['list', 'out'],
      ['qty-table', 'needs'],
      ['out', 'needs'],
    ]);
    expect(places(stepLines(without('in'), only('in'), STANDARD))[0]).toEqual(['in', 'out']);
    expect(places(stepLines(without('list'), only('list'), undefined)).slice(-2)).toEqual([
      ['list', 'out'],
      ['out', 'needs'],
    ]);
  });

  it('tell a step of the company’s own, also a second one of a kind or one with words', () => {
    const quantity = {
      ...CALCULATION,
      id: 'qty',
      type: 'pricing-apply-qty-break',
      without: 'The quantity breaks of your price lists do not count',
    };
    const again = { ...only('list')[0]!, id: 'list-2' };
    const lines = stepLines([...PRICE_STEPS, CALCULATION, quantity, again], [], STANDARD);
    expect(places(lines).slice(-3)).toEqual([
      ['mine', 'added'],
      ['qty', 'added'],
      ['list-2', 'added'],
    ]);
  });
});

describe('leaving a step out', () => {
  const graph = {
    nodes: [{ id: 'base' }, { id: 'list', position: { x: 1, y: 2 } }, { id: 'out' }],
    edges: [
      { source: 'base', target: 'list' },
      { source: 'list', target: 'out' },
    ],
    tags: ['entity:Product'],
  };

  it('takes only the step, so the server can join the ways around it', () => {
    expect(withoutStep(graph, 'list')).toEqual({
      nodes: [{ id: 'base' }, { id: 'out' }],
      edges: graph.edges,
      tags: graph.tags,
    });
  });
});

describe('what a version changes about the steps', () => {
  const nodes = (...list: readonly Record<string, unknown>[]) => readRuleNodes({ nodes: list });
  const base = { id: 'base', type: 'pricing-get-product-base', name: 'Product base' };
  const list = { id: 'list', type: 'pricing-apply-price-list', name: 'Price list' };
  const table = (tableId: string) => ({
    id: 't',
    type: 'decision-table',
    name: 'Qty breaks',
    metadata: { tableId },
  });

  it('is what came, what went and what happens then', () => {
    expect(stepChanges(nodes(base, list), nodes(base), PRICE_STEPS)).toEqual([
      { kind: 'removed', place: 'The step “Price list”', after: 'Price lists do not count.' },
    ]);
    expect(stepChanges(nodes(base), nodes(base, { ...list, id: 'other' }), PRICE_STEPS)).toEqual([
      {
        kind: 'added',
        place: 'The step “Price list”',
        after: 'Takes the price of the price list instead.',
      },
    ]);
  });

  it('is nothing when only the table is another one', () => {
    expect(stepChanges(nodes(table('platform-default')), nodes(table('t1')), PRICE_STEPS)).toEqual(
      [],
    );
  });

  it('says so when a step has other settings, and names one it has no words for', () => {
    const wait = (skipWhen: string) => ({
      id: 'w',
      type: 'logic-wait-signal',
      name: 'Await approver',
      metadata: { skipWhen },
    });
    expect(stepChanges(nodes(wait('a')), nodes(wait('b')), PRICE_STEPS)).toEqual([
      {
        kind: 'changed',
        place: 'The step “Await approver”',
        after: 'It has other settings.',
      },
    ]);
  });
});

it('knows the kinds of steps that only one of two versions has, or has more often', () => {
  const nodes = (...types: readonly string[]) =>
    readRuleNodes({ nodes: types.map((type, index) => ({ id: `${index}`, type })) });
  const apart = (one: readonly string[], other: readonly string[]) =>
    [...stepsApart(nodes(...one), nodes(...other))].sort();
  expect(apart(['in', 'table', 'out'], ['in', 'table', 'out'])).toEqual([]);
  expect(apart(['in', 'table'], ['in', 'list', 'table'])).toEqual(['list']);
  expect(apart(['in', 'calc', 'calc'], ['in', 'calc'])).toEqual(['calc']);
});

it('ends a sentence of the server’s with a full stop, once', () => {
  expect(sentence('Price lists do not count')).toBe('Price lists do not count.');
  expect(sentence('Is it done?')).toBe('Is it done?');
  expect(sentence(' ')).toBe('');
});
