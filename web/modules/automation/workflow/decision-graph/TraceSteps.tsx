import { CheckCircle2Icon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { JsonBlock } from '../components/JsonBlock';
import { branchLabel, KIND_LABEL, type DecisionGraph, type GraphNodeKind } from './graph';
import type { TraceStep } from './trace';

const KIND_BY_TYPE: Readonly<Record<string, GraphNodeKind>> = {
  inputNode: 'request',
  outputNode: 'response',
  switchNode: 'switch',
  decisionTableNode: 'table',
  expressionNode: 'expression',
};

/** What a step decided, in words: the rows that matched or the branches taken. */
export function stepVerdict(step: TraceStep, graph?: DecisionGraph | undefined): string | null {
  const node = graph?.nodes.find((n) => n.id === step.nodeId);
  if (step.type === 'switchNode') {
    if (step.branches.length === 0) return 'No branch matched';
    const labels = step.branches.map((id) => {
      if (node?.kind !== 'switch') return id;
      const branch = node.branches.find((b) => b.id === id);
      return branch ? branchLabel(node, branch) : id;
    });
    return `Took ${labels.join(', ')}`;
  }
  if (step.type === 'decisionTableNode') {
    if (step.matchedRules.length === 0) return 'No row matched';
    const rows = step.matchedRules.map((id) => {
      if (node?.kind !== 'table' || !node.table) return id;
      const index = node.table.rules.findIndex((r) => r.id === id);
      if (index < 0) return id;
      const note = node.table.rules[index]?.description;
      return note ? `row ${index + 1} (${note})` : `row ${index + 1}`;
    });
    return `Matched ${rows.join(', ')}`;
  }
  return null;
}

/**
 * The steps a decision ran, in order, each with what it decided and what it
 * returned. `onPick` selects a step on the tree; without it the list only reads.
 */
export function TraceSteps({
  trace,
  graph,
  duration,
  onPick,
}: {
  readonly trace: readonly TraceStep[];
  readonly graph?: DecisionGraph | undefined;
  readonly duration?: string | undefined;
  readonly onPick?: ((nodeId: string) => void) | undefined;
}) {
  if (trace.length === 0) {
    return (
      <p className={cn(chromeText.xs, 'text-ink3')}>No steps were recorded for this decision.</p>
    );
  }
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span className={cn(chromeText.xs, 'font-medium text-ink2')}>
        Path taken · {trace.length} step{trace.length === 1 ? '' : 's'}
        {duration ? ` · ${duration}` : ''}
      </span>
      <ol className="m-0 flex list-none flex-col gap-1 p-0" aria-label="Decision path">
        {trace.map((step, index) => {
          const kind = KIND_BY_TYPE[step.type];
          const verdict = stepVerdict(step, graph);
          const heading = (
            <>
              <span className={cn(chromeText.xs, 'w-5 shrink-0 text-end font-mono text-ink3')}>
                {index + 1}
              </span>
              <CheckCircle2Icon aria-hidden="true" className="size-3.5 shrink-0 text-good" />
              <span className={cn(chromeText.sm, 'min-w-0 truncate font-medium text-ink')}>
                {step.name || step.nodeId}
              </span>
              <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>
                {kind ? KIND_LABEL[kind] : step.type}
              </span>
              {verdict && (
                <span className={cn(chromeText.xs, 'min-w-0 truncate font-medium text-good')}>
                  · {verdict}
                </span>
              )}
            </>
          );
          return (
            <li
              key={step.nodeId}
              className="rounded-[var(--radius)] border border-edge bg-panel px-2 py-1.5"
            >
              {onPick ? (
                <button
                  tabIndex={0}
                  type="button"
                  className={cn(
                    focusRing,
                    'flex w-full min-w-0 items-center gap-2 rounded-sm text-start',
                  )}
                  onClick={() => onPick(step.nodeId)}
                >
                  {heading}
                </button>
              ) : (
                <div className="flex min-w-0 items-center gap-2">{heading}</div>
              )}
              {step.type !== 'inputNode' && step.type !== 'outputNode' && step.output != null && (
                <details className="mt-1 ps-7">
                  <summary className={cn(chromeText.xs, 'cursor-pointer text-ink3')}>
                    Returned
                  </summary>
                  <JsonBlock label={`${step.name} returned`} value={step.output} />
                </details>
              )}
            </li>
          );
        })}
      </ol>
    </div>
  );
}
