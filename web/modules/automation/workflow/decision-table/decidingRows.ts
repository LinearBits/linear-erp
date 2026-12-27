import { focusLanding } from '@erp/components/focusRescue';
import type { DecisionGraph } from '../decision-graph/graph';
import type { TraceStep } from '../decision-graph/trace';
import type { DecisionTableDoc } from './model';
import type { RuleProblem } from './ruleProblems';
import { ROW_MARK, STEP_MARK } from './gridCells';

/** A row that decided in a run, and the step of the tree it stands in. */
export interface DecidingRow {
  /** Counted from 1, as the table numbers its rows. */
  readonly row: number;
  readonly nodeId?: string | undefined;
  /** "Row 2", or "Large orders, row 2" in a tree. */
  readonly name: string;
}

const matchedIn = (doc: DecisionTableDoc, matched: readonly string[]): readonly number[] =>
  doc.rules.flatMap((row, index) => (matched.includes(row.id) ? [index + 1] : []));

/** The rows of a rule that decided, in the order they were asked. */
export function decidingRows(
  { doc, graph }: { readonly doc: DecisionTableDoc; readonly graph: DecisionGraph | null },
  trace: readonly TraceStep[],
): readonly DecidingRow[] {
  if (!graph) {
    const matched = trace.flatMap((step) => step.matchedRules);
    return matchedIn(doc, matched).map((row) => ({ row, name: `Row ${row}` }));
  }
  return trace.flatMap((step) => {
    const node = graph.nodes.find((each) => each.id === step.nodeId);
    if (node?.kind !== 'table' || !node.table) return [];
    return matchedIn(node.table, step.matchedRules).map((row) => ({
      row,
      nodeId: node.id,
      name: `${node.name}, row ${row}`,
    }));
  });
}

/** Where a row stands, as the editor is told where to go. */
export function rowPlace({ row, nodeId }: DecidingRow): RuleProblem {
  const nothingWrong = { message: '', severity: 'warning' } as const;
  const cell = { row, ...nothingWrong };
  return nodeId
    ? { place: '', ...nothingWrong, step: { nodeId, message: '', cell } }
    : { place: '', ...nothingWrong, cell };
}

const marked = (root: HTMLElement | undefined, [name, value]: readonly [string, string]) =>
  [...(root?.querySelectorAll<HTMLElement>(`[${name}]`) ?? [])].find(
    (element) => element.getAttribute(name) === value,
  );

/** Moves to a row of a rule that is read out rather than edited. */
export function goToSpokenRow(root: HTMLElement, { cell, step }: RuleProblem): void {
  const inStep = step?.nodeId ? marked(root, [STEP_MARK, step.nodeId]) : root;
  const row = (step?.cell ?? cell)?.row;
  const place = (row ? marked(inStep, [ROW_MARK, `${row}`]) : undefined) ?? inStep ?? root;
  place.scrollIntoView?.({ block: 'center', inline: 'nearest' });
  focusLanding(place, { preventScroll: true });
}
