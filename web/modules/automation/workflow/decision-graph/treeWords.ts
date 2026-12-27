import { unlistedField, vocabulary, type RuleField, type RuleVocabulary } from '../lib/ruleFields';
import type { DecisionGraph } from './graph';

/** The names a tree's own steps set, which the steps after them can read. */
function setBySteps(graph: DecisionGraph): readonly string[] {
  const names = graph.nodes.flatMap((node) => {
    if (node.kind === 'expression') return node.rows.map((row) => row.key.trim());
    return node.kind === 'table' ? (node.table?.outputs ?? []) : [];
  });
  return [...new Set(names.filter(Boolean))];
}

/**
 * The words of a rule with what its tree works out on the way. A tree can set
 * names of its own, so one that is not listed is right too.
 */
export function treeWords(graph: DecisionGraph, words: RuleVocabulary): RuleVocabulary {
  const own: RuleField[] = setBySteps(graph)
    .filter((path) => !words.readByPath.has(path))
    .map((path) => words.answerByPath.get(path) ?? unlistedField(path));
  const reads = [...words.reads, { name: '', label: 'Worked out by the tree', fields: own }];
  return vocabulary(reads, words.answers, { ...words, loose: true });
}
