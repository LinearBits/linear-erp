import type { Edge } from '@xyflow/react';
import { applyEdgeAppearance } from '@/lib/canvas/edgeAppearance';
import { exitChoices, exitTarget } from '../lib/graphConnections';
import { ERROR_PORT, exitsOf } from '../lib/stepKinds';
import type { WorkflowEdge, WorkflowNode, WorkflowPort } from '../lib/types';
import { PORT_STROKE } from '../components/visuals';
import { stepTitle } from './canvasHelpers';

/** One exit of the selected step and the steps it may lead to. `port` null is the plain exit. */
export interface ExitChoice {
  readonly port: WorkflowPort | null;
  /** The connected step's id; empty when the exit leads nowhere. */
  readonly target: string;
  readonly options: readonly { readonly id: string; readonly title: string }[];
}

/**
 * The wires as drawn: each takes its exit's label and colour, points at its
 * target, and the error exit is dashed.
 */
export function displayEdgesOf(
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
): Edge[] {
  const byId = new Map(nodes.map((n) => [n.id, n]));
  return edges.map((edge): Edge => {
    const source = byId.get(edge.source);
    const port =
      source?.type && edge.sourceHandle
        ? exitsOf(source.type, source.data).ports.find((p) => p.id === edge.sourceHandle)
        : undefined;
    const stroke = port ? PORT_STROKE[port.tone] : undefined;
    return applyEdgeAppearance({
      ...edge,
      ...(edge.label || !port ? {} : { label: port.label }),
      data: {
        ...edge.data,
        arrow: 'end',
        ...(stroke ? { stroke } : {}),
        ...(port?.id === ERROR_PORT ? { dash: 'dashed' } : {}),
      },
    });
  });
}

/** The selected step's exits for the inspector's "Next step", with where each may lead. */
export function exitChoicesOf(
  selected: WorkflowNode | undefined,
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
): ExitChoice[] {
  if (!selected?.type) return [];
  const exits = exitsOf(selected.type, selected.data);
  const ports: (WorkflowPort | null)[] = [...(exits.plain ? [null] : []), ...exits.ports];
  return ports.map((port) => ({
    port,
    target: exitTarget(edges, selected.id, port?.id ?? null) ?? '',
    options: exitChoices(nodes, edges, selected.id, port?.id ?? null).map((n) => ({
      id: n.id,
      title: stepTitle(n),
    })),
  }));
}
