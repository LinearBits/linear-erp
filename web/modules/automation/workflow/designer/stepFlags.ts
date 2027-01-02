import { createContext } from 'react';
import { runPresentation, type WorkflowRun } from '../lib/runs';
import type { WorkflowIssue } from '../lib/workflowApi';

type StepRunStatus = 'running' | 'completed' | 'failed' | 'pending' | 'skipped';

/** Something wrong with one step, or its live status during a test run. */
export interface StepFlag {
  readonly message: string;
  readonly severity: 'error' | 'warning' | 'ok';
  readonly runStatus?: StepRunStatus | undefined;
}

/** Flags by node id, read by every step on the canvas. */
export const StepFlagsContext = createContext<ReadonlyMap<string, StepFlag>>(new Map());

/**
 * One flag per step: the server's first issue for it, overridden by the test
 * run's outcome for that step, overridden by the problem that stopped a save.
 */
export function buildStepFlags(
  issues: readonly WorkflowIssue[],
  testRun: WorkflowRun | undefined,
  problem: { readonly nodeId: string | undefined; readonly message: string } | null,
): Map<string, StepFlag> {
  const map = new Map<string, StepFlag>();
  for (const issue of issues) {
    if (!issue.nodeId || map.has(issue.nodeId)) continue;
    map.set(issue.nodeId, {
      message: issue.message,
      severity: issue.severity === 'error' ? 'error' : 'warning',
    });
  }
  for (const step of testRun?.steps ?? []) {
    const phase = runPresentation(step.status).phase;
    if (phase === 'failed') {
      map.set(step.nodeId, {
        message: `Failed in the test run: ${step.error || testRun?.error || 'no reason given'}`,
        severity: 'error',
        runStatus: 'failed',
      });
    } else if (phase === 'running') {
      map.set(step.nodeId, { message: 'Running step…', severity: 'warning', runStatus: 'running' });
    } else if (phase === 'waiting') {
      map.set(step.nodeId, {
        message: 'Waiting for decision…',
        severity: 'warning',
        runStatus: 'pending',
      });
    } else if (phase === 'skipped') {
      map.set(step.nodeId, {
        message: step.skipReason ? `Skipped: ${step.skipReason.replace(/_/g, ' ')}` : 'Skipped',
        severity: 'warning',
        runStatus: 'skipped',
      });
    } else if (phase === 'succeeded') {
      map.set(step.nodeId, { message: 'Step completed', severity: 'ok', runStatus: 'completed' });
    }
  }
  if (problem?.nodeId) map.set(problem.nodeId, { message: problem.message, severity: 'error' });
  return map;
}
