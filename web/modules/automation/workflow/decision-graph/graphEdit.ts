import { formatList } from '@erp/kit/format';
import { ANY_VALUE } from '../decision-table/conditions';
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
  type SwitchBranch,
  type SwitchNode,
  type TableNode,
} from './graph';

/** Building and changing a decision tree: new steps, starter trees, links. */

/** What a new step starts with: a field the rule reads, one it answers, and a first table. */
export interface StepStart {
  readonly field: string;
  readonly answer: string;
  readonly table?: DecisionTableDoc | undefined;
}

const PLAIN_START: StepStart = { field: 'amount', answer: 'result' };

const startTable = ({ field, answer, table }: StepStart): DecisionTableDoc =>
  table ?? {
    hitPolicy: 'first',
    inputs: [field],
    outputs: [answer],
    rules: [{ id: nextRuleId(), when: { [field]: ANY_VALUE }, then: { [answer]: '' } }],
  };

/** A way out of a split that asks one thing of `field`, still to be said. */
export const newBranch = (field: string): SwitchBranch => ({
  id: freshId('branch'),
  condition: '',
  tests: [{ field, cell: ANY_VALUE }],
});

/** A new step of `kind` at `position`, named for its kind. */
export function newNode(
  kind: GraphNodeKind,
  position: GraphPosition,
  start: StepStart = PLAIN_START,
): GraphNode {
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
        branches: [newBranch(start.field), { id: freshId('branch'), condition: '' }],
      };
    case 'table':
      return { ...base, kind, passThrough: false, table: startTable(start), raw: null };
    case 'expression':
      return {
        ...base,
        kind,
        passThrough: true,
        rows: [{ id: freshId('expr'), key: start.answer, value: '' }],
      };
  }
}

/** The one-table document (`gridToJdm`'s shape) as a tree, to grow branches from. */
export function tableAsGraph(doc: DecisionTableDoc, name: string): DecisionGraph {
  const request: RequestNode = {
    id: 'request',
    kind: 'request',
    name: KIND_LABEL.request,
    position: { x: 80, y: 200 },
    extra: {},
  };
  const table: TableNode = {
    id: 'table',
    kind: 'table',
    name: name.trim() || KIND_LABEL.table,
    position: { x: 380, y: 200 },
    passThrough: false,
    table: doc,
    raw: null,
    extra: {},
  };
  const response: ResponseNode = {
    id: 'response',
    kind: 'response',
    name: KIND_LABEL.response,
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
 * An example tree: a split sends large orders to a table and every other one
 * to set values, and both lead to the answer.
 */
export function starterGraph(): DecisionGraph {
  const request: RequestNode = {
    id: 'request',
    kind: 'request',
    name: KIND_LABEL.request,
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
      {
        id: 'large',
        condition: 'amount >= 1000',
        tests: [{ field: 'amount', cell: { op: '>=', value: '1000' } }],
      },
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
    name: KIND_LABEL.response,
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

/** The graph with `node` replacing the step of the same id. */
export function replaceNode(graph: DecisionGraph, node: GraphNode): DecisionGraph {
  return { ...graph, nodes: graph.nodes.map((n) => (n.id === node.id ? node : n)) };
}

/** Whether a step can go: a tree keeps one start and one answer, which nothing adds again. */
export const canRemove = (graph: DecisionGraph, step: GraphNode): boolean =>
  (step.kind !== 'request' && step.kind !== 'response') ||
  graph.nodes.filter((node) => node.kind === step.kind).length > 1;

/** What a change deletes, in a sentence; null when every step and way is still there. */
export function deletedBy(before: DecisionGraph, after: DecisionGraph): string | null {
  const left = new Map(after.nodes.map((node) => [node.id, node]));
  const gone = before.nodes.filter((node) => !left.has(node.id));
  if (gone.length > 0) {
    const names = formatList(gone.map((node) => `“${node.name}”`));
    return `${names} ${gone.length === 1 ? 'was' : 'were'} deleted.`;
  }
  const split = before.nodes.find((node) => {
    const now = left.get(node.id);
    return (
      node.kind === 'switch' && now?.kind === 'switch' && now.branches.length < node.branches.length
    );
  });
  return split ? `A way out of “${split.name}” was deleted.` : null;
}

/** The graph without the step `id` and the links that touched it. */
export function removeNode(graph: DecisionGraph, id: string): DecisionGraph {
  return {
    ...graph,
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

/** The steps in the order a request meets them; ones nothing leads to come last. */
export function stepsInOrder(graph: DecisionGraph): readonly GraphNode[] {
  const byId = new Map(graph.nodes.map((node) => [node.id, node]));
  const ordered = new Map<string, GraphNode>();
  const queue = graph.nodes.filter((node) => node.kind === 'request').map((node) => node.id);
  while (queue.length > 0) {
    const node = byId.get(queue.shift() ?? '');
    if (!node || ordered.has(node.id)) continue;
    ordered.set(node.id, node);
    const branches = node.kind === 'switch' ? node.branches.map((branch) => branch.id) : [];
    const leaving = graph.edges.filter((edge) => edge.source === node.id);
    leaving.sort((a, b) => branches.indexOf(a.branch ?? '') - branches.indexOf(b.branch ?? ''));
    queue.push(...leaving.map((edge) => edge.target));
  }
  return [...ordered.values(), ...graph.nodes.filter((node) => !ordered.has(node.id))];
}

/** The link that leaves `source`, by its `branch` for a switch. */
export const linkFrom = (graph: DecisionGraph, source: string, branch?: string) =>
  graph.edges.find((e) => e.source === source && (branch === undefined || e.branch === branch));

/** The graph without the link that leaves `source`, by its `branch` for a switch. */
export function disconnect(graph: DecisionGraph, source: string, branch?: string): DecisionGraph {
  const link = linkFrom(graph, source, branch);
  return link ? { ...graph, edges: graph.edges.filter((e) => e !== link) } : graph;
}

/** Whether following the links from `from` comes to `to`. */
function leadsTo(
  graph: DecisionGraph,
  from: string,
  to: string,
  seen = new Set<string>(),
): boolean {
  if (from === to) return true;
  if (seen.has(from)) return false;
  seen.add(from);
  return graph.edges.some((e) => e.source === from && leadsTo(graph, e.target, to, seen));
}

/** The steps that can come after `source` without going round in a loop, by name. */
export function nextSteps(
  graph: DecisionGraph,
  source: string,
): readonly { readonly value: string; readonly label: string }[] {
  const names = new Map<string, number>();
  return graph.nodes
    .map((node) => {
      const nth = (names.get(node.name) ?? 0) + 1;
      names.set(node.name, nth);
      return { node, value: node.id, label: nth === 1 ? node.name : `${node.name} (${nth})` };
    })
    .filter(({ node }) => node.kind !== 'request' && !leadsTo(graph, node.id, source))
    .map(({ value, label }) => ({ value, label }));
}

/** The graph without the switch branch and its link. */
export function removeBranch(
  graph: DecisionGraph,
  node: SwitchNode,
  branchId: string,
): DecisionGraph {
  const next: SwitchNode = { ...node, branches: node.branches.filter((b) => b.id !== branchId) };
  return {
    ...graph,
    nodes: graph.nodes.map((n) => (n.id === node.id ? next : n)),
    edges: graph.edges.filter((e) => !(e.source === node.id && e.branch === branchId)),
  };
}
