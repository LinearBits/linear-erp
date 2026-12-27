import { ErpApiError } from '@erp-platform/api/http';
import { answers, entry, stored } from './ruleServer.testkit';

/**
 * A rule that works in several steps, kept the way the server keeps it: a
 * company's draft with a version of its own, the steps that are left out, and
 * the version that was published.
 */

export const PRICES = 'pricing.resolve';

const STEPS = [
  {
    id: 'in',
    type: 'logic-input',
    title: 'What is priced',
    what: 'The product, the quantity and who buys',
    optional: false,
  },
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
    id: 'breaks',
    type: 'decision-table',
    title: 'The table',
    what: 'Goes through the rows from the top',
    optional: false,
    table: 'platform-default',
  },
  {
    id: 'guard',
    type: 'pricing-min-price-guard',
    title: 'Final price',
    what: 'Works out what the whole line costs',
    optional: false,
  },
  {
    id: 'out',
    type: 'logic-output',
    title: 'The price',
    what: 'The line is sold at it',
    optional: false,
  },
] as const;

/** A step a company built into its own version when that was still possible. */
const ADDED = {
  id: 'http',
  type: 'http-request',
  title: 'Ask the supplier',
  what: 'Asks another system',
  optional: true,
};

const ROWS = [
  ['>= 10', 'base_price * 0.9'],
  ['', 'base_price'],
];
export const priceTable = (id: string, rows: readonly (readonly string[])[] = ROWS) =>
  stored(id, 'Quantity breaks', ['quantity'], ['unit_price'], rows);

const number = (title: string, description = '') => ({ type: 'number', title, description });
const SCHEMAS = {
  inputSchema: {
    required: ['quantity'],
    properties: { quantity: { ...number('Quantity', 'How many are sold'), example: 12 } },
  },
  outputSchema: {
    properties: {
      final_price: number('Unit price', 'The line is sold at it'),
      line_total: number('Line total'),
    },
  },
  tableInputSchema: {
    properties: {
      quantity: number('Quantity', 'How many are sold'),
      base_price: number('Price so far', 'What the steps before the table came to'),
    },
  },
  tableOutputSchema: {
    properties: { unit_price: number('Unit price', 'What one unit costs') },
  },
};

const stepOf = (id: string) => [...STEPS, ADDED].find((step) => step.id === id);

/** A step as the record of a run has it. */
export const ran = (id: string, more: Readonly<Record<string, unknown>> = {}) => ({
  node_id: id,
  type: stepOf(id)?.type,
  title: stepOf(id)?.title,
  status: 'completed',
  ...more,
});

const graphOf = (ids: readonly string[]) => ({
  nodes: ids.map((id) => ({
    id,
    name: id,
    type: stepOf(id)?.type,
    metadata: id === 'breaks' ? { tableId: 'platform-default' } : undefined,
  })),
  edges: [{ source: 'in', target: 'base' }],
});
const STANDARD = STEPS.map((step) => step.id as string);

interface Kept {
  steps: readonly string[];
  /** The company has a draft or a version of its own. */
  own: boolean;
  version: number;
  published: readonly string[] | null;
  rows: readonly (readonly string[])[];
}

/** What the server keeps now. A test changes it as somebody else would. */
export const price: Kept = { steps: STANDARD, own: false, version: 0, published: null, rows: ROWS };

const same = (one: readonly string[] | null, other: readonly string[]) =>
  one?.join() === other.join();

function bundle() {
  const missing = STEPS.filter((step) => !price.steps.includes(step.id));
  return {
    key: PRICES,
    title: 'Price of a line',
    source: price.own ? 'company_override' : 'platform_default',
    hook: { when: 'When an item is priced' },
    ...SCHEMAS,
    graph: graphOf(price.steps),
    ...(price.own ? { graphVersion: `v${price.version}` } : {}),
    tables: [priceTable(price.own ? 't1' : 'platform-default', price.rows)],
    steps: price.steps.map(stepOf),
    standardSteps: same(STANDARD, price.steps),
    ...(missing.length > 0 ? { missingSteps: missing } : {}),
    publishedRevisionId: price.published ? 'r1' : '',
    hasUnpublishedChanges: price.own && !same(price.published, price.steps),
  };
}

function write(version: unknown, steps: readonly string[]) {
  const now = price.own ? `v${price.version}` : '';
  if ((version ?? '') !== now) throw new ErpApiError('The rule was changed', 409);
  price.steps = steps;
  price.own = true;
  price.version += 1;
  return bundle();
}

/** Keeps the rule that comes with the ERP, unless `kept` says what a company made of it. */
export function keepPriceRule(kept: Partial<Kept> = {}): void {
  Object.assign(
    price,
    { steps: STANDARD, own: false, version: 0, published: null, rows: ROWS },
    kept,
  );
  answers({
    'GET /logic/catalog': () => ({ entries: [entry(PRICES, 'Price of a line')] }),
    [`GET /logic/${PRICES}`]: bundle,
    [`GET /logic/${PRICES}/platform-default`]: () => ({
      key: PRICES,
      source: 'platform_default',
      ...SCHEMAS,
      graph: graphOf(STANDARD),
      tables: [priceTable('platform-default')],
    }),
    [`GET /logic/${PRICES}/revisions`]: () => ({
      revisions: price.published
        ? [
            {
              id: 'r1',
              revisionNumber: 1,
              status: 'published',
              content: { graph: graphOf(price.published), tables: [priceTable('t1')] },
            },
          ]
        : [],
    }),
    [`PUT /logic/${PRICES}/graph`]: ({ version, graph }) =>
      write(
        version,
        (graph as { nodes: { id: string }[] }).nodes.map((node) => node.id),
      ),
    [`POST /logic/${PRICES}/steps/reset`]: ({ version, leaveOut = [] }) =>
      write(
        version,
        STEPS.filter((step) => !(leaveOut as string[]).includes(step.type)).map((step) => step.id),
      ),
    [`POST /logic/${PRICES}/publish`]: () => {
      price.published = price.steps;
      return { revision: { id: 'r1', status: 'published' } };
    },
  });
}
