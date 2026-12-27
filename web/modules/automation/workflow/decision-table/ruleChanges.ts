import {
  branchLabel,
  isOtherwise,
  type DecisionGraph,
  type GraphNode,
} from '../decision-graph/graph';
import { linkFrom, stepsInOrder } from '../decision-graph/graphEdit';
import { treeWords } from '../decision-graph/treeWords';
import { answerLabel, withColumns, type RuleVocabulary } from '../lib/ruleFields';
import type { DecisionTableDoc } from './model';
import { openDocument, type OpenedDocument } from './useTableDraft';
import { answerValueWords, recordIdsIn, rowWords, type RecordNames } from './words';

/** Two versions of a rule compared as somebody reads them: row by row, step by step. */

/** One row of a table, or one thing a step of a tree does. */
export interface SpokenLine {
  readonly id: string;
  /** "Row 2", or the step's name. */
  readonly place: string;
  readonly text: string;
}

export interface RuleChange {
  readonly kind: 'added' | 'removed' | 'changed';
  readonly place: string;
  readonly before?: string | undefined;
  readonly after?: string | undefined;
}

const tablesOf = ({ doc, graph }: OpenedDocument): readonly DecisionTableDoc[] =>
  graph
    ? graph.nodes.flatMap((node) => (node.kind === 'table' && node.table ? [node.table] : []))
    : [doc];

/** The words of a rule with every column its stored tables have. */
export function wordsFor(words: RuleVocabulary, opened: readonly OpenedDocument[]) {
  const tables = opened.filter((document) => !document.locked).flatMap(tablesOf);
  return withColumns(
    words,
    [...new Set(tables.flatMap((table) => table.inputs))],
    [...new Set(tables.flatMap((table) => table.outputs))],
  );
}

export const recordsIn = (opened: readonly OpenedDocument[], words: RuleVocabulary) =>
  opened.flatMap(tablesOf).flatMap((table) => recordIdsIn(table, words));

function tableLines(
  doc: DecisionTableDoc,
  words: RuleVocabulary,
  names: RecordNames | undefined,
  step?: GraphNode,
): SpokenLine[] {
  return doc.rules.map((row, index) => {
    const { when, then } = rowWords(doc, index, words, names);
    const place = `Row ${index + 1}`;
    return {
      id: step ? `${step.id}:${row.id}` : row.id,
      place: step ? `${step.name}, row ${index + 1}` : place,
      text: `${when}: ${then}`,
    };
  });
}

function stepLines(
  node: GraphNode,
  graph: DecisionGraph,
  words: RuleVocabulary,
  names: RecordNames | undefined,
): SpokenLine[] {
  const next = (branch?: string) => {
    const target = linkFrom(graph, node.id, branch)?.target;
    return graph.nodes.find((step) => step.id === target)?.name ?? 'nothing';
  };
  const onward: SpokenLine = {
    id: `${node.id}:next`,
    place: node.name,
    text: `Goes on to ${next()}`,
  };
  switch (node.kind) {
    case 'request':
    case 'response':
      return [];
    case 'switch':
      return node.branches.map((branch) => ({
        id: `${node.id}:${branch.id}`,
        place: node.name,
        text: `${isOtherwise(branch) ? '' : 'If '}${branchLabel(node, branch, words)}: goes to ${next(branch.id)}`,
      }));
    case 'expression':
      return [
        ...node.rows.map((row) => ({
          id: `${node.id}:${row.id}`,
          place: node.name,
          text: `${answerLabel(words, row.key)}: ${answerValueWords(row.value, words.answerByPath.get(row.key), words, names)}`,
        })),
        onward,
      ];
    case 'table':
      return [
        ...(node.table
          ? tableLines(node.table, words, names, node)
          : [{ id: `${node.id}:raw`, place: node.name, text: JSON.stringify(node.raw) }]),
        onward,
      ];
  }
}

/** The rule line by line; one the editor cannot show is a single line of what is stored. */
export function spokenRule(
  opened: OpenedDocument,
  words: RuleVocabulary,
  names?: RecordNames,
): SpokenLine[] {
  const { doc, graph, locked } = opened;
  if (locked) {
    return [{ id: 'stored', place: 'The table', text: JSON.stringify(locked.content) }];
  }
  if (!graph) return tableLines(doc, words, names);
  const known = treeWords(graph, words);
  return stepsInOrder(graph).flatMap((node) => stepLines(node, graph, known, names));
}

/** What is different, in the order of the later version, with what is gone at the end. */
export function ruleChanges(
  before: readonly SpokenLine[],
  after: readonly SpokenLine[],
): RuleChange[] {
  const left = new Map(before.map((line) => [line.id, line]));
  const partner = (line: SpokenLine) => {
    const same = left.get(line.id) ?? [...left.values()].find((other) => other.text === line.text);
    if (same) left.delete(same.id);
    return same;
  };
  const pairs = after.map((line) => ({ line, was: partner(line) }));
  const changes = pairs.flatMap(({ line, was }): RuleChange[] => {
    if (!was) return [{ kind: 'added', place: line.place, after: line.text }];
    if (was.text === line.text) return [];
    return [{ kind: 'changed', place: line.place, before: was.text, after: line.text }];
  });
  const gone = [...left.values()].map((line): RuleChange => ({
    kind: 'removed',
    place: line.place,
    before: line.text,
  }));
  const kept = pairs.flatMap(({ was }) => (was ? [was.id] : []));
  const order = before.filter((line) => kept.includes(line.id)).map((line) => line.id);
  const moved = kept.some((id, index) => id !== order[index]);
  return moved
    ? [
        ...changes,
        ...gone,
        {
          kind: 'changed',
          place: 'Order of the rows',
          after: 'The rows are asked in another order.',
        },
      ]
    : [...changes, ...gone];
}

/** What a later version of a rule's table changes, ready to read. */
export function contentChanges(
  before: unknown,
  after: unknown,
  words: RuleVocabulary,
  names?: RecordNames,
): RuleChange[] {
  const opened = [before, after].map((content) => openDocument(content));
  const known = wordsFor(words, opened);
  const [old = [], next = []] = opened.map((document, index) =>
    [before, after][index] === undefined ? [] : spokenRule(document, known, names),
  );
  return ruleChanges(old, next);
}
