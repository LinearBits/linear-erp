import { memo } from 'react';
import {
  BaseEdge,
  EdgeLabelRenderer,
  getSmoothStepPath,
  useReactFlow,
  useStore,
  type EdgeProps,
  type EdgeTypes,
} from '@xyflow/react';
import { XIcon } from 'lucide-react';
import { cn } from '@linearbits/sdk/ui';

const SMOOTH_STEP_RADIUS = 12;
const STEP_OFFSET = 24;

/**
 * A workflow wire: rounded steps from exit to entry, its label (an explicit
 * one, or the exit it leaves — "true", "Approved", a branch case) in the
 * `.edge-pill` at its middle, and a remove button while it is selected.
 */
const WorkflowEdgeView = memo(function WorkflowEdgeView({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
  label,
  markerEnd,
  style,
  selected,
}: EdgeProps) {
  const { deleteElements } = useReactFlow();
  const editable = useStore((s) => s.nodesConnectable);
  const [path, labelX, labelY] = getSmoothStepPath({
    sourceX,
    sourceY,
    sourcePosition,
    targetX,
    targetY,
    targetPosition,
    borderRadius: SMOOTH_STEP_RADIUS,
    offset: STEP_OFFSET,
  });
  const text = typeof label === 'string' ? label : '';
  const showRemove = editable && selected;
  return (
    <>
      <BaseEdge
        id={id}
        path={path}
        {...(markerEnd ? { markerEnd } : {})}
        {...(style ? { style } : {})}
        interactionWidth={18}
      />
      {(text || showRemove) && (
        <EdgeLabelRenderer>
          <div
            className={cn('edge-pill nodrag nopan', selected && 'edge-pill--active')}
            style={{ transform: `translate(-50%, -50%) translate(${labelX}px, ${labelY}px)` }}
          >
            {text && <span className="edge-pill__label">{text}</span>}
            {showRemove && (
              <button
                tabIndex={0}
                type="button"
                className="edge-delete"
                aria-label={text ? `Remove the ${text} connection` : 'Remove connection'}
                onClick={() => void deleteElements({ edges: [{ id }] })}
              >
                <XIcon aria-hidden="true" className="size-3" />
              </button>
            )}
          </div>
        </EdgeLabelRenderer>
      )}
    </>
  );
});

export const WORKFLOW_EDGE_TYPES: EdgeTypes = { workflow: WorkflowEdgeView };
