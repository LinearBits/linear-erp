import { createContext, useContext } from 'react';

/**
 * Shared host-seam contract for opening the interactive Logic Flow & Decision
 * Tree canvas dialog from any ERP module or shell surface without importing
 * `modules/automation/workflow` directly (preserving `check-arch.mjs` module
 * isolation).
 */

export type LogicFlowKind = 'rule' | 'table' | 'workflow';

export type LogicFlowTab = 'flow' | 'details' | 'try' | 'history' | 'versions' | 'runs';

export interface LogicFlowTraceChange {
  readonly field: string;
  readonly before?: unknown;
  readonly after?: unknown;
}

export interface LogicFlowTraceStep {
  readonly nodeId: string;
  readonly name: string;
  readonly type: string;
  readonly order: number;
  readonly input: unknown;
  readonly output: unknown;
  readonly duration: string;
  readonly matchedRules: readonly string[];
  readonly branches: readonly string[];
  readonly changed: readonly LogicFlowTraceChange[];
}

export interface LogicFlowTarget {
  readonly kind: LogicFlowKind;
  /** Rule key (`kind: 'rule'`), decision table ID (`kind: 'table'`), or workflow ID (`kind: 'workflow'`). */
  readonly id: string;
  /** Optional display label shown while the rule/workflow loads. */
  readonly title?: string | undefined;
  /** Optional secondary line (e.g. "Asked when a sale is completed"). */
  readonly subtitle?: string | undefined;
  /** Optional `GET /logic-executions/{id}` to load and highlight the actual execution trace. */
  readonly executionId?: string | undefined;
  /** Optional `GET /executions/{id}` to show the run's immutable workflow snapshot and step outcomes. */
  readonly runId?: string | undefined;
  /** Optional inline trace steps (e.g. from a workflow run step or a fresh try). */
  readonly trace?: readonly LogicFlowTraceStep[] | undefined;
  /** Optional execution duration label (e.g. "4 ms"). */
  readonly duration?: string | undefined;
  /** Optional inline JDM document override (draft, pending change, or historical revision). */
  readonly content?: unknown;
  /** Optional previous JDM document or workflow graph for visual Before/After comparison. */
  readonly compareContent?: unknown;
  /** Label for `compareContent` (default: "Before"). */
  readonly compareLabel?: string | undefined;
  /** Optional label for `content` (default: "Proposed"). */
  readonly contentLabel?: string | undefined;
  /** Optional record context for trying the rule against the current record. */
  readonly entityType?: string | undefined;
  readonly entityId?: string | undefined;
  /** Optional starting tab inside the dialog (defaults to `'flow'`). */
  readonly initialTab?: LogicFlowTab | undefined;
  /** Opens directly in edit mode when permitted (rules only). */
  readonly startEditing?: boolean | undefined;
}

export interface LogicFlowDialogProps {
  readonly stack: readonly LogicFlowTarget[];
  readonly onPush: (target: LogicFlowTarget) => void;
  readonly onPop: () => void;
  readonly onJump: (index: number) => void;
  readonly onClose: () => void;
}

export interface LogicFlowApi {
  readonly available: boolean;
  /** Opens a fresh logic flow dialog for `target` (replacing any open stack). */
  readonly openLogicFlow: (target: LogicFlowTarget) => void;
  /** Drills into `target` on top of the current dialog stack (Back returns). */
  readonly pushLogicFlow: (target: LogicFlowTarget) => void;
  readonly closeLogicFlow: () => void;
}

const NOOP_LOGIC_FLOW: LogicFlowApi = {
  available: false,
  openLogicFlow: () => undefined,
  pushLogicFlow: () => undefined,
  closeLogicFlow: () => undefined,
};

export const LogicFlowContext = createContext<LogicFlowApi>(NOOP_LOGIC_FLOW);

/** Accesses the workspace-wide Logic Flow & Decision Tree canvas dialog. */
export function useLogicFlow(): LogicFlowApi {
  return useContext(LogicFlowContext);
}
