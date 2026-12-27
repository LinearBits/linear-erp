// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { vocabulary } from '../lib/ruleFields';
import type { DecisionGraph, GraphNode, SwitchNode } from './graph';
import { starterGraph } from './graphEdit';
import { StepInspector } from './StepInspector';

const WORDS = vocabulary(
  [
    {
      name: '',
      label: 'Sales order',
      fields: [
        { path: 'total', label: 'Total', kind: 'number' },
        {
          path: 'status',
          label: 'Status',
          kind: 'text',
          options: [
            { value: 'draft', label: 'Draft' },
            { value: 'confirmed', label: 'Confirmed' },
          ],
        },
      ],
    },
  ],
  [{ path: 'priority', label: 'Priority', kind: 'text' }],
  { loose: true },
);

const GATE: SwitchNode = {
  id: 'size',
  kind: 'switch',
  name: 'Order size',
  position: { x: 0, y: 0 },
  extra: {},
  hitPolicy: 'first',
  branches: [
    { id: 'big', condition: '', tests: [{ field: 'total', cell: { op: '>=', value: '1000' } }] },
    { id: 'rest', condition: '' },
  ],
};

const GRAPH: DecisionGraph = {
  ...starterGraph(),
  nodes: [...starterGraph().nodes.filter((node) => node.kind !== 'switch'), GATE],
  edges: [{ id: 'a', source: 'size', target: 'large_orders', branch: 'big' }],
};

function inspect(step: GraphNode) {
  const spies = { onChange: vi.fn(), onRemoveBranch: vi.fn(), onDelete: vi.fn(), onLink: vi.fn() };
  render(
    <StepInspector step={step} graph={GRAPH} words={WORDS} roles={[]} problems={[]} {...spies} />,
  );
  return spies;
}

const lastBranches = (onChange: ReturnType<typeof vi.fn>) =>
  (onChange.mock.calls.at(-1)?.[0] as SwitchNode).branches;

afterEach(cleanup);

describe('StepInspector', () => {
  it('asks a way by the names of its fields', () => {
    const { onChange } = inspect(GATE);
    fireEvent.change(screen.getByLabelText('Way 1, condition 1 value'), {
      target: { value: '500' },
    });
    expect(lastBranches(onChange)[0]?.tests).toEqual([
      { field: 'total', cell: { op: '>=', value: '500' } },
    ]);
    fireEvent.change(screen.getByLabelText('Way 1, condition 1: field'), {
      target: { value: 'status' },
    });
    expect(lastBranches(onChange)[0]?.tests).toEqual([
      { field: 'status', cell: { op: 'any', value: '' } },
    ]);
  });

  it('writes a way as an expression and back', () => {
    const { onChange } = inspect(GATE);
    const [write] = screen.getAllByRole('button', { name: 'Write it as an expression' });
    fireEvent.click(write as HTMLElement);
    expect(lastBranches(onChange)[0]).toMatchObject({ condition: 'total >= 1000' });
    expect(lastBranches(onChange)[0]?.tests).toBeUndefined();
  });

  it('moves and removes the ways of a split', () => {
    const { onChange, onRemoveBranch } = inspect(GATE);
    fireEvent.click(screen.getByRole('button', { name: 'Move way 2 up' }));
    expect(lastBranches(onChange).map((b) => b.id)).toEqual(['rest', 'big']);
    fireEvent.click(screen.getByRole('button', { name: 'Remove way 1' }));
    expect(onRemoveBranch).toHaveBeenCalledWith(GATE, 'big');
  });

  it('adds a way before the one for every other case', () => {
    const { onChange } = inspect(GATE);
    fireEvent.click(screen.getByRole('button', { name: 'Add a way' }));
    const branches = lastBranches(onChange);
    expect(branches).toHaveLength(3);
    expect(branches.at(-1)?.id).toBe('rest');
  });

  it('links a way to its next step without drawing a line', () => {
    const { onLink } = inspect(GATE);
    const next = screen.getByLabelText<HTMLSelectElement>('Way 1 goes to');
    expect(next.value).toBe('large_orders');
    fireEvent.change(next, { target: { value: 'response' } });
    expect(onLink).toHaveBeenCalledWith('size', 'big', 'response');
    fireEvent.change(screen.getByLabelText('Way 2 goes to'), { target: { value: 'small_orders' } });
    expect(onLink).toHaveBeenCalledWith('size', 'rest', 'small_orders');
  });

  it('changes the rows of a table, and lets it pass on what came in', () => {
    const [table] = GRAPH.nodes.filter((node) => node.kind === 'table');
    if (table?.kind !== 'table') throw new Error('the starter tree has a table');
    const { onChange } = inspect(table);
    fireEvent.change(screen.getByLabelText('Row 1 Customer tier value'), {
      target: { value: 'silver' },
    });
    const changed = onChange.mock.calls.at(-1)?.[0] as typeof table;
    expect(changed.table?.rules[0]?.when['customer_tier']).toEqual({ op: '==', value: 'silver' });
    fireEvent.click(screen.getByRole('switch', { name: /^Pass on what came in/ }));
    expect(onChange.mock.calls.at(-1)?.[0]).toMatchObject({ id: table.id, passThrough: true });
  });

  it('says why a table stays as it is stored', () => {
    const [table] = GRAPH.nodes.filter((node) => node.kind === 'table');
    if (table?.kind !== 'table') throw new Error('the starter tree has a table');
    inspect({ ...table, table: null, raw: {}, reason: 'two columns read the same field' });
    expect(screen.getByText('This table stays as it is stored')).toBeTruthy();
    expect(screen.getByText(/two columns read the same field/)).toBeTruthy();
    expect(screen.queryByRole('region', { name: 'Decision table' })).toBeNull();
  });

  it('sets an answer of the rule, or a value under a name of its own', () => {
    const step: GraphNode = {
      id: 'small_orders',
      kind: 'expression',
      name: 'Terms',
      position: { x: 0, y: 0 },
      extra: {},
      passThrough: false,
      rows: [{ id: 'r', key: 'priority', value: '' }],
    };
    const { onChange } = inspect(step);
    const list = screen.getByRole('list', { name: 'Values set by Terms' });
    fireEvent.change(within(list).getByLabelText('Value 1'), { target: { value: 'high' } });
    expect(onChange.mock.calls.at(-1)?.[0].rows).toEqual([
      { id: 'r', key: 'priority', value: 'high' },
    ]);
    fireEvent.change(within(list).getByLabelText('Value 1: what it sets'), {
      target: { value: 'own:' },
    });
    fireEvent.change(within(list).getByLabelText('Value 1: its name'), {
      target: { value: 'fee' },
    });
    expect(onChange.mock.calls.at(-1)?.[0].rows[0]).toMatchObject({ key: 'fee' });
  });
});
