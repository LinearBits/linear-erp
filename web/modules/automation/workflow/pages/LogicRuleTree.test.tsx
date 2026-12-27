// @vitest-environment happy-dom
import { cleanup, fireEvent, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { graphToJdm } from '../decision-graph/graph';
import { starterGraph } from '../decision-graph/graphEdit';
import { answers, button, press, refuse, sent, settled, type, writes } from './ruleServer.testkit';
import { cell, keepTwoRules, kept, openRule, ORDER_RULE, ORDERS, region } from './rulePage.testkit';

beforeEach(keepTwoRules);
afterEach(cleanup);

const SAVE = 'PUT /decision-tables/t1';
const canvas = () => screen.queryByTestId('decision-tree-canvas');
/** Picks from a list by what the person reads. */
const pick = (label: string, option: string) => {
  const list = screen.getByLabelText<HTMLSelectElement>(label);
  const found = [...list.options].find((o) => o.textContent === option);
  if (!found) throw new Error(`${label} has no ${option}`);
  type(label, found.value);
};
const keepDocument = (content: unknown) => {
  kept.orders = {
    ...ORDER_RULE,
    tables: [{ id: 't1', name: 'Large orders', version: 1, content }],
  };
};

describe('a rule as a decision tree', () => {
  it('is made from the table, and goes back to it while it is one table', async () => {
    await openRule(`?rule=${ORDERS}`);
    await press('Turn it into a tree');
    expect(canvas()).toBeTruthy();
    expect(document.activeElement).toBe(button('Show it as a table'));
    await press('Show it as a table');
    expect(canvas()).toBeNull();
    expect(cell('Row 1 Total value').value).toBe('1000');
  });

  it('is saved once every step leads somewhere', async () => {
    answers({ [SAVE]: () => ({ id: 't1', version: 2 }) });
    await openRule(`?rule=${ORDERS}`);
    await press('Turn it into a tree');
    await press('Add a split');
    await press('Save');
    expect(writes()).toEqual([]);
    const blockers = screen.getByRole('list', { name: 'Before you can save' });
    expect(blockers.textContent).toContain('No step leads to Split.');
    const [show] = within(blockers).getAllByRole('button', { name: 'Show Split' });
    fireEvent.click(show!);
    await settled();
    expect(document.activeElement).toBe(screen.getByLabelText('The chosen step'));

    expect(screen.getByLabelText<HTMLSelectElement>('Way 1, condition 1: field').value).toBe(
      'total',
    );
    type('Way 1, condition 1 operator', '>=');
    type('Way 1, condition 1 value', '500');
    pick('Way 1 goes to', 'Large orders');
    pick('Way 2 goes to', 'Answer');
    pick('Step to change', 'Start');
    pick('Then go to', 'Split');
    expect(screen.queryByRole('list', { name: 'Before you can save' })).toBeNull();
    await press('Save');
    expect(writes()).toEqual([SAVE]);
    const { nodes } = sent(SAVE)?.['content'] as { nodes: { type: string; content?: unknown }[] };
    expect(nodes.map((node) => node.type)).toEqual([
      'inputNode',
      'decisionTableNode',
      'outputNode',
      'switchNode',
    ]);
    expect(nodes[3]?.content).toMatchObject({
      statements: [{ condition: 'total >= 500' }, { condition: '' }],
    });
  });

  it('starts a second table like a new rule', async () => {
    await openRule(`?rule=${ORDERS}`);
    await press('Turn it into a tree');
    await press('Add a table');
    const table = screen.getByRole('table', { name: 'Rows of the rule' });
    expect(within(table).getByRole('columnheader', { name: /Total/ })).toBeTruthy();
    expect(within(table).getByRole('columnheader', { name: /Message when refused/ })).toBeTruthy();
  });

  it('is read out to somebody who may only look, with its picture', async () => {
    keepDocument(graphToJdm(starterGraph()));
    refuse('workflowlogic:edit');
    await openRule(`?rule=${ORDERS}`);
    const steps = screen.getByRole('list', { name: 'The steps of the rule' });
    expect(within(steps).getByText('1. Order size')).toBeTruthy();
    await press('Show it as a picture');
    expect(canvas()).toBeTruthy();
    expect(button('Add a split')).toBeNull();
  });

  it('stays as it is stored when this page cannot show it', async () => {
    keepDocument({
      nodes: [
        { id: 'a', type: 'inputNode', name: 'Request' },
        { id: 'b', type: 'functionNode', name: 'Script', content: 'export const handler = 1' },
        { id: 'c', type: 'outputNode', name: 'Response' },
      ],
      edges: [
        { id: '1', sourceId: 'a', targetId: 'b', type: 'edge' },
        { id: '2', sourceId: 'b', targetId: 'c', type: 'edge' },
      ],
    });
    await openRule(`?rule=${ORDERS}`);
    expect(screen.getByText('This table cannot be changed here')).toBeTruthy();
    expect(button('Save')).toBeNull();
    expect(button('Turn it into a tree')).toBeNull();
    expect(region(/^Your version|^The rule/)).toBeTruthy();
  });
});
