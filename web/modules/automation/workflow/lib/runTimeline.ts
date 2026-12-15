import { humanize } from '@erp/kit/entity';
import { formatDecimal } from '@erp/kit/format';
import { backendNodeToCanvas } from './graph';
import { runPresentation, stepPresentation, type RunStepRecord, type WorkflowRun } from './runs';
import type { BackendNode, WorkflowNodeData, WorkflowNodeKind } from './types';
import { text } from './value';

/** How long a run and its steps took, and the run's steps in the order they ran. */

// ── Timing ──────────────────────────────────────────────────────────────────

function epoch(value: string): number | null {
  if (!value) return null;
  const ms = Date.parse(value);
  return Number.isNaN(ms) ? null : ms;
}

/** Milliseconds between two timestamps; a missing end reads as `now` when given. */
export function elapsedMs(start: string, end: string, now?: number): number | null {
  const from = epoch(start);
  const to = epoch(end) ?? now ?? null;
  if (from === null || to === null) return null;
  return Math.max(0, to - from);
}

export function runDurationMs(run: WorkflowRun, now?: number): number | null {
  const live = runPresentation(run.status).live;
  return elapsedMs(run.startedAt || run.createdAt, run.endedAt, live ? now : undefined);
}

/** "240 ms", "4.2 s", "3 min 12 s", "2 h 5 min", "3 d 4 h". */
export function formatDuration(ms: number | null): string {
  if (ms === null || !Number.isFinite(ms) || ms < 0) return '';
  if (ms < 1000) return `${Math.round(ms)} ms`;
  const seconds = ms / 1000;
  if (seconds < 60) return `${seconds < 10 ? formatDecimal(seconds, 1) : Math.round(seconds)} s`;
  const totalSeconds = Math.round(seconds);
  const minutes = Math.floor(totalSeconds / 60);
  if (minutes < 60) {
    const rest = totalSeconds % 60;
    return rest ? `${minutes} min ${rest} s` : `${minutes} min`;
  }
  const hours = Math.floor(minutes / 60);
  if (hours < 24) {
    const rest = minutes % 60;
    return rest ? `${hours} h ${rest} min` : `${hours} h`;
  }
  const days = Math.floor(hours / 24);
  const rest = hours % 24;
  return rest ? `${days} d ${rest} h` : `${days} d`;
}

// ── Step timeline ───────────────────────────────────────────────────────────

export interface RunStep {
  /** Stable across polls: the node id, numbered should it ever repeat. */
  readonly key: string;
  readonly nodeId: string;
  readonly title: string;
  readonly kind: WorkflowNodeKind;
  readonly data: WorkflowNodeData;
  /** The run reported this step (it may still be pending). */
  readonly reported: boolean;
  readonly record: RunStepRecord | null;
  readonly durationMs: number | null;
}

/** `receive-erp-event` → "Receive erp event". */
function humanizeType(type: string): string {
  return type ? humanize(type.replace(/^logic:/, '').replace(/[.\s]+/g, ' ')) : '';
}

function definitionStep(node: BackendNode | undefined, nodeId: string) {
  const type = text(node?.type);
  if (node && type) {
    try {
      const canvas = backendNodeToCanvas({ ...node, position: node.position ?? { x: 0, y: 0 } });
      return {
        kind: canvas.type ?? 'logic',
        data: canvas.data,
        title: canvas.data.title || humanizeType(type) || nodeId,
      };
    } catch {
      // A step the designer cannot read still shows under its stored name.
    }
  }
  const title = text(node?.name) || humanizeType(type) || nodeId;
  return {
    kind: 'logic' as const,
    data: { title, ...(type ? { backendType: type } : {}) },
    title,
  };
}

function stepDuration(step: RunStepRecord): number | null {
  if (step.durationMs !== null && step.durationMs > 0) return step.durationMs;
  return elapsedMs(step.startedAt, step.endedAt);
}

/**
 * The run's timeline: the steps the engine reported, in the order it ran them
 * (a live run lists its plan, the steps ahead as pending), then the workflow's
 * other steps from the definition snapshot, which the run never reached.
 */
export function buildRunSteps(run: WorkflowRun): RunStep[] {
  const byId = new Map(run.definition.map((node) => [node.id, node]));
  const used = new Map<string, number>();
  const keyFor = (nodeId: string) => {
    const count = (used.get(nodeId) ?? 0) + 1;
    used.set(nodeId, count);
    return count === 1 ? nodeId : `${nodeId}#${count}`;
  };
  const steps: RunStep[] = run.steps.map((step) => ({
    key: keyFor(step.nodeId),
    nodeId: step.nodeId,
    ...definitionStep(byId.get(step.nodeId), step.nodeId),
    reported: true,
    record: step,
    durationMs: stepDuration(step),
  }));
  for (const node of run.definition) {
    if (used.has(node.id)) continue;
    const step = definitionStep(node, node.id);
    if (step.kind === 'note') continue;
    steps.push({
      key: keyFor(node.id),
      nodeId: node.id,
      ...step,
      reported: false,
      record: null,
      durationMs: null,
    });
  }
  return steps;
}

/** Steps done and failed, for the run summary. */
export function summarizeRunSteps(steps: readonly RunStep[]): {
  readonly total: number;
  readonly done: number;
  readonly failed: number;
} {
  let done = 0;
  let failed = 0;
  for (const step of steps) {
    const phase = stepPresentation(step.record?.status).phase;
    if (phase === 'succeeded') done += 1;
    else if (phase === 'failed') failed += 1;
  }
  return { total: steps.length, done, failed };
}

/** The first step that failed, to point the designer at. */
export function failedStepId(run: WorkflowRun): string | undefined {
  return run.steps.find((step) => runPresentation(step.status).phase === 'failed')?.nodeId;
}

/** Indented JSON for a data panel; values JSON cannot hold read as text. */
export function prettyJson(value: unknown): string {
  try {
    return JSON.stringify(value, null, 2) ?? String(value);
  } catch {
    return String(value);
  }
}
