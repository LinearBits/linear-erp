import { useMemo, useState } from 'react';
import { GitForkIcon } from 'lucide-react';
import { Btn, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { STEP_MARK } from '../decision-table/gridCells';
import { RuleSentences } from '../decision-table/RuleSentences';
import { answerValueWords } from '../decision-table/words';
import { answerLabel, type RuleVocabulary } from '../lib/ruleFields';
import { matchedRows } from '../lib/ruleTrials';
import { branchLabel, isOtherwise, type DecisionGraph, type GraphNode } from './graph';
import { linkFrom, stepsInOrder } from './graphEdit';
import type { TraceStep } from './trace';
import { TreeCanvas } from './TreeCanvas';
import { treeWords } from './treeWords';

function StepBody({
  node,
  graph,
  words,
  trace,
}: {
  readonly node: GraphNode;
  readonly graph: DecisionGraph;
  readonly words: RuleVocabulary;
  readonly trace: readonly TraceStep[] | undefined;
}) {
  const nameOf = (id: string | undefined) => graph.nodes.find((n) => n.id === id)?.name;
  if (node.kind === 'switch') {
    return (
      <ul className="m-0 list-none space-y-0.5 p-0 text-sm text-ink2">
        {node.branches.map((branch) => (
          <li key={branch.id}>
            {isOtherwise(branch) ? '' : 'If '}
            {branchLabel(node, branch, words)}:{' '}
            <span className="font-medium text-ink">
              {nameOf(linkFrom(graph, node.id, branch.id)?.target) ?? 'no next step'}
            </span>
          </li>
        ))}
      </ul>
    );
  }
  if (node.kind === 'expression') {
    return (
      <ul className="m-0 list-none space-y-0.5 p-0 text-sm text-ink2">
        {node.rows.map((row) => (
          <li key={row.id}>
            {answerLabel(words, row.key)}:{' '}
            <span className="font-medium text-ink">
              {answerValueWords(row.value, words.answerByPath.get(row.key), words)}
            </span>
          </li>
        ))}
      </ul>
    );
  }
  if (node.kind !== 'table') return null;
  return node.table ? (
    <RuleSentences
      doc={node.table}
      words={words}
      label={`${node.name} in words`}
      matched={trace && matchedRows(trace, node.id)}
    />
  ) : (
    <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
      This table can only be read as it is stored: {node.reason ?? 'its cells are computed'}.
    </p>
  );
}

/** Where a step other than a split leads, unless that is the answer. */
function Onward({ node, graph }: { readonly node: GraphNode; readonly graph: DecisionGraph }) {
  const target = node.kind === 'switch' ? undefined : linkFrom(graph, node.id)?.target;
  const next = graph.nodes.find((step) => step.id === target);
  if (!next || next.kind === 'response') return null;
  return (
    <p className="m-0 text-sm text-ink2">
      Goes on to: <span className="font-medium text-ink">{next.name}</span>
    </p>
  );
}

/** A decision tree read out step by step, with its picture for whoever asks for it. */
export function TreeSentences({
  graph,
  words,
  trace,
}: {
  readonly graph: DecisionGraph;
  readonly words: RuleVocabulary;
  /** A run of this tree, to mark the rows that decided. */
  readonly trace?: readonly TraceStep[] | undefined;
}) {
  const [drawn, setDrawn] = useState(false);
  const known = useMemo(() => treeWords(graph, words), [graph, words]);
  const steps = stepsInOrder(graph).filter(
    (node) => node.kind !== 'request' && node.kind !== 'response',
  );
  return (
    <div className="space-y-2">
      <Btn
        size="xs"
        variant="ghost"
        aria-expanded={drawn}
        icon={<GitForkIcon aria-hidden="true" className="size-3" />}
        onClick={() => setDrawn(!drawn)}
      >
        {drawn ? 'Hide the picture' : 'Show it as a picture'}
      </Btn>
      {drawn && <TreeCanvas graph={graph} words={known} />}
      <ol aria-label="The steps of the rule" className="m-0 grid list-none gap-2 p-0">
        {steps.map((node, index) => (
          <li
            key={node.id}
            {...{ [STEP_MARK]: node.id }}
            tabIndex={-1}
            className={cn(RADIUS_CTRL, 'min-w-0 space-y-1.5 border border-edge p-2.5 outline-none')}
          >
            <p className="m-0 text-sm font-medium wrap-anywhere text-ink">
              {index + 1}. {node.name}
            </p>
            <StepBody node={node} graph={graph} words={known} trace={trace} />
            <Onward node={node} graph={graph} />
          </li>
        ))}
      </ol>
    </div>
  );
}
