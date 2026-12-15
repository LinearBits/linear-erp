import type { RunStep } from './runTimeline';
import { stepPresentation, type RunTone, type WorkflowRun } from './runs';

/**
 * The run as a waterfall (linear-erp WorkflowExecutionDetail timeline): each
 * reported step as a bar placed where it started within the run and as long
 * as it took, so the slow step and any waiting stand out.
 */

interface WaterfallBar {
  readonly key: string;
  readonly title: string;
  /** Start within the run, 0–1. */
  readonly offset: number;
  /** Length within the run, 0–1 (a sliver for instant steps). */
  readonly width: number;
  readonly durationMs: number;
  readonly tone: RunTone;
  /** The step is still running. */
  readonly live: boolean;
}

export interface Waterfall {
  readonly totalMs: number;
  readonly bars: readonly WaterfallBar[];
  /** The longest step, by key; '' without bars. */
  readonly slowest: string;
}

const MIN_WIDTH = 0.006;

function at(value: string): number | null {
  const ms = Date.parse(value);
  return Number.isFinite(ms) ? ms : null;
}

export function runWaterfall(run: WorkflowRun, steps: readonly RunStep[], now: number): Waterfall {
  const timed = steps.flatMap((step) => {
    const start = step.record ? at(step.record.startedAt) : null;
    if (!step.record || start === null) return [];
    const presentation = stepPresentation(step.record.status);
    const end = at(step.record.endedAt) ?? (presentation.live ? now : null);
    const duration = step.durationMs ?? (end !== null ? Math.max(0, end - start) : 0);
    return [{ step, start, duration, presentation }];
  });
  if (timed.length === 0) return { totalMs: 0, bars: [], slowest: '' };
  const runStart = Math.min(at(run.startedAt) ?? Infinity, ...timed.map((t) => t.start));
  const runEnd = Math.max(at(run.endedAt) ?? 0, ...timed.map((t) => t.start + t.duration));
  const total = Math.max(1, runEnd - runStart);
  let slowest = timed[0]!;
  for (const t of timed) if (t.duration > slowest.duration) slowest = t;
  return {
    totalMs: runEnd - runStart,
    slowest: slowest.duration > 0 ? slowest.step.key : '',
    bars: timed.map(({ step, start, duration, presentation }) => {
      const offset = Math.min(1, (start - runStart) / total);
      return {
        key: step.key,
        title: step.title,
        offset,
        width: Math.max(MIN_WIDTH, Math.min(1 - offset, duration / total)),
        durationMs: duration,
        tone: presentation.tone,
        live: presentation.live,
      };
    }),
  };
}
