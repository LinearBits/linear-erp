import { memo, useEffect } from 'react';
import {
  Handle,
  Position,
  useUpdateNodeInternals,
  type Node,
  type NodeProps,
  type NodeTypes,
} from '@xyflow/react';
import {
  BracesIcon,
  CheckCircle2Icon,
  GitForkIcon,
  LogInIcon,
  LogOutIcon,
  Table2Icon,
  TriangleAlertIcon,
} from 'lucide-react';
import { cn, nodeText, RADIUS_CTRL, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { HANDLE_DOT_CLASS } from '@linearbits/design/canvasMetrics';
import { branchLabel, KIND_LABEL, nodeSummary, type GraphNode, type GraphNodeKind } from './graph';

/** What a step card shows besides its step: did the last trace run it, and is it flagged. */
export interface StepCardData extends Record<string, unknown> {
  readonly step: GraphNode;
  /** The last scenario ran this step (undefined before any scenario ran). */
  readonly ran?: boolean | undefined;
  /** Branch ids the last scenario took out of this switch. */
  readonly taken?: readonly string[] | undefined;
  readonly problem?: string | undefined;
}

export type StepCard = Node<StepCardData, 'step'>;

const ICONS: Readonly<Record<GraphNodeKind, typeof Table2Icon>> = {
  request: LogInIcon,
  response: LogOutIcon,
  switch: GitForkIcon,
  table: Table2Icon,
  expression: BracesIcon,
};

const TILE: Readonly<Record<GraphNodeKind, string>> = {
  request: 'bg-panel2 text-ink2',
  response: 'bg-panel2 text-ink2',
  switch: 'bg-warnbg text-warn',
  table: 'bg-accentbg text-accent',
  expression: 'bg-goodbg text-good',
};

const RAIL: Readonly<Record<GraphNodeKind, string>> = {
  request: '[--panel-accent:var(--edge)]',
  response: '[--panel-accent:var(--edge)]',
  switch: '[--panel-accent:var(--warn)]',
  table: '[--panel-accent:var(--accent)]',
  expression: '[--panel-accent:var(--good)]',
};

const HEADER_PORT = { top: 30 } as const;

/**
 * One step of a decision tree on the canvas: icon, name and a summary, an
 * entry on the left (not for the request), an exit on the right (one per
 * branch for a switch, none for the response). After a scenario ran, steps
 * it did not reach are dimmed and the ones it ran carry a check.
 */
const StepCardNode = memo(function StepCardNode({ id, data, selected }: NodeProps<StepCard>) {
  const { step, ran, taken, problem } = data;
  const Icon = ICONS[step.kind];
  const updateInternals = useUpdateNodeInternals();
  const portKey = step.kind === 'switch' ? step.branches.map((b) => b.id).join('|') : '';
  useEffect(() => updateInternals(id), [id, portKey, updateInternals]);
  const skipped = ran === false;

  return (
    <div
      className={cn(
        'panel-node relative w-64 bg-panel text-ink transition-opacity',
        RADIUS_SHELL,
        RAIL[step.kind],
        selected && 'selected',
        skipped && 'opacity-45',
        ran && 'outline-2 outline-offset-2 outline-good',
        problem && !ran && 'outline-2 outline-offset-2 outline-warn',
      )}
      data-step-kind={step.kind}
      data-ran={ran === undefined ? undefined : String(ran)}
      {...(problem ? { title: problem } : {})}
    >
      {step.kind !== 'request' && (
        <Handle
          type="target"
          position={Position.Left}
          style={HEADER_PORT}
          className={HANDLE_DOT_CLASS}
          aria-label={`Into ${step.name}`}
        />
      )}
      <header className="flex items-center gap-2 px-3 pt-3 pb-1.5">
        <span
          aria-hidden="true"
          className={cn(RADIUS_CTRL, 'grid size-8 shrink-0 place-items-center', TILE[step.kind])}
        >
          <Icon className="size-4" />
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(nodeText.sm, 'block truncate font-semibold')}>{step.name}</span>
          <span className={cn(nodeText.xs, 'block truncate text-ink3')}>
            {KIND_LABEL[step.kind]}
          </span>
        </span>
        {ran && (
          <CheckCircle2Icon
            aria-label="Ran in the last scenario"
            className="size-4 shrink-0 text-good"
          />
        )}
        {problem && !ran && (
          <TriangleAlertIcon aria-label={problem} className="size-4 shrink-0 text-warn" />
        )}
      </header>
      <p className={cn(nodeText.xs, 'line-clamp-2 px-3 pb-3 font-mono break-all text-ink2')}>
        {nodeSummary(step)}
      </p>
      {step.kind === 'switch' ? (
        <ul className="border-t border-edge py-1" aria-label={`Branches of ${step.name}`}>
          {step.branches.map((branch) => {
            const label = branchLabel(step, branch);
            const followed = taken?.includes(branch.id);
            return (
              <li key={branch.id} className="relative flex h-7 items-center justify-end ps-3 pe-4">
                <span
                  className={cn(
                    nodeText.xs,
                    'truncate font-mono font-medium',
                    followed ? 'text-good' : branch.condition.trim() ? 'text-ink2' : 'text-ink3',
                  )}
                  title={label}
                >
                  {label}
                </span>
                <Handle
                  id={branch.id}
                  type="source"
                  position={Position.Right}
                  className={HANDLE_DOT_CLASS}
                  aria-label={`${label} branch of ${step.name}`}
                />
              </li>
            );
          })}
        </ul>
      ) : (
        step.kind !== 'response' && (
          <Handle
            type="source"
            position={Position.Right}
            style={HEADER_PORT}
            className={HANDLE_DOT_CLASS}
            aria-label={`Out of ${step.name}`}
          />
        )
      )}
    </div>
  );
});

export const STEP_NODE_TYPES: NodeTypes = { step: StepCardNode };
