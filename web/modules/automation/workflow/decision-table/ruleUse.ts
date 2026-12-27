import type { DecisionGraph } from '../decision-graph/graph';
import { answerLabel, readLabel, type RuleField, type RuleVocabulary } from '../lib/ruleFields';
import type { DecisionTableDoc } from './model';
import { namesRead } from './namesRead';
import { wordsFor } from './ruleChanges';
import type { OpenedDocument } from './useTableDraft';

/** What the table or tree of a rule asks about and answers, apart from what it could. */
export interface RuleUse {
  readonly asks: readonly RuleField[];
  readonly couldAsk: readonly RuleField[];
  readonly answers: readonly RuleField[];
  readonly couldAnswer: readonly RuleField[];
}

const answersOfTable = (doc: DecisionTableDoc): readonly string[] =>
  doc.outputs.filter((path) => doc.rules.some((row) => (row.then[path] ?? '').trim() !== ''));

const answersOfTree = (graph: DecisionGraph): readonly string[] =>
  graph.nodes.flatMap((node) => {
    if (node.kind === 'table') return node.table ? answersOfTable(node.table) : [];
    return node.kind === 'expression' ? node.rows.map((row) => row.key.trim()) : [];
  });

export function ruleUse(opened: OpenedDocument, words: RuleVocabulary): RuleUse {
  const known = wordsFor(words, [opened]);
  const { doc, graph } = opened;
  const read = namesRead({ doc, graph }, known);
  const given = new Set(graph ? answersOfTree(graph) : answersOfTable(doc));
  const reads = known.reads
    .flatMap((group) => group.fields)
    .map((field) => ({ ...field, label: readLabel(known, field.path) }));
  const answers = known.answers.map((field) => ({
    ...field,
    label: answerLabel(known, field.path),
  }));
  return {
    asks: reads.filter((field) => read.has(field.path)),
    couldAsk: reads.filter((field) => !read.has(field.path)),
    answers: answers.filter((field) => given.has(field.path)),
    couldAnswer: answers.filter((field) => !given.has(field.path)),
  };
}
