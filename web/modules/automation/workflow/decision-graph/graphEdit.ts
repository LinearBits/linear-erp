import { nextRuleId, type DecisionTableDoc } from '../decision-table/model';
import {
  freshId,
  KIND_LABEL,
  type DecisionGraph,
  type ExpressionNode,
  type GraphNode,
  type GraphNodeKind,
  type GraphPosition,
  type RequestNode,
  type ResponseNode,
  type SwitchNode,
  type TableNode,
} from './graph';

/** Building and changing a decision tree: new steps, starter trees, links. */

const EMPTY_TABLE: DecisionTableDoc = {
  hitPolicy: 'first',
  inputs: ['amount'],
  outputs: ['result'],
  rules: [{ id: nextRuleId(), when: { amount: { op: 'any', value: '' } }, then: { result: '' } }],
};

/** A new step of `kind` at `position`, named for its kind. */
export function newNode(kind: GraphNodeKind, position: GraphPosition): GraphNode {
  const base = { id: freshId(kind), name: KIND_LABEL[kind], position, extra: {} };
  switch (kind) {
    case 'request':
    case 'response':
      return { ...base, kind };
    case 'switch':
      return {
        ...base,
        kind,
        hitPolicy: 'first',
        branches: [
          { id: freshId('branch'), condition: 'amount > 1000' },
          { id: freshId('branch'), condition: '' },
        ],
      };
    case 'table':
      return { ...base, kind, passThrough: false, table: EMPTY_TABLE, raw: null };
    case 'expression':
      return {
        ...base,
        kind,
        passThrough: true,
        rows: [{ id: freshId('expr'), key: 'total', value: 'amount * quantity' }],
      };
  }
}

/** The one-table document (`gridToJdm`'s shape) as a tree, to grow branches from. */
export function tableAsGraph(doc: DecisionTableDoc, name: string): DecisionGraph {
  const request: RequestNode = {
    id: 'request',
    kind: 'request',
    name: 'Request',
    position: { x: 80, y: 200 },
    extra: {},
  };
  const table: TableNode = {
    id: 'table',
    kind: 'table',
    name: name.trim() || 'Decision table',
    position: { x: 380, y: 200 },
    passThrough: false,
    table: doc,
    raw: null,
    extra: {},
  };
  const response: ResponseNode = {
    id: 'response',
    kind: 'response',
    name: 'Response',
    position: { x: 680, y: 200 },
    extra: {},
  };
  return {
    nodes: [request, table, response],
    edges: [
      { id: 'request-table', source: 'request', target: 'table' },
      { id: 'table-response', source: 'table', target: 'response' },
    ],
  };
}

/**
 * A starter tree: the request goes to a switch that sends large orders to a
 * decision table and everything else to an expression, both answering the
 * response.
 */
export function starterGraph(): DecisionGraph {
  const request: RequestNode = {
    id: 'request',
    kind: 'request',
    name: 'Request',
    position: { x: 40, y: 200 },
    extra: {},
  };
  const gate: SwitchNode = {
    id: 'switch',
    kind: 'switch',
    name: 'Order size',
    position: { x: 300, y: 200 },
    hitPolicy: 'first',
    branches: [
      { id: 'large', condition: 'amount >= 1000' },
      { id: 'otherwise', condition: '' },
    ],
    extra: {},
  };
  const table: TableNode = {
    id: 'large_orders',
    kind: 'table',
    name: 'Large order discount',
    position: { x: 600, y: 80 },
    passThrough: false,
    table: {
      hitPolicy: 'first',
      inputs: ['customer_tier'],
      outputs: ['discount_percent', 'needs_approval'],
      rules: [
        {
          id: 'gold',
          when: { customer_tier: { op: '==', value: 'gold' } },
          then: { discount_percent: '10', needs_approval: 'false' },
        },
        {
          id: 'others',
          when: { customer_tier: { op: 'any', value: '' } },
          then: { discount_percent: '5', needs_approval: 'true' },
        },
      ],
    },
    raw: null,
    extra: {},
  };
  const small: ExpressionNode = {
    id: 'small_orders',
    kind: 'expression',
    name: 'Standard terms',
    position: { x: 600, y: 330 },
    passThrough: false,
    rows: [
      { id: 'discount', key: 'discount_percent', value: '0' },
      { id: 'approval', key: 'needs_approval', value: 'false' },
    ],
    extra: {},
  };
  const response: ResponseNode = {
    id: 'response',
    kind: 'response',
    name: 'Response',
    position: { x: 920, y: 200 },
    extra: {},
  };
  return {
    nodes: [request, gate, table, small, response],
    edges: [
      { id: 'request-switch', source: 'request', target: 'switch' },
      { id: 'switch-large', source: 'switch', target: 'large_orders', branch: 'large' },
      { id: 'switch-small', source: 'switch', target: 'small_orders', branch: 'otherwise' },
      { id: 'large-response', source: 'large_orders', target: 'response' },
      { id: 'small-response', source: 'small_orders', target: 'response' },
    ],
  };
}

/** The sample request the starter tree answers. */
export const STARTER_SCENARIO = { amount: 2400, customer_tier: 'gold' } as const;

/** The graph with `node` replacing the step of the same id. */
export function replaceNode(graph: DecisionGraph, node: GraphNode): DecisionGraph {
  return { ...graph, nodes: graph.nodes.map((n) => (n.id === node.id ? node : n)) };
}

/** The graph without the step `id` and the links that touched it. */
export function removeNode(graph: DecisionGraph, id: string): DecisionGraph {
  return {
    nodes: graph.nodes.filter((n) => n.id !== id),
    edges: graph.edges.filter((e) => e.source !== id && e.target !== id),
  };
}

/**
 * The graph with a link from `source` (its `branch`, for a switch) to
 * `target`. A switch branch and any other step lead to one next step, so a
 * link already leaving there is replaced; a link into the request, out of the
 * response, or to the step itself is refused (the graph is returned as it was).
 */
export function connect(
  graph: DecisionGraph,
  source: string,
  target: string,
  branch?: string | null,
): DecisionGraph {
  const from = graph.nodes.find((n) => n.id === source);
  const to = graph.nodes.find((n) => n.id === target);
  if (!from || !to || source === target) return graph;
  if (to.kind === 'request' || from.kind === 'response') return graph;
  const isSwitch = from.kind === 'switch';
  if (isSwitch && !from.branches.some((b) => b.id === branch)) return graph;
  const kept = graph.edges.filter((e) =>
    isSwitch ? !(e.source === source && e.branch === branch) : e.source !== source,
  );
  return {
    ...graph,
    edges: [
      ...kept,
      { id: freshId('edge'), source, target, ...(isSwitch && branch ? { branch } : {}) },
    ],
  };
}

/** The graph without the switch branch and its link. */
export function removeBranch(
  graph: DecisionGraph,
  node: SwitchNode,
  branchId: string,
): DecisionGraph {
  const next: SwitchNode = { ...node, branches: node.branches.filter((b) => b.id !== branchId) };
  return {
    nodes: graph.nodes.map((n) => (n.id === node.id ? next : n)),
    edges: graph.edges.filter((e) => !(e.source === node.id && e.branch === branchId)),
  };
}
