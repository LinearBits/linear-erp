import { screen } from '@testing-library/react';
import {
  answers,
  entry,
  fails,
  openWorkspace,
  ORDER_GUIDE,
  PLACES,
  show,
  stored,
  toast,
} from './ruleServer.testkit';
import LogicStudioPage from './LogicStudioPage';

/** Two rules for the tests of the page of one rule: the credit check of the ERP, and one of the company's own. */

export const PATH = '/erp/workflow/logic-studio';
export const openRule = (query: string, state?: unknown) =>
  show(PATH, <LogicStudioPage />, { pathname: PATH, search: query, state });

export const CREDIT = 'sales.credit_check';
export const ORDERS = 'record.salesorder.create';

const CREDIT_ROWS = [
  ['> 500', '"standard"', 'false', '"Ask the office first"'],
  ['', '', 'true', '""'],
];
export const creditTable = (id: string, rows = CREDIT_ROWS) =>
  stored(id, 'Credit check', ['amount', 'customer_tier'], ['allowed', 'message'], rows);
export const CREDIT_RULE = {
  key: CREDIT,
  title: 'Credit check',
  source: 'platform_default',
  tables: [creditTable('standard')],
  inputSchema: {
    properties: {
      amount: { type: 'number', title: 'Amount of the sale' },
      customer_tier: { type: 'string', title: 'Customer tier', enum: ['standard', 'vip'] },
    },
  },
  outputSchema: {
    properties: {
      allowed: { type: 'boolean', title: 'Allowed' },
      message: { type: 'string', title: 'Message' },
    },
  },
  publishedRevisionId: '',
  hasUnpublishedChanges: false,
};

export const orderTable = (limit = 1000, version = 1) => ({
  ...stored(
    't1',
    'Large orders',
    ['total'],
    ['allowed', 'message'],
    [[`> ${limit}`, 'false', '"Ask the manager"']],
  ),
  version,
});
export const ORDER_RULE = {
  key: ORDERS,
  title: 'Large orders',
  source: 'company_override',
  tables: [orderTable()],
  publishedRevisionId: 'r1',
  hasUnpublishedChanges: false,
};

type Rule = Readonly<Record<string, unknown>>;

/** What the server keeps now; a test puts another version in its place. Null: nobody made the rule. */
export const kept: { credit: Rule; orders: Rule | null } = {
  credit: CREDIT_RULE,
  orders: ORDER_RULE,
};

export function keepTwoRules(): void {
  openWorkspace();
  kept.credit = CREDIT_RULE;
  kept.orders = ORDER_RULE;
  answers({
    'GET /logic/catalog': () => ({
      entries: [
        entry(CREDIT, 'Credit check', { description: 'Whether a customer may buy on credit' }),
        ...(kept.orders
          ? [
              entry(ORDERS, 'Large orders', {
                source: 'company_override',
                hook: { when: 'When a sales order is created', entity: 'SalesOrder' },
              }),
            ]
          : []),
      ],
    }),
    'GET /logic/places': () => PLACES,
    [`GET /logic/${CREDIT}`]: () => kept.credit,
    [`GET /logic/${ORDERS}`]: () => kept.orders ?? fails('No such rule', 404)({}),
    [`GET /logic/${ORDERS}/guide`]: () => ORDER_GUIDE,
  });
}

export const region = (name: string | RegExp) => screen.getByRole('region', { name });
export const cell = (name: string) => screen.getByLabelText<HTMLInputElement>(name);
export const said = (words: RegExp) => screen.queryAllByText(words).length > 0;
export const lastToast = () => toast.mock.calls.at(-1);
