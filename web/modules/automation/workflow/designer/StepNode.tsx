import { createContext, memo, useContext } from 'react';
import { Handle, Position, type NodeProps, type NodeTypes } from '@xyflow/react';
import {
  CheckCircle2Icon,
  GitForkIcon,
  Loader2Icon,
  LockIcon,
  TriangleAlertIcon,
} from 'lucide-react';
import { cn, nodeText, RADIUS_CTRL, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { HANDLE_DOT_CLASS } from '@linearbits/design/canvasMetrics';
import { useAutomationAccess } from '@erp/components/automationAccess';
import { LogicFlowLink } from '@erp/components/LogicFlowButton';
import { useLogicFlow, type LogicFlowTarget } from '@erp/components/logicFlowContext';
import { KIND_TITLES } from '../lib/graph';
import { exitsOf } from '../lib/stepKinds';
import type { WorkflowNode } from '../lib/types';
import { stepSummary } from '../lib/stepWords';
import { useExitHandles } from '../components/useExitHandles';
import { KIND_VISUALS, PORT_TEXT, stepIcon, stepKindLabel } from '../components/visuals';
import { StepFlagsContext } from './stepFlags';

/** Entry and plain exit sit level with the header icon, like n8n's ports. */
const HEADER_PORT = { top: 26 } as const;

/** Compact density hides step summaries so large workflows fit more cards on screen. */
export const StepDensityContext = createContext(false);

function NodeFlowLink({
  target,
  title,
}: {
  readonly target: LogicFlowTarget;
  readonly title: string;
}) {
  const access = useAutomationAccess();
  const flow = useLogicFlow();
  if (!flow.available || !access.rules) return null;
  return (
    <div className="border-t border-edge px-3 py-1.5" onClick={(event) => event.stopPropagation()}>
      <LogicFlowLink
        target={target}
        className={cn(
          nodeText.xs,
          'nodrag nopan inline-flex items-center gap-1 font-medium text-[var(--eh-ink)] hover:underline',
        )}
        aria-label={`View logic flow for ${title}`}
      >
        <GitForkIcon aria-hidden="true" className="size-3 shrink-0" />
        <span>{target.kind === 'table' ? 'View decision tree' : 'View rule flow'}</span>
      </LogicFlowLink>
    </div>
  );
}

/**
 * One workflow step (`.panel-node` in `@erp/components/canvas.css`: soft shadow, a
 * kind-colored top rail, accent ring when selected): header, a summary line,
 * then one row per named exit with its handle on the row.
 */
const StepNode = memo(function StepNode({ id, type, data, selected }: NodeProps<WorkflowNode>) {
  const visual = KIND_VISUALS[type];
  const Icon = stepIcon(type, data);
  const exits = exitsOf(type, data);
  const title = data.title.trim() || KIND_TITLES[type];
  const kind = stepKindLabel(type, data);
  useExitHandles(id, `${exits.plain ? '+' : ''}${exits.ports.map((p) => p.id).join('|')}`);
  const flag = useContext(StepFlagsContext).get(id);
  const compact = useContext(StepDensityContext);
  const flow = useLogicFlow();
  const rawRuleKey =
    data.actionType === 'business_rule' && typeof data.params?.['ruleKey'] === 'string'
      ? data.params['ruleKey'].trim()
      : '';
  const rawTableId =
    data.actionType === 'decision_table' && typeof data.params?.['tableId'] === 'string'
      ? data.params['tableId'].trim()
      : '';
  const linkedTarget: LogicFlowTarget | null =
    flow.available && rawRuleKey
      ? { kind: 'rule', id: rawRuleKey, title }
      : flow.available && rawTableId
        ? { kind: 'table', id: rawTableId, title }
        : null;

  return (
    <div
      className={cn(
        'panel-node relative w-56 bg-panel text-ink',
        RADIUS_SHELL,
        visual.rail,
        selected && 'selected',
        flag && 'outline-2 outline-offset-2',
        flag &&
          (flag.severity === 'error'
            ? 'outline-bad'
            : flag.severity === 'ok'
              ? 'outline-good'
              : 'outline-warn'),
      )}
      data-step-kind={type}
      {...(flag ? { title: flag.message } : {})}
    >
      {type !== 'trigger' && (
        <Handle
          type="target"
          position={Position.Left}
          style={HEADER_PORT}
          className={HANDLE_DOT_CLASS}
          aria-label={`Into ${title}`}
        />
      )}
      <header className={cn('flex items-center gap-2 px-2.5', compact ? 'py-2' : 'pt-2.5 pb-1.5')}>
        <span
          aria-hidden="true"
          className={cn(RADIUS_CTRL, 'grid size-8 shrink-0 place-items-center', visual.tile)}
        >
          <Icon className="size-4" />
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(nodeText.sm, 'block truncate font-semibold')}>{title}</span>
          {kind !== title && (
            <span className={cn(nodeText.xs, 'flex items-center gap-1 truncate text-ink3')}>
              {type === 'logic' && <LockIcon aria-hidden="true" className="size-3 shrink-0" />}
              <span className="truncate">{kind}</span>
            </span>
          )}
        </span>
        {flag && (
          <span
            className={cn(
              'shrink-0',
              flag.severity === 'error'
                ? 'text-bad'
                : flag.severity === 'ok'
                  ? 'text-good'
                  : 'text-warn',
            )}
            role="img"
            aria-label={flag.message}
          >
            {flag.runStatus === 'running' ? (
              <Loader2Icon
                aria-hidden="true"
                className="size-4 animate-spin motion-reduce:animate-none"
              />
            ) : flag.runStatus === 'completed' ? (
              <CheckCircle2Icon aria-hidden="true" className="size-4" />
            ) : (
              <TriangleAlertIcon aria-hidden="true" className="size-4" />
            )}
          </span>
        )}
      </header>
      {(!compact || type === 'note') && (
        <p
          className={cn(
            nodeText.xs,
            'px-3 pb-2.5 wrap-anywhere text-ink2',
            type === 'script' && 'font-mono',
          )}
        >
          <span className="line-clamp-2">{stepSummary(type, data)}</span>
        </p>
      )}
      {linkedTarget && <NodeFlowLink target={linkedTarget} title={title} />}
      {exits.plain && (
        <Handle
          type="source"
          position={Position.Right}
          style={HEADER_PORT}
          className={HANDLE_DOT_CLASS}
          aria-label={`Out of ${title}`}
        />
      )}
      {exits.ports.length > 0 && (
        <ul className="border-t border-edge py-1" aria-label={`Exits of ${title}`}>
          {exits.ports.map((port) => (
            <li key={port.id} className="relative flex h-6 items-center justify-end pe-4 ps-3">
              <span className={cn(nodeText.xs, 'truncate font-medium', PORT_TEXT[port.tone])}>
                {port.label}
              </span>
              <Handle
                id={port.id}
                type="source"
                position={Position.Right}
                className={HANDLE_DOT_CLASS}
                aria-label={`${port.label} exit of ${title}`}
              />
            </li>
          ))}
        </ul>
      )}
    </div>
  );
});

/** A sticky note: canvas-only, saved in the document's view and never run. */
const NoteNode = memo(function NoteNode({ data, selected }: NodeProps<WorkflowNode>) {
  return (
    <div
      className={cn(
        'panel-node relative w-56 bg-warnbg px-3 py-2.5 text-ink [--panel-accent:var(--warn)]',
        RADIUS_SHELL,
        selected && 'selected',
      )}
    >
      <p
        className={cn(
          nodeText.sm,
          'whitespace-pre-wrap break-words',
          !data.text?.trim() && 'text-ink3',
        )}
      >
        {data.text?.trim() || 'Empty note'}
      </p>
    </div>
  );
});

export const WORKFLOW_NODE_TYPES: NodeTypes = {
  trigger: StepNode,
  condition: StepNode,
  branch: StepNode,
  action: StepNode,
  output: StepNode,
  delay: StepNode,
  script: StepNode,
  logic: StepNode,
  note: NoteNode,
};
