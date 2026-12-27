import { formulaText } from '../decision-table/cells';
import { tableFromContent, tableNodeContent, type JdmDocument } from '../decision-table/jdm';
import { answerSource, literalText } from '../decision-table/literals';
import type { DecisionTableDoc, HitPolicy } from '../decision-table/model';
import { conditionWords } from '../decision-table/words';
import { answerLabel, readLabel, type RuleVocabulary } from '../lib/ruleFields';
import { objects, record, text } from '../lib/value';
import { readTests, testsSource, type BranchTest } from './branchTests';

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

/**
 * A switch's branch: the tests it asks, or its condition in the engine's own
 * language. One that asks nothing always holds: under "first" it is the
 * otherwise branch.
 */
export interface SwitchBranch {
  readonly id: string;
  readonly condition: string;
  /** Used in place of `condition` when set. */
  readonly tests?: readonly BranchTest[] | undefined;
  /** The stored statement's settings this editor does not change. */
  readonly extra?: Readonly<Record<string, unknown>> | undefined;
}

/** One field an expression step sets, to a value typed as an answer cell of a table is. */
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
  request: 'Start',
  response: 'Answer',
  switch: 'Split',
  table: 'Table',
  expression: 'Set values',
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

/** A fresh id for a node, branch, row or edge. */
export function freshId(prefix: string): string {
  return `${prefix}_${crypto.randomUUID()}`;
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

const typedValue = (source: string) =>
  source.trim() === '' ? '' : (literalText(source) ?? formulaText(source));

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
      const branches = objects<Record<string, unknown>>(body['statements']).map((s, i) => {
        const condition = text(s['condition']);
        const tests = condition.trim() === '' ? null : readTests(condition);
        return {
          id: text(s['id']) || `branch_${i + 1}`,
          condition,
          ...(tests ? { tests } : {}),
          ...kept(s, BRANCH_KEYS),
        };
      });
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
        value: typedValue(text(e['value'])),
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

/** Whether a branch asks nothing. */
export const isOtherwise = (branch: SwitchBranch) =>
  branch.tests ? branch.tests.length === 0 : branch.condition.trim() === '';

/** A branch's condition as stored. Throws an `Error` that says what one of its tests still needs. */
export const branchSource = (branch: SwitchBranch) =>
  branch.tests ? testsSource(branch.tests) : branch.condition.trim();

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
          condition: inStep(node, () => branchSource(b)),
        })),
      };
    case 'expression':
      return {
        ...node.extra,
        expressions: node.rows.map((row) => ({
          ...row.extra,
          id: row.id,
          key: row.key.trim(),
          value: inStep(node, () => answerSource(row.value)).trim(),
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

const names = (labels: readonly string[], none: string) => labels.join(', ') || none;

/** A short description of a step for its card on the canvas. */
export function nodeSummary(node: GraphNode, words: RuleVocabulary): string {
  switch (node.kind) {
    case 'request':
      return 'What the rule is told comes in here';
    case 'response':
      return 'What arrives here is the answer';
    case 'switch':
      return node.hitPolicy === 'first'
        ? 'Takes the first way that fits'
        : 'Takes every way that fits';
    case 'expression':
      return names(
        node.rows.map((row) => (row.key.trim() ? answerLabel(words, row.key.trim()) : '…')),
        'Sets nothing yet',
      );
    case 'table': {
      if (!node.table) return 'Kept as it is stored';
      const { rules, inputs, outputs } = node.table;
      const looks = names(
        inputs.map((path) => readLabel(words, path)),
        'nothing',
      );
      const answers = names(
        outputs.map((path) => answerLabel(words, path)),
        'nothing',
      );
      return `${rules.length === 1 ? '1 row' : `${rules.length} rows`}: looks at ${looks}; answers ${answers}`;
    }
  }
}

/** What a switch branch asks, in words, or what asking nothing means. */
export function branchLabel(node: SwitchNode, branch: SwitchBranch, words: RuleVocabulary): string {
  if (isOtherwise(branch)) {
    return node.hitPolicy === 'first' ? 'In every other case' : 'Always';
  }
  if (!branch.tests) return branch.condition.trim();
  const asked = branch.tests.map(({ field, cell }) => conditionWords(field, cell, words) || '…');
  return asked.join(' and ');
}
