import type { Edge, Node } from '@xyflow/react';
import type { ConditionList } from './conditions';

/**
 * The workflow graph in both shapes: as the ERP workflow API stores it
 * (executor nodes with named inputs) and as the designer edits it (one
 * React Flow node per step, its settings flat in `data`).
 */

export const WORKFLOW_NODE_KINDS = [
  'trigger',
  'condition',
  'branch',
  'action',
  'output',
  'delay',
  'script',
  'logic',
  'note',
] as const;

export type WorkflowNodeKind = (typeof WORKFLOW_NODE_KINDS)[number];

/** An executor port (`Parameter`), kept as the API returned it. */
export interface BackendParameter {
  name: string;
  value?: unknown;
  type?: string | undefined;
  description?: string | undefined;
  required?: boolean | undefined;
  hidden?: boolean | undefined;
  repeated?: boolean | undefined;
}

/** A stored step without its id and position. */
export interface StoredNode {
  type: string;
  name?: string | undefined;
  description?: string | undefined;
  icon?: string | undefined;
  inputs?: BackendParameter[] | undefined;
  outputs?: BackendParameter[] | undefined;
  credentialId?: string | undefined;
  metadata?: Record<string, string> | undefined;
  data?: Record<string, unknown> | undefined;
}

export interface BackendNode extends StoredNode {
  id: string;
  position: { x: number; y: number };
}

export interface BackendEdge {
  id?: string | undefined;
  source: string;
  target: string;
  sourceOutput?: string | undefined;
  targetInput?: string | undefined;
  label?: string | undefined;
}

export interface BackendGraph {
  nodes: BackendNode[];
  edges: BackendEdge[];
  /** The canvas's own state (viewport, sticky notes); the executor never reads it. */
  view?: Record<string, unknown> | undefined;
}

export interface BranchCase {
  /** `case_<n>`: the executor output name and the canvas handle. */
  id: string;
  label: string;
  /** Compared with the selector; the label when empty. */
  match?: string | undefined;
}

export const DELAY_UNITS = ['ms', 's', 'm', 'h', 'd'] as const;
export type DelayUnit = (typeof DELAY_UNITS)[number];

type ScriptLanguage = 'js' | 'expression';

/** What a failing action or script does after its retries: fail the run, or take its error exit. */
type OnError = 'stop' | 'errorPath';

/** Everything a step stores; the kind decides which fields are read. */
export type WorkflowNodeData = {
  title: string;
  event?: string | undefined;
  cron?: string | undefined;
  cronTimezone?: string | undefined;
  entityType?: string | undefined;
  toStatus?: string | undefined;
  /** What a condition asks, as a list of comparisons. */
  conditions?: ConditionList | undefined;
  /** A condition as text: one that a list cannot show, or that somebody prefers to write. */
  expression?: string | undefined;
  /** What a condition written as text reads instead of the record that started the run. */
  expressionInput?: unknown;
  selector?: string | undefined;
  cases?: BranchCase[] | undefined;
  actionType?: string | undefined;
  params?: Record<string, unknown> | undefined;
  result?: string | undefined;
  delayAmount?: number | string | undefined;
  delayUnit?: DelayUnit | undefined;
  scriptLanguage?: ScriptLanguage | undefined;
  scriptCode?: string | undefined;
  /** Sticky note text and the tone linear-erp gave it. */
  text?: string | undefined;
  tone?: string | undefined;
  /** Executor type of a step the designer shows read-only. */
  backendType?: string | undefined;
  retries?: number | undefined;
  onError?: OnError | undefined;
  /** The step as it was loaded; a save writes back what no editor here covers. */
  backend?: StoredNode | undefined;
};

/** Executor ports of an edge drawn between the plain handles. */
type WorkflowEdgeData = {
  sourceOutput?: string | undefined;
  targetInput?: string | undefined;
};

export type WorkflowNode = Node<WorkflowNodeData, WorkflowNodeKind>;
export type WorkflowEdge = Edge<WorkflowEdgeData>;

export interface WorkflowGraph {
  nodes: WorkflowNode[];
  edges: WorkflowEdge[];
  view?: Record<string, unknown> | undefined;
}

/** A named exit of a step (condition true/false, a branch case, an approval outcome). */
export interface WorkflowPort {
  readonly id: string;
  readonly label: string;
  readonly tone: 'good' | 'bad' | 'accent' | 'neutral';
}
