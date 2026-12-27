// @vitest-environment happy-dom
import { cleanup, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it } from 'vitest';
import {
  answers,
  entry,
  fails,
  openWorkspace,
  ORDER_GUIDE,
  press,
  show,
  stored,
} from './ruleServer.testkit';
import LogicStudioPage from './LogicStudioPage';

const ORDERS = 'record.salesorder.create';
const RUNS = `GET /logic/${ORDERS}/executions`;
const PATH = '/erp/workflow/logic-studio';
const open = () => show(PATH, <LogicStudioPage />, `${PATH}?rule=${ORDERS}&tab=executions`);
const runs = () =>
  within(screen.getByRole('list', { name: 'What the rule decided' })).getAllByRole('listitem');

const run = (over: Readonly<Record<string, unknown>>) => ({
  id: '0f8fad5b-d9cb-469f-a165-70867728950e',
  logicKey: ORDERS,
  status: 'success',
  input: { total: 5000 },
  output: { allowed: false, message: 'Ask the manager' },
  trace: { source: 'company', revision_id: 'r1', decision_path: [] },
  createdAt: '2026-12-20T10:00:00Z',
  entityType: 'SalesOrder',
  entityId: 'so-7',
  ...over,
});

beforeEach(() => {
  openWorkspace();
  answers({
    'GET /logic/catalog': () => ({
      entries: [
        entry(ORDERS, 'Large orders', {
          source: 'company_override',
          hook: { when: 'When a sales order is created' },
        }),
      ],
    }),
    [`GET /logic/${ORDERS}`]: () => ({
      key: ORDERS,
      source: 'company_override',
      tables: [
        stored(
          't1',
          'Large orders',
          ['total'],
          ['allowed', 'message'],
          [['> 1000', 'false', '"Ask the manager"']],
        ),
      ],
      publishedRevisionId: 'r1',
    }),
    [`GET /logic/${ORDERS}/guide`]: () => ORDER_GUIDE,
    'names SalesOrder': () => [{ id: 'so-7', number: 'SO-0007' }],
  });
});
afterEach(cleanup);

it('says for each run which record it was about, what was decided and which row did', async () => {
  answers({
    [RUNS]: () => ({
      executions: [
        run({
          trace: {
            source: 'company',
            revision_id: 'r1',
            decision_path: [
              {
                nodeId: 'table',
                nodeName: 'Large orders',
                nodeType: 'decisionTableNode',
                matchedRules: ['row1'],
              },
            ],
          },
        }),
        run({ id: 'b', status: 'error', error: 'No total', output: {}, entityId: '' }),
      ],
    }),
  });
  await open();
  const [refused, failed] = runs();
  expect(refused?.textContent).toContain('SO-0007');
  expect(refused?.textContent).toContain('Ask the manager');
  expect(refused?.textContent).toContain('Row 1 decided. If Total is more than 1,000');
  expect(refused?.textContent).not.toContain('0f8fad5b');
  expect(refused?.querySelector('time')).toBeTruthy();
  expect(failed?.textContent).toContain('No total');
});

it('tells a try of the draft from what the rule decided', async () => {
  answers({
    [RUNS]: () => ({
      executions: [
        run({ trace: { source: 'company', decision_path: [] } }),
        run({ id: 'b', trace: { source: 'company', revision_id: 'r1' } }),
      ],
    }),
  });
  await open();
  expect(runs().map((each) => each.textContent.includes('A try of the draft'))).toEqual([
    true,
    false,
  ]);
});

it('does not pass a failed read off as a rule that never decided', async () => {
  answers({ [RUNS]: fails('The server is away.') });
  await open();
  expect(screen.getByText('Could not load what the rule decided.')).toBeTruthy();
  expect(screen.queryByText('It has not decided anything yet')).toBeNull();
  answers({ [RUNS]: () => ({ executions: [] }) });
  await press('Try again');
  expect(screen.getByText('It has not decided anything yet')).toBeTruthy();
});
