import { cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import type { DecisionGraph } from './graph';
import { linkFrom, nextSteps } from './graphEdit';

/** Moves the link that leaves a step (one way out of a split) to `target`, or takes it away. */
export type LinkStep = (source: string, branch: string | undefined, target: string) => void;

/** The step that comes next, chosen by its name: the same as drawing the link. */
export function NextStep({
  graph,
  source,
  branch,
  label,
  onLink,
}: {
  readonly graph: DecisionGraph;
  readonly source: string;
  readonly branch?: string | undefined;
  readonly label: string;
  readonly onLink: LinkStep;
}) {
  const target = linkFrom(graph, source, branch)?.target ?? '';
  const steps = nextSteps(graph, source);
  const listed = target === '' || steps.some((step) => step.value === target);
  return (
    <Field label={label} dense>
      <select
        className={cn(INPUT_CLS, 'erp-select')}
        value={target}
        onChange={(event) => onLink(source, branch, event.target.value)}
      >
        <option value="">Nothing yet</option>
        {!listed && (
          <option value={target}>
            {graph.nodes.find((node) => node.id === target)?.name ?? target}
          </option>
        )}
        {steps.map((step) => (
          <option key={step.value} value={step.value}>
            {step.label}
          </option>
        ))}
      </select>
    </Field>
  );
}
