// @vitest-environment happy-dom
import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { DecisionTableDoc } from '../decision-table/model';
import { vocabulary } from '../lib/ruleFields';
import { DecisionGraphEditor } from './DecisionGraphEditor';
import type { DecisionGraph, GraphNode } from './graph';
import { linkFrom, starterGraph, tableAsGraph } from './graphEdit';
import type { TraceStep } from './trace';
import { treeProblems, type StepProblem } from './treeProblems';
import { TreeSentences } from './TreeSentences';
import { treeWords } from './treeWords';

const WORDS = vocabulary(
  [
    {
      name: '',
      label: 'Order',
      fields: [
        { path: 'amount', label: 'Amount', kind: 'number' },
        { path: 'customer_tier', label: 'Customer tier', kind: 'text' },
      ],
    },
  ],
  [
    { path: 'discount_percent', label: 'Discount', kind: 'number' },
    { path: 'needs_approval', label: 'Needs approval', kind: 'yes_no' },
  ],
);

function edit(
  start: DecisionGraph,
  props: Partial<Parameters<typeof DecisionGraphEditor>[0]> = {},
) {
  const seen = { graph: start };
  const Host = () => {
    const [graph, setGraph] = useState(start);
    seen.graph = graph;
    return (
      <DecisionGraphEditor
        graph={graph}
        words={WORDS}
        roles={[]}
        problems={treeProblems(graph, treeWords(graph, WORDS))}
        onChange={setGraph}
        {...props}
      />
    );
  };
  render(<Host />);
  return seen;
}

const click = (name: string | RegExp) => fireEvent.click(screen.getByRole('button', { name }));
const step = (graph: DecisionGraph, name: string): GraphNode => {
  const found = graph.nodes.find((node) => node.name === name);
  if (!found) throw new Error(`No step ${name}`);
  return found;
};
const pick = (graph: DecisionGraph, name: string) =>
  fireEvent.change(screen.getByLabelText('Step to change'), {
    target: { value: name && step(graph, name).id },
  });
const picture = () => screen.getByTestId('decision-tree-canvas');
/** The card of a step in the picture. */
const card = (name: string) => {
  const found = [...picture().querySelectorAll<HTMLElement>('.react-flow__node')].find((el) =>
    el.querySelector('header')?.textContent?.startsWith(name),
  );
  if (!found) throw new Error(`No card for ${name}`);
  return found;
};

const press = (at: Element, key: string) => {
  fireEvent.keyDown(at, { key, code: key });
  fireEvent.keyUp(at, { key, code: key });
};
const choose = (name: string) => {
  act(() => card(name).focus());
  press(card(name), 'Enter');
};
const chosen = () => screen.getByLabelText<HTMLSelectElement>('Step to change').value;

afterEach(cleanup);

describe('the tree editor', () => {
  it('draws every step with what it does, and names the ways out of a split', () => {
    edit(starterGraph());
    expect(card('Order size').textContent).toContain('Amount is at least 1,000');
    expect(card('Order size').textContent).toContain('In every other case');
    expect(card('Large order discount')).toBeTruthy();
    expect(card('Standard terms').textContent).toContain('Discount');
    expect(screen.getByText('Complete')).toBeTruthy();
  });

  it('adds a step after the chosen one, and says what is left to finish', () => {
    const seen = edit(starterGraph());
    pick(seen.graph, 'Large order discount');
    click('Add a split');
    const added = step(seen.graph, 'Split');
    expect(chosen()).toBe(added.id);
    // Its table leads to the answer already, so the split is not put in between.
    expect(linkFrom(seen.graph, 'large_orders')?.target).toBe('response');
    expect(screen.getByText(/to finish$/)).toBeTruthy();

    fireEvent.change(screen.getByLabelText('Way 1 goes to'), { target: { value: 'response' } });
    expect(
      linkFrom(seen.graph, added.id, added.kind === 'switch' ? added.branches[0]?.id : ''),
    ).toMatchObject({ target: 'response' });
  });

  it('links a new step to the chosen one when that leads nowhere yet', () => {
    const seen = edit({ ...starterGraph(), edges: [] });
    pick(seen.graph, 'Standard terms');
    click('Add a table');
    expect(linkFrom(seen.graph, 'small_orders')?.target).toBe(step(seen.graph, 'Table').id);
  });

  it('brings a deleted step back with its links', async () => {
    const seen = edit(starterGraph());
    pick(seen.graph, 'Large order discount');
    act(() => screen.getByRole('button', { name: 'Delete Large order discount' }).focus());
    click('Delete Large order discount');
    expect(seen.graph.nodes.some((node) => node.id === 'large_orders')).toBe(false);
    expect(seen.graph.edges.some((edge) => edge.target === 'large_orders')).toBe(false);
    expect(screen.getByText('“Large order discount” was deleted.')).toBeTruthy();
    await waitFor(() => expect(document.activeElement).not.toBe(document.body));
    expect(screen.getByLabelText('The chosen step').contains(document.activeElement)).toBe(true);

    click('Undo');
    expect(seen.graph.nodes.some((node) => node.id === 'large_orders')).toBe(true);
    expect(linkFrom(seen.graph, 'switch', 'large')?.target).toBe('large_orders');
    expect(chosen()).toBe('large_orders');
    expect(screen.queryByRole('button', { name: 'Undo' })).toBeNull();
  });

  it('brings a deleted way of a split back', () => {
    const seen = edit(starterGraph());
    pick(seen.graph, 'Order size');
    click('Remove way 1');
    expect(screen.getByText('A way out of “Order size” was deleted.')).toBeTruthy();
    click('Undo');
    expect(linkFrom(seen.graph, 'switch', 'large')?.target).toBe('large_orders');
  });

  it('is chosen in the picture, also when a step after it was chosen before', async () => {
    edit(starterGraph());
    choose('Standard terms');
    await waitFor(() => expect(chosen()).toBe('small_orders'));
    choose('Order size');
    await waitFor(() => expect(chosen()).toBe('switch'));
  });

  it('deletes the step chosen in the picture, but never the start or the answer', async () => {
    const seen = edit(starterGraph());
    choose('Start');
    await waitFor(() => expect(chosen()).toBe('request'));
    expect(screen.queryByRole('button', { name: 'Delete Start' })).toBeNull();
    press(document.body, 'Delete');
    await act(async () => {});
    expect(seen.graph.nodes).toHaveLength(5);

    choose('Standard terms');
    await waitFor(() => expect(chosen()).toBe('small_orders'));
    press(document.body, 'Delete');
    expect(await screen.findByText('“Standard terms” was deleted.')).toBeTruthy();
    expect(seen.graph.nodes.map((node) => node.id)).toEqual([
      'request',
      'switch',
      'large_orders',
      'response',
    ]);
    click('Undo');
    expect(seen.graph.edges).toHaveLength(5);
    expect(chosen()).toBe('small_orders');
  });

  it('moves to the step a problem is in', () => {
    const onArrived = vi.fn();
    const problem: StepProblem = {
      nodeId: 'small_orders',
      message: 'Standard terms sets no values.',
    };
    edit(starterGraph(), { goTo: problem, onArrived });
    expect(chosen()).toBe('small_orders');
    expect(document.activeElement).toBe(screen.getByLabelText('The chosen step'));
    expect(onArrived).toHaveBeenCalled();
  });

  it('lights up the way the last try took', () => {
    const graph = starterGraph();
    const trace: TraceStep[] = [
      ['request', []],
      ['switch', ['otherwise']],
      ['small_orders', []],
      ['response', []],
    ].map(([nodeId, branches], order) => ({
      nodeId: nodeId as string,
      name: '',
      type: '',
      order,
      input: null,
      output: null,
      duration: '',
      matchedRules: [],
      branches: branches as string[],
      changed: [],
    }));
    edit(graph, { run: { on: graph, trace } });
    const ran = (name: string) =>
      card(name).querySelector('[data-step-kind]')?.getAttribute('data-ran');
    expect(ran('Standard terms')).toBe('true');
    expect(ran('Large order discount')).toBe('false');
  });
});

describe('a tree read out', () => {
  const TABLE: DecisionTableDoc = {
    hitPolicy: 'first',
    inputs: ['amount'],
    outputs: ['discount_percent'],
    rules: [
      { id: 'a', when: { amount: { op: '>', value: '500' } }, then: { discount_percent: '5' } },
    ],
  };

  it('says step by step what is asked and where it leads', () => {
    render(<TreeSentences graph={starterGraph()} words={WORDS} />);
    const steps = within(screen.getByRole('list', { name: 'The steps of the rule' })).getAllByRole(
      'listitem',
    );
    expect(steps[0]?.textContent).toContain('1. Order size');
    expect(steps[0]?.textContent).toContain('If Amount is at least 1,000: Large order discount');
    expect(steps[0]?.textContent).toContain('In every other case: Standard terms');
    expect(screen.getByText('3. Standard terms')).toBeTruthy();
  });

  it('says which step comes after a table that does not answer', () => {
    const graph = tableAsGraph(TABLE, 'Discount by amount');
    const terms = step(starterGraph(), 'Standard terms');
    render(
      <TreeSentences
        graph={{
          nodes: [...graph.nodes, terms],
          edges: [
            { id: 'a', source: 'request', target: 'table' },
            { id: 'b', source: 'table', target: terms.id },
            { id: 'c', source: terms.id, target: 'response' },
          ],
        }}
        words={WORDS}
      />,
    );
    expect(screen.getByText('Goes on to:').textContent).toBe('Goes on to: Standard terms');
  });

  it('shows the picture to whoever asks, without a way to change it', () => {
    render(<TreeSentences graph={starterGraph()} words={WORDS} />);
    expect(screen.queryByTestId('decision-tree-canvas')).toBeNull();
    click('Show it as a picture');
    expect(card('Order size')).toBeTruthy();
    expect(card('Order size').className).not.toContain('draggable');
    click('Hide the picture');
    expect(screen.queryByTestId('decision-tree-canvas')).toBeNull();
  });
});
