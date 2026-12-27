import { isField, problemOf } from '../decision-table/literals';
import {
  answerCellProblem,
  conditionCellProblem,
  problemPlace,
  tableProblems,
  type TableProblem,
} from '../decision-table/problems';
import type { RuleVocabulary } from '../lib/ruleFields';
import { testSource } from './branchTests';
import {
  isOtherwise,
  type DecisionGraph,
  type ExpressionNode,
  type GraphEdge,
  type GraphNode,
  type SwitchNode,
} from './graph';

/** A problem with a tree, said of the step it is in, or of the whole tree. */
export interface StepProblem {
  readonly nodeId?: string | undefined;
  readonly message: string;
  /** The cell of the step's table it is about. */
  readonly cell?: TableProblem | undefined;
}

type Links = ReadonlyMap<string, readonly GraphEdge[]>;

function hasCycle(graph: DecisionGraph, out: Links): boolean {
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

function reachable(from: readonly string[], out: Links): ReadonlySet<string> {
  const reached = new Set<string>();
  const queue = [...from];
  while (queue.length > 0) {
    const id = queue.shift() as string;
    if (reached.has(id)) continue;
    reached.add(id);
    for (const edge of out.get(id) ?? []) queue.push(edge.target);
  }
  return reached;
}

function switchProblems(node: SwitchNode, leaving: readonly GraphEdge[]): string[] {
  const problems: string[] = [];
  if (node.branches.length === 0) problems.push(`${node.name} has no ways to take.`);
  if (new Set(node.branches.map((branch) => branch.id)).size !== node.branches.length) {
    problems.push(`${node.name} has two ways with one id.`);
  }
  for (const [index, branch] of node.branches.entries()) {
    const way = `${node.name}, way ${index + 1}`;
    if (!leaving.some((edge) => edge.branch === branch.id)) {
      problems.push(`${way} does not say which step comes next.`);
    }
    if (node.hitPolicy === 'first' && isOtherwise(branch) && index < node.branches.length - 1) {
      problems.push(
        `${way} always fits, so the ways after it are never taken. Move it to the end.`,
      );
    }
  }
  return problems;
}

function valueProblems(node: ExpressionNode): string[] {
  const problems: string[] = [];
  if (node.rows.length === 0) problems.push(`${node.name} sets no values.`);
  const keys = new Set<string>();
  for (const [index, row] of node.rows.entries()) {
    const key = row.key.trim();
    if (key === '') problems.push(`${node.name}, value ${index + 1} does not say what it sets.`);
    else if (!isField(key)) problems.push(`${node.name}: “${key}” cannot be the name of a value.`);
    else if (keys.has(key)) problems.push(`${node.name} sets ${key} twice.`);
    keys.add(key);
  }
  return problems;
}

function linkProblems(node: GraphNode, leaving: readonly GraphEdge[]): string[] {
  const branches = new Set(node.kind === 'switch' ? node.branches.map((b) => b.id) : []);
  const stray = leaving.filter((edge) => edge.branch !== undefined && !branches.has(edge.branch));
  const problems = stray.map(() => `${node.name} is linked from a way it no longer has.`);
  if (node.kind === 'request' || node.kind === 'table' || node.kind === 'expression') {
    if (leaving.length === 0) problems.push(`${node.name} does not say which step comes next.`);
  }
  if (node.kind === 'response' && leaving.length > 0) {
    problems.push(`${node.name} is the last step: nothing comes after it.`);
  }
  return problems;
}

/**
 * What stops a tree from running as drawn: a missing start or answer, a step
 * nothing leads to, one that leads nowhere, a loop, a way that hides the ones
 * after it, or a value a step cannot set. Empty when the tree is complete.
 */
export function graphProblems(graph: DecisionGraph): StepProblem[] {
  const problems: StepProblem[] = [];
  const starts = graph.nodes.filter((node) => node.kind === 'request');
  if (starts.length !== 1) problems.push({ message: 'A tree has exactly one start.' });
  if (graph.nodes.filter((node) => node.kind === 'response').length !== 1) {
    problems.push({ message: 'A tree has exactly one answer step.' });
  }
  const out = new Map<string, GraphEdge[]>();
  for (const edge of graph.edges) out.set(edge.source, [...(out.get(edge.source) ?? []), edge]);
  const entered = new Set(graph.edges.map((edge) => edge.target));
  const reached = reachable(
    starts.map((node) => node.id),
    out,
  );

  for (const node of graph.nodes) {
    const leaving = out.get(node.id) ?? [];
    const add = (message: string) => problems.push({ nodeId: node.id, message });
    if (node.kind === 'request') {
      if (entered.has(node.id)) add(`Nothing can lead back to ${node.name}.`);
    } else if (!entered.has(node.id)) {
      add(`No step leads to ${node.name}.`);
    } else if (!reached.has(node.id)) {
      add(`${node.name} cannot be reached from the start.`);
    }
    linkProblems(node, leaving).forEach(add);
    if (node.kind === 'switch') switchProblems(node, leaving).forEach(add);
    if (node.kind === 'expression') valueProblems(node).forEach(add);
    if (node.kind === 'table' && node.table?.outputs.length === 0)
      add(`${node.name} answers nothing.`);
  }
  if (hasCycle(graph, out)) {
    problems.push({ message: 'The steps go round in a loop; a tree only moves forward.' });
  }
  return problems;
}

const lower = (message: string) => message.charAt(0).toLowerCase() + message.slice(1);

/** What is wrong inside the steps: the tests of a split, set values, and the cells of tables. */
function contentProblems(node: GraphNode, words: RuleVocabulary): StepProblem[] {
  const at = (message: string): StepProblem => ({ nodeId: node.id, message });
  switch (node.kind) {
    case 'switch':
      return node.branches.flatMap((branch, index) =>
        (branch.tests ?? []).flatMap((test) => {
          const problem =
            problemOf(() => testSource(test)) ??
            conditionCellProblem(words.readByPath.get(test.field), test.cell);
          return problem ? [at(`${node.name}, way ${index + 1}: ${lower(problem)}`)] : [];
        }),
      );
    case 'expression':
      return node.rows.flatMap((row, index) => {
        const problem =
          row.value.trim() === ''
            ? 'say what the value becomes.'
            : answerCellProblem(words.answerByPath.get(row.key.trim()), row.value);
        return problem ? [at(`${node.name}, value ${index + 1}: ${lower(problem)}`)] : [];
      });
    case 'table':
      return node.table
        ? tableProblems(node.table, words).map((cell) => ({
            ...at(`${node.name}, ${problemPlace(cell, words)}: ${cell.message}`),
            cell,
          }))
        : [];
    default:
      return [];
  }
}

/** Everything that keeps a tree from being saved. */
export const treeProblems = (graph: DecisionGraph, words: RuleVocabulary): StepProblem[] => [
  ...graphProblems(graph),
  ...graph.nodes.flatMap((node) => contentProblems(node, words)),
];
