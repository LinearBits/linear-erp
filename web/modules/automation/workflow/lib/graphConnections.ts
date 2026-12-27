import { ERROR_PORT, exitsOf } from './stepKinds';
import type { WorkflowEdge, WorkflowNode } from './types';

/** Which wires the designer may draw, and where each exit of a step leads. */

// ── Connections ─────────────────────────────────────────────────────────────

export interface WorkflowConnection {
  readonly source: string | null;
  readonly target: string | null;
  readonly sourceHandle?: string | null | undefined;
  readonly data?: { readonly sourceOutput?: unknown } | undefined;
}

/** The named exit a wire leaves by; null for the plain one. */
export function sourcePortOf(c: WorkflowConnection): string | null {
  const port = c.data?.sourceOutput;
  return c.sourceHandle || (typeof port === 'string' && port ? port : null);
}

function reaches(start: string, goal: string, edges: readonly WorkflowEdge[]): boolean {
  const next = new Map<string, string[]>();
  for (const edge of edges) next.set(edge.source, [...(next.get(edge.source) ?? []), edge.target]);
  const seen = new Set<string>();
  const stack = [start];
  for (let current = stack.pop(); current !== undefined; current = stack.pop()) {
    if (current === goal) return true;
    if (seen.has(current)) continue;
    seen.add(current);
    stack.push(...(next.get(current) ?? []));
  }
  return false;
}

/**
 * Why a connection cannot be drawn, or null: both ends exist and differ,
 * nothing flows into the start or out of an output, notes have no ports,
 * a source port carries one edge, and the graph stays acyclic.
 */
export function connectionRejection(
  connection: WorkflowConnection,
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
): string | null {
  const { source, target } = connection;
  if (!source || !target) return 'Drop the wire on a step';
  if (source === target) return 'A step cannot connect to itself';
  const from = nodes.find((n) => n.id === source);
  const to = nodes.find((n) => n.id === target);
  if (!from || !to) return 'Drop the wire on a step';
  if (from.type === 'note' || to.type === 'note') return 'Notes have no connections';
  if (from.type === 'output') return 'An output ends the run';
  if (to.type === 'trigger') return 'Nothing can run before the start';
  const port = sourcePortOf(connection);
  if (edges.some((e) => e.source === source && sourcePortOf(e) === port))
    return 'That exit already has a connection';
  if (reaches(target, source, edges)) return 'That connection would make a loop';
  return null;
}

// ── Exits by choice (the inspector's "Next step") ───────────────────────────

/** `port` null is the plain exit: an edge drawn without a named handle. */
function leavesBy(edge: WorkflowEdge, source: string, port: string | null): boolean {
  return edge.source === source && (port ? edge.sourceHandle === port : !edge.sourceHandle);
}

/** The step an exit leads to, if it is connected. */
export function exitTarget(
  edges: readonly WorkflowEdge[],
  source: string,
  port: string | null,
): string | undefined {
  return edges.find((edge) => leavesBy(edge, source, port))?.target;
}

/** An exit of a step; `port` null is the plain one. */
export interface StepExit {
  readonly source: WorkflowNode;
  readonly port: string | null;
}

function freeExit(node: WorkflowNode, edges: readonly WorkflowEdge[]): StepExit | null {
  if (!node.type) return null;
  const { plain, ports } = exitsOf(node.type, node.data);
  const exits = [...(plain ? [null] : []), ...ports.map(({ id }) => id)];
  const port = exits.find((id) => id !== ERROR_PORT && !exitTarget(edges, node.id, id));
  return port === undefined ? null : { source: node, port };
}

/**
 * Where a step that is added without a wire goes on from: the first free exit
 * of the selected step or, with nothing selected, of the only step that has
 * one. Null when nothing is free or there is more than one to choose from.
 */
export function exitToContinue(
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
): StepExit | null {
  const selected = nodes.filter((node) => node.selected);
  const free = (selected.length > 0 ? selected : nodes).flatMap(
    (node) => freeExit(node, edges) ?? [],
  );
  return selected.length <= 1 && free.length === 1 ? free[0]! : null;
}

/** Steps the exit may lead to instead of where it leads now. */
export function exitChoices(
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
  source: string,
  port: string | null,
): WorkflowNode[] {
  const rest = edges.filter((edge) => !leavesBy(edge, source, port));
  return nodes.filter(
    (node) =>
      node.id !== source &&
      connectionRejection({ source, target: node.id, sourceHandle: port }, nodes, rest) === null,
  );
}

/**
 * The edges once the exit leads to `target` (or nowhere, for null). The
 * replaced edge's executor ports carry over; `rejection` says why it cannot.
 */
export function pointExit(
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
  exit: { readonly source: string; readonly port: string | null; readonly target: string | null },
  newId: string,
): { readonly edges: WorkflowEdge[]; readonly rejection: string | null } {
  const { source, port, target } = exit;
  const replaced = edges.find((edge) => leavesBy(edge, source, port));
  const rest = edges.filter((edge) => edge !== replaced);
  if (!target) return { edges: rest, rejection: null };
  if (replaced?.target === target) return { edges: [...edges], rejection: null };
  const rejection = connectionRejection({ source, target, sourceHandle: port }, nodes, rest);
  if (rejection) return { edges: [...edges], rejection };
  const edge: WorkflowEdge = {
    id: newId,
    source,
    target,
    type: 'workflow',
    sourceHandle: port,
    targetHandle: null,
    ...(replaced?.data ? { data: replaced.data } : {}),
  };
  return { edges: [...rest, edge], rejection: null };
}
