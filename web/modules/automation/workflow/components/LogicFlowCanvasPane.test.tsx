// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { gridToJdm } from '../decision-table/jdm';
import { graphToJdm } from '../decision-graph/graph';
import { starterGraph } from '../decision-graph/graphEdit';
import { vocabulary } from '../lib/ruleFields';
import { LogicFlowCanvasPane } from './LogicFlowCanvasPane';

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

afterEach(cleanup);

describe('LogicFlowCanvasPane', () => {
  it('draws a decision tree, highlights trace path, and inspects branches on click', () => {
    const graph = starterGraph();
    const doc = graphToJdm(graph);
    render(
      <LogicFlowCanvasPane
        title="Discount tree"
        content={doc}
        words={WORDS}
        trace={[
          {
            nodeId: 'request',
            name: 'Start',
            type: 'inputNode',
            order: 0,
            input: { amount: 1500, customer_tier: 'gold' },
            output: { amount: 1500, customer_tier: 'gold' },
            duration: '0 ms',
            matchedRules: [],
            branches: [],
            changed: [],
          },
          {
            nodeId: 'switch',
            name: 'Order size',
            type: 'switchNode',
            order: 1,
            input: { amount: 1500 },
            output: { amount: 1500 },
            duration: '1 ms',
            matchedRules: [],
            branches: ['large'],
            changed: [],
          },
          {
            nodeId: 'large_orders',
            name: 'Large order discount',
            type: 'decisionTableNode',
            order: 2,
            input: { customer_tier: 'gold' },
            output: { discount_percent: 10, needs_approval: false },
            duration: '2 ms',
            matchedRules: ['gold'],
            branches: [],
            changed: [{ field: 'discount_percent', after: 10 }],
          },
        ]}
        duration="3 ms"
      />,
    );

    expect(screen.getByText(/Path taken · 3 steps · 3 ms/)).toBeTruthy();
    expect(screen.getByTestId('decision-tree-canvas')).toBeTruthy();
    // Auto-selects the deciding table so its matched row is visible right away.
    expect(screen.getByRole('heading', { name: 'Large order discount' })).toBeTruthy();
    expect(screen.getByText('Decided')).toBeTruthy();

    // Switch inspector back to overview and click the switch step.
    const inspector = within(screen.getByLabelText('Selected step logic'));
    fireEvent.click(inspector.getByRole('button', { name: 'All steps' }));
    fireEvent.click(inspector.getByRole('button', { name: /Order size/ }));
    expect(inspector.getByRole('heading', { name: 'Order size' })).toBeTruthy();
    expect(inspector.getByText('Taken')).toBeTruthy();
  });

  it('draws a single decision table as a full Start → Table → Answer flow with pipeline steps', () => {
    const content = gridToJdm(
      {
        hitPolicy: 'first',
        inputs: ['amount'],
        outputs: ['discount_percent'],
        rules: [
          {
            id: 'r1',
            when: { amount: { op: '>=', value: '100' } },
            then: { discount_percent: '15' },
          },
        ],
      },
      'Promo table',
    );
    render(
      <LogicFlowCanvasPane
        title="Promo table"
        content={content}
        words={WORDS}
        pipelineSteps={[
          {
            id: 'base',
            type: 'base-price',
            title: 'Base price',
            what: 'Reads product price',
            optional: false,
            without: '',
            tableId: '',
          },
          {
            id: 'table',
            type: 'decision-table',
            title: 'Your table',
            what: 'Evaluates your rows',
            optional: false,
            without: '',
            tableId: 't1',
          },
        ]}
      />,
    );

    expect(screen.getByLabelText('Rule pipeline steps')).toBeTruthy();
    expect(screen.getByText('Base price')).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'Promo table' })).toBeTruthy();
    expect(screen.getByText(/15/)).toBeTruthy();
  });

  it('supports toggling between Current and Proposed documents', () => {
    const current = gridToJdm(
      {
        hitPolicy: 'first',
        inputs: ['amount'],
        outputs: ['discount_percent'],
        rules: [
          {
            id: 'r1',
            when: { amount: { op: '>=', value: '100' } },
            then: { discount_percent: '5' },
          },
        ],
      },
      'Current rule',
    );
    const proposed = gridToJdm(
      {
        hitPolicy: 'first',
        inputs: ['amount'],
        outputs: ['discount_percent'],
        rules: [
          {
            id: 'r1',
            when: { amount: { op: '>=', value: '100' } },
            then: { discount_percent: '20' },
          },
        ],
      },
      'Proposed rule',
    );

    render(
      <LogicFlowCanvasPane
        title="Discount"
        content={proposed}
        contentLabel="Proposed"
        compareContent={current}
        compareLabel="Current"
        words={WORDS}
      />,
    );

    expect(screen.getByText(/20/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Current' }));
    expect(screen.getByText(/5/)).toBeTruthy();
  });
});
