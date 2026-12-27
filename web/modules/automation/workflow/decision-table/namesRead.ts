import type { DecisionGraph } from '../decision-graph/graph';
import type { RuleVocabulary } from '../lib/ruleFields';
import { formulaOf, isFormula } from './cells';
import type { DecisionTableDoc } from './model';

const NAME = /[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*/g;

function namesInTable(doc: DecisionTableDoc): readonly string[] {
  const formulas = doc.rules.flatMap((row) => [
    ...doc.inputs.map((field) => row.when[field]?.value ?? ''),
    ...doc.outputs.map((field) => row.then[field] ?? ''),
  ]);
  const own = doc.rules.flatMap((row) =>
    doc.inputs.flatMap((field) => {
      const cell = row.when[field];
      return cell?.op === 'expr' ? [cell.value] : [];
    }),
  );
  return [...doc.inputs, ...own, ...formulas.filter(isFormula).map(formulaOf)];
}

function namesInTree(graph: DecisionGraph): readonly string[] {
  return graph.nodes.flatMap((node) => {
    switch (node.kind) {
      case 'table':
        return node.table ? namesInTable(node.table) : [];
      case 'switch':
        return node.branches.flatMap((branch) => [
          branch.condition,
          ...(branch.tests ?? []).flatMap(({ field, cell }) => [field, cell.value]),
        ]);
      case 'expression':
        return node.rows.filter((row) => isFormula(row.value)).map((row) => formulaOf(row.value));
      default:
        return [];
    }
  });
}

/** The fields a rule looks at: its columns, the tests of its splits, and what formulas name. */
export function namesRead(
  rule: { readonly doc: DecisionTableDoc; readonly graph: DecisionGraph | null },
  words: RuleVocabulary,
): ReadonlySet<string> {
  const texts = rule.graph ? namesInTree(rule.graph) : namesInTable(rule.doc);
  const names = texts.flatMap((text) => text.replaceAll(/"[^"]*"/g, '').match(NAME) ?? []);
  return new Set(names.filter((name) => words.readByPath.has(name)));
}
