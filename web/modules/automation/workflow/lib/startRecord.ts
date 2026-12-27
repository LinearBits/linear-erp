import { entityNoun } from '@erp/kit/entity';
import { defaultActionParams, getAction } from './actions';
import { createWorkflowNode } from './graph';
import type { WorkflowEdge, WorkflowNode } from './types';

/**
 * A run somebody starts from a record is told which record it is, not what the
 * record holds: a step has to look it up before others can read its fields.
 */

export const STARTED_FOR = '{{env.entityId}}';
export const STARTED_FOR_NAME = '{{env.entityName}}';

const LOOK_UP = 'find_record';
const STEP_WIDTH = 300;

/** Whether some step looks up the record a run was started for. */
export const looksUpRecord = (nodes: readonly WorkflowNode[]): boolean =>
  nodes.some(
    ({ data }) => data.actionType === LOOK_UP && data.params?.['entityId'] === STARTED_FOR,
  );

/** The graph with that step right after the start, before everything the start led to. */
export function withRecordLookup(
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
  entityType: string,
  edgeId: () => string,
): { readonly nodes: WorkflowNode[]; readonly edges: WorkflowEdge[]; readonly added: string } {
  const start = nodes.find((node) => node.type === 'trigger');
  const action = getAction(LOOK_UP);
  const step = createWorkflowNode(
    'action',
    start ? { x: start.position.x + STEP_WIDTH, y: start.position.y } : { x: STEP_WIDTH, y: 0 },
    {
      title: `Look up the ${entityNoun(entityType)}`,
      actionType: LOOK_UP,
      params: {
        ...(action ? defaultActionParams(action) : {}),
        entityType,
        entityId: STARTED_FOR,
      },
    },
  );
  if (!start) return { nodes: [...nodes, step], edges: [...edges], added: step.id };
  return {
    nodes: [
      ...nodes.map((node) =>
        node.id !== start.id && node.type !== 'note' && node.position.x > start.position.x
          ? { ...node, position: { ...node.position, x: node.position.x + STEP_WIDTH } }
          : node,
      ),
      step,
    ],
    edges: [
      ...edges.map((edge) => (edge.source === start.id ? { ...edge, source: step.id } : edge)),
      {
        id: edgeId(),
        source: start.id,
        target: step.id,
        type: 'workflow',
        sourceHandle: null,
        targetHandle: null,
      },
    ],
    added: step.id,
  };
}
