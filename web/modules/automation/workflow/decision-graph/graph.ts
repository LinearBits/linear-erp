import { tableFromContent, tableNodeContent, type JdmDocument } from '../decision-table/jdm';
import type { DecisionTableDoc, HitPolicy } from '../decision-table/model';
import { objects, record, text } from '../lib/value';

/**
 * A decision tree: the rule engine's graph of a request, switches that send
 * it down one branch or another, decision tables and expressions that answer
 * it, and a response. This is the editor's model of the document the backend
 * stores and evaluates (`{ nodes, edges }`, the same JDM a single table is);
 * `jdmToGraph` reads one and `graphToJdm` writes it back. Settings of a stored
 * node the editor has no control for are kept as they were.
 */

export type GraphNodeKind = 'request' | 'response' | 'switch' | 'table' | 'expression';

export interface GraphPosition {
  readonly x: number;
  readonly y: number;
}

/** A switch's branch. A blank condition always holds: under "first" it is the otherwise branch. */
export interface SwitchBranch {
  readonly id: string;
  readonly condition: string;
  /** The stored statement's settings this editor does not change. */
  readonly extra?: Readonly<Record<string, unknown>> | undefined;
}

/** One field an expression step sets: `key` becomes the value of the expression `value`. */
export interface ExpressionRow {
  readonly id: string;
  readonly key: string;
  readonly value: string;
  readonly extra?: Readonly<Record<string, unknown>> | undefined;
}

interface NodeBase {
  readonly id: string;
  readonly name: string;
  readonly position: GraphPosition;
  /** The stored node's settings this editor does not change. */
  readonly extra: Readonly<Record<string, unknown>>;
}

export interface RequestNode extends NodeBase {
  readonly kind: 'request';
}
export interface ResponseNode extends NodeBase {
  readonly kind: 'response';
}
export interface SwitchNode extends NodeBase {
  readonly kind: 'switch';
  readonly hitPolicy: HitPolicy;
  readonly branches: readonly SwitchBranch[];
}
export interface TableNode extends NodeBase {
  readonly kind: 'table';
  /** The table answers with what it received as well as its own outputs. */
  readonly passThrough: boolean;
  /** The grid's table, or null for a stored table the grid cannot show (kept as `raw`). */
  readonly table: DecisionTableDoc | null;
  readonly raw: unknown;
  readonly reason?: string | undefined;
}
export interface ExpressionNode extends NodeBase {
  readonly kind: 'expression';
  readonly passThrough: boolean;
  readonly rows: readonly ExpressionRow[];
}

export type GraphNode = RequestNode | ResponseNode | SwitchNode | TableNode | ExpressionNode;

export interface GraphEdge {
  readonly id: string;
  readonly source: string;
  readonly target: string;
  /** The switch branch the edge leaves from; absent for any other source. */
  readonly branch?: string | undefined;
  readonly extra?: Readonly<Record<string, unknown>> | undefined;
}

export interface DecisionGraph {
  readonly nodes: readonly GraphNode[];
  readonly edges: readonly GraphEdge[];
  /** The stored document's other settings, written back as they were. */
  readonly extra?: Readonly<Record<string, unknown>> | undefined;
}

const JDM_TYPE: Readonly<Record<GraphNodeKind, string>> = {
  request: 'inputNode',
  response: 'outputNode',
  switch: 'switchNode',
  table: 'decisionTableNode',
  expression: 'expressionNode',
};
const KIND_OF: Readonly<Record<string, GraphNodeKind>> = Object.fromEntries(
  Object.entries(JDM_TYPE).map(([kind, type]) => [type, kind as GraphNodeKind]),
);

export const KIND_LABEL: Readonly<Record<GraphNodeKind, string>> = {
  request: 'Request',
  response: 'Response',
  switch: 'Switch',
  table: 'Decision table',
  expression: 'Expression',
};

const OWN_TABLE_KEYS: ReadonlySet<string> = new Set(['passThrough']);
const SWITCH_KEYS: ReadonlySet<string> = new Set(['hitPolicy', 'statements']);
const EXPRESSION_KEYS: ReadonlySet<string> = new Set(['expressions', 'passThrough']);
const BRANCH_KEYS: ReadonlySet<string> = new Set(['id', 'condition']);
const ROW_KEYS: ReadonlySet<string> = new Set(['id', 'key', 'value']);
const EDGE_KEYS: ReadonlySet<string> = new Set([
  'id',
  'sourceId',
  'targetId',
  'sourceHandle',
  'type',
]);
const DOCUMENT_KEYS: ReadonlySet<string> = new Set(['nodes', 'edges']);

/** `keys` of a stored object the editor does not hold, if it has any. */
function kept(raw: Record<string, unknown>, keys: ReadonlySet<string>) {
  const rest = without(raw, keys);
  return Object.keys(rest).length > 0 ? { extra: rest } : {};
}

let seq = 0;
/** A fresh id for a node, branch, row or edge. */
export function freshId(prefix: string): string {
  seq += 1;
  return `${prefix}_${Date.now().toString(36)}${seq.toString(36)}`;
}

function without(content: unknown, keys: ReadonlySet<string>): Record<string, unknown> {
  return Object.fromEntries(Object.entries(record(content)).filter(([key]) => !keys.has(key)));
}

function positionOf(value: unknown, index: number): GraphPosition {
  const p = record(value);
  const x = typeof p['x'] === 'number' && Number.isFinite(p['x']) ? p['x'] : 120;
  const y = typeof p['y'] === 'number' && Number.isFinite(p['y']) ? p['y'] : 48 + index * 180;
  return { x, y };
}

const hitPolicyOf = (value: unknown): HitPolicy => (value === 'collect' ? 'collect' : 'first');

/** A stored node as the editor holds it, or why the editor cannot. */
function nodeOf(raw: Record<string, unknown>, index: number): GraphNode | string {
  const id = text(raw['id']);
  if (id === '') return `node ${index + 1} has no id`;
  const type = text(raw['type']);
  const kind = KIND_OF[type];
  if (!kind) return `it has a "${type || 'untyped'}" step, which the editor does not have`;
  const base = {
    id,
    name: text(raw['name']) || KIND_LABEL[kind],
    position: positionOf(raw['position'], index),
  };
  const content = raw['content'];
  switch (kind) {
    case 'request':
    case 'response':
      return { ...base, kind, extra: record(content) };
    case 'switch': {
      const body = record(content);
      const branches = objects<Record<string, unknown>>(body['statements']).map((s, i) => ({
        id: text(s['id']) || `branch_${i + 1}`,
        condition: text(s['condition']),
        ...kept(s, BRANCH_KEYS),
      }));
      return {
        ...base,
        kind,
        hitPolicy: hitPolicyOf(body['hitPolicy']),
        branches,
        extra: without(body, SWITCH_KEYS),
      };
    }
    case 'expression': {
      const body = record(content);
      const rows = objects<Record<string, unknown>>(body['expressions']).map((e, i) => ({
        id: text(e['id']) || `expr_${i + 1}`,
        key: text(e['key']),
        value: text(e['value']),
        ...kept(e, ROW_KEYS),
      }));
      return {
        ...base,
        kind,
        passThrough: body['passThrough'] === true,
        rows,
        extra: without(body, EXPRESSION_KEYS),
      };
    }
    case 'table': {
      const body = record(content);
      const read = tableFromContent(body, OWN_TABLE_KEYS);
      return {
        ...base,
        kind,
        passThrough: body['passThrough'] === true,
        table: read.doc ?? null,
        raw: content,
        reason: read.reason,
        extra: {},
      };
    }
  }
}

/** The editor's graph for a stored document, or why the editor cannot hold it. */
export function jdmToGraph(
  content: unknown,
):
  | { readonly graph: DecisionGraph; readonly reason?: undefined }
  | { readonly graph?: undefined; readonly reason: string } {
  const root = record(content);
  const nodes: GraphNode[] = [];
  for (const [index, raw] of objects<Record<string, unknown>>(root['nodes']).entries()) {
    const node = nodeOf(raw, index);
    if (typeof node === 'string') return { reason: node };
    if (nodes.some((n) => n.id === node.id)) return { reason: `two steps share the id ${node.id}` };
    nodes.push(node);
  }
  const ids = new Set(nodes.map((n) => n.id));
  const edges: GraphEdge[] = [];
  for (const [index, raw] of objects<Record<string, unknown>>(root['edges']).entries()) {
    const source = text(raw['sourceId']);
    const target = text(raw['targetId']);
    if (!ids.has(source) || !ids.has(target)) {
      return { reason: `link ${index + 1} joins a step that is not there` };
    }
    const handle = text(raw['sourceHandle']);
    edges.push({
      id: text(raw['id']) || `edge_${index + 1}`,
      source,
      target,
      ...(handle ? { branch: handle } : {}),
      ...kept(raw, EDGE_KEYS),
    });
  }
  return { graph: { nodes, edges, ...kept(root, DOCUMENT_KEYS) } };
}

/** `read`, with what it throws said of the step it reads. */
function inStep<T>(node: GraphNode, read: () => T): T {
  try {
    return read();
  } catch (err) {
    throw new Error(`${node.name}: ${err instanceof Error ? err.message : String(err)}`, {
      cause: err,
    });
  }
}

function contentOf(node: GraphNode): Record<string, unknown> | undefined {
  switch (node.kind) {
    case 'request':
    case 'response':
      return Object.keys(node.extra).length > 0 ? { ...node.extra } : undefined;
    case 'switch':
      return {
        ...node.extra,
        hitPolicy: node.hitPolicy,
        statements: node.branches.map((b) => ({
          ...b.extra,
          id: b.id,
          condition: b.condition.trim(),
        })),
      };
    case 'expression':
      return {
        ...node.extra,
        expressions: node.rows.map((row) => ({
          ...row.extra,
          id: row.id,
          key: row.key.trim(),
          value: row.value.trim(),
        })),
        passThrough: node.passThrough,
      };
    case 'table': {
      const body = node.table
        ? inStep(node, () => tableNodeContent(node.table as DecisionTableDoc))
        : { ...record(node.raw) };
      if (node.passThrough) body['passThrough'] = true;
      else delete body['passThrough'];
      return body;
    }
  }
}

/** The document to store. Throws an `Error` naming the step it cannot write. */
export function graphToJdm(graph: DecisionGraph): JdmDocument {
  return {
    ...graph.extra,
    nodes: graph.nodes.map((node) => {
      const content = contentOf(node);
      return {
        id: node.id,
        type: JDM_TYPE[node.kind],
        name: node.name.trim() || KIND_LABEL[node.kind],
        position: { x: Math.round(node.position.x), y: Math.round(node.position.y) },
        ...(content ? { content } : {}),
      };
    }),
    edges: graph.edges.map((edge) => ({
      ...edge.extra,
      id: edge.id,
      sourceId: edge.source,
      targetId: edge.target,
      type: 'edge',
      ...(edge.branch ? { sourceHandle: edge.branch } : {}),
    })),
  };
}

const FIELD_PATH = /^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$/;
const RESERVED: ReadonlySet<string> = new Set(['true', 'false', 'null', 'and', 'or', 'not', 'in']);
const isFieldPath = (key: string) =>
  FIELD_PATH.test(key) && !key.split('.').some((part) => RESERVED.has(part));

/** A problem with the graph, said of the step it is in (or of the whole tree). */
export interface GraphProblem {
  readonly nodeId?: string | undefined;
  readonly message: string;
}

/**
 * What stops the tree from running as drawn: a missing request or response,
 * a step nothing reaches, a step whose answer goes nowhere, a branch with no
 * link, a loop, an otherwise branch that hides the ones after it, or a field
 * an expression cannot set. An empty list means the tree is complete.
 */
export function graphProblems(graph: DecisionGraph): GraphProblem[] {
  const problems: GraphProblem[] = [];
  const requests = graph.nodes.filter((n) => n.kind === 'request');
  const responses = graph.nodes.filter((n) => n.kind === 'response');
  if (requests.length !== 1) {
    problems.push({ message: 'A tree has exactly one request step.' });
  }
  if (responses.length !== 1) {
    problems.push({ message: 'A tree has exactly one response step.' });
  }
  const out = new Map<string, GraphEdge[]>();
  const into = new Map<string, GraphEdge[]>();
  for (const edge of graph.edges) {
    out.set(edge.source, [...(out.get(edge.source) ?? []), edge]);
    into.set(edge.target, [...(into.get(edge.target) ?? []), edge]);
  }

  const reached = new Set<string>();
  const queue = requests.map((n) => n.id);
  while (queue.length > 0) {
    const id = queue.shift() as string;
    if (reached.has(id)) continue;
    reached.add(id);
    for (const edge of out.get(id) ?? []) queue.push(edge.target);
  }

  for (const node of graph.nodes) {
    const leaving = out.get(node.id) ?? [];
    const arriving = into.get(node.id) ?? [];
    if (node.kind !== 'request' && arriving.length === 0) {
      problems.push({ nodeId: node.id, message: `${node.name} is not linked from any step.` });
    } else if (node.kind !== 'request' && !reached.has(node.id)) {
      problems.push({
        nodeId: node.id,
        message: `${node.name} cannot be reached from the request.`,
      });
    }
    if (node.kind === 'request' && arriving.length > 0) {
      problems.push({ nodeId: node.id, message: 'Nothing may link into the request.' });
    }
    if (node.kind === 'response' && leaving.length > 0) {
      problems.push({
        nodeId: node.id,
        message: 'The response is the last step: nothing leaves it.',
      });
    }
    const branchIds = new Set(node.kind === 'switch' ? node.branches.map((b) => b.id) : []);
    for (const edge of leaving) {
      if (edge.branch !== undefined && !branchIds.has(edge.branch)) {
        problems.push({
          nodeId: node.id,
          message: `A link leaves ${node.name} from a branch it does not have.`,
        });
      }
    }
    if (node.kind === 'switch') {
      if (node.branches.length === 0) {
        problems.push({ nodeId: node.id, message: `${node.name} has no branches.` });
      }
      if (branchIds.size !== node.branches.length) {
        problems.push({ nodeId: node.id, message: `${node.name} has two branches with one id.` });
      }
      for (const [index, branch] of node.branches.entries()) {
        if (!leaving.some((edge) => edge.branch === branch.id)) {
          problems.push({
            nodeId: node.id,
            message: `${node.name}, branch ${index + 1} is not linked to a step.`,
          });
        }
        const last = index === node.branches.length - 1;
        if (node.hitPolicy === 'first' && branch.condition.trim() === '' && !last) {
          problems.push({
            nodeId: node.id,
            message: `${node.name}: the otherwise branch must be the last one; the branches after it never run.`,
          });
        }
      }
    } else if (node.kind !== 'response' && leaving.length === 0) {
      problems.push({ nodeId: node.id, message: `${node.name} is not linked to a next step.` });
    }
    if (node.kind === 'expression') {
      if (node.rows.length === 0) {
        problems.push({ nodeId: node.id, message: `${node.name} sets no fields.` });
      }
      const keys = new Set<string>();
      for (const row of node.rows) {
        const key = row.key.trim();
        if (!isFieldPath(key)) {
          problems.push({
            nodeId: node.id,
            message: `${node.name}: "${key || '(blank)'}" is not a field name.`,
          });
        } else if (keys.has(key)) {
          problems.push({ nodeId: node.id, message: `${node.name} sets ${key} twice.` });
        }
        keys.add(key);
        if (row.value.trim() === '') {
          problems.push({
            nodeId: node.id,
            message: `${node.name}: ${key || 'a field'} has no value.`,
          });
        }
      }
    }
    if (node.kind === 'table' && node.table && node.table.outputs.length === 0) {
      problems.push({ nodeId: node.id, message: `${node.name} has no output column.` });
    }
  }
  if (hasCycle(graph, out)) {
    problems.push({ message: 'The links go round in a loop; a tree only moves forward.' });
  }
  return problems;
}

function hasCycle(graph: DecisionGraph, out: ReadonlyMap<string, readonly GraphEdge[]>): boolean {
  const state = new Map<string, 'open' | 'done'>();
  const visit = (id: string): boolean => {
    const seen = state.get(id);
    if (seen === 'open') return true;
    if (seen === 'done') return false;
    state.set(id, 'open');
    for (const edge of out.get(id) ?? []) if (visit(edge.target)) return true;
    state.set(id, 'done');
    return false;
  };
  return graph.nodes.some((node) => visit(node.id));
}

/** Whether the graph is a request, one table and a response, linked in a line. */
export function isTableShape(graph: DecisionGraph): boolean {
  const kinds = graph.nodes.map((n) => n.kind).sort();
  return graph.edges.length === 2 && kinds.join(',') === 'request,response,table';
}

/** Whether a stored document is a decision tree: more than one table between request and response. */
export function isTreeDocument(content: unknown): boolean {
  const read = jdmToGraph(content);
  return read.graph !== undefined && read.graph.nodes.length > 0 && !isTableShape(read.graph);
}

/** Whether the graph is the plain one-table shape the grid edits on its own. */
export function isSingleTable(graph: DecisionGraph): boolean {
  const kinds = graph.nodes.map((n) => n.kind).sort();
  const table = graph.nodes.find((n) => n.kind === 'table');
  return (
    graph.nodes.length === 3 &&
    graph.edges.length === 2 &&
    kinds.join(',') === 'request,response,table' &&
    table?.kind === 'table' &&
    table.table !== null &&
    !table.passThrough
  );
}

/** A short description of a step for its card on the canvas. */
export function nodeSummary(node: GraphNode): string {
  switch (node.kind) {
    case 'request':
      return 'The facts the decision is asked about';
    case 'response':
      return 'The answer the ERP receives';
    case 'switch':
      return `${node.branches.length} branch${node.branches.length === 1 ? '' : 'es'} · ${
        node.hitPolicy === 'first' ? 'first match' : 'every match'
      }`;
    case 'expression':
      return node.rows.map((row) => row.key || '?').join(', ') || 'No fields';
    case 'table':
      return node.table
        ? `${node.table.rules.length} row${node.table.rules.length === 1 ? '' : 's'} · ${node.table.inputs.join(', ') || 'no inputs'} → ${node.table.outputs.join(', ') || 'no outputs'}`
        : 'Stored table (read only)';
  }
}

/** The label of a switch branch: its condition, or what a blank condition means. */
export function branchLabel(node: SwitchNode, branch: SwitchBranch): string {
  const condition = branch.condition.trim();
  if (condition) return condition;
  return node.hitPolicy === 'first' ? 'Otherwise' : 'Always';
}
