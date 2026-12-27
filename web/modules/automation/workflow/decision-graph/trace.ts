import { objects, record, strings, text } from '../lib/value';
import type { DecisionGraph, GraphEdge } from './graph';

/**
 * The path the rule engine took to a decision (`{ result, trace, duration }`
 * from the decision-table evaluate endpoints): each step it ran in order, with
 * what the step received and returned, the table rows that matched and the
 * switch branches taken. A step the decision never reached is absent.
 */

/** One field a step gave another value. */
export interface TraceChange {
  readonly field: string;
  /** Absent for a field that was not there before the step. */
  readonly before?: unknown;
  readonly after?: unknown;
}

export interface TraceStep {
  readonly nodeId: string;
  readonly name: string;
  readonly type: string;
  readonly order: number;
  readonly input: unknown;
  readonly output: unknown;
  readonly duration: string;
  readonly matchedRules: readonly string[];
  readonly branches: readonly string[];
  readonly changed: readonly TraceChange[];
}

export const readChanges = (raw: unknown): TraceChange[] =>
  objects<Record<string, unknown>>(raw)
    .map(({ field, ...values }) => ({
      field: text(field),
      ...('before' in values ? { before: values['before'] } : {}),
      after: values['after'],
    }))
    .filter((change) => change.field !== '');

export interface DecisionExplanation {
  readonly result: Readonly<Record<string, unknown>>;
  readonly trace: readonly TraceStep[];
  readonly duration: string;
}

/** An evaluate answer as an explanation; an answer without a trace has no steps. */
export function readExplanation(raw: unknown): DecisionExplanation {
  const body = record(raw);
  const trace = objects<Record<string, unknown>>(body['trace'] ?? body['steps'])
    .map((step, index) => ({
      nodeId: text(step['nodeId']),
      name: text(step['name']),
      type: text(step['type']),
      order: typeof step['order'] === 'number' ? step['order'] : index,
      input: step['input'],
      output: step['output'],
      duration: text(step['duration']),
      matchedRules: strings(step['matchedRules']),
      branches: strings(step['branches']),
      changed: readChanges(step['changed']),
    }))
    .filter((step) => step.nodeId !== '')
    .sort((a, b) => a.order - b.order);
  return { result: record(body['result']), trace, duration: text(body['duration']) };
}

/** What a trace lights up on a tree: the steps that ran and the links followed. */
export interface TracePath {
  readonly nodes: ReadonlySet<string>;
  readonly edges: ReadonlySet<string>;
  /** Matched row ids per table step. */
  readonly rows: ReadonlyMap<string, ReadonlySet<string>>;
}

export const EMPTY_PATH: TracePath = { nodes: new Set(), edges: new Set(), rows: new Map() };

/**
 * The steps and links a trace followed through `graph`. A link counts when
 * both its ends ran and, leaving a switch, its branch was taken.
 */
export function tracePath(graph: DecisionGraph, trace: readonly TraceStep[]): TracePath {
  const ran = new Map(trace.map((step) => [step.nodeId, step]));
  const followed = (edge: GraphEdge) => {
    const from = ran.get(edge.source);
    if (!from || !ran.has(edge.target)) return false;
    return edge.branch ? from.branches.includes(edge.branch) : true;
  };
  return {
    nodes: new Set(ran.keys()),
    edges: new Set(graph.edges.filter(followed).map((edge) => edge.id)),
    rows: new Map(trace.map((step) => [step.nodeId, new Set(step.matchedRules)])),
  };
}
