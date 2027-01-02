import type { WorkflowEdge, WorkflowNode } from '../lib/types';

export interface CanvasLintIssue {
  readonly id: string;
  readonly nodeId?: string | undefined;
  readonly severity: 'error' | 'warn';
  readonly message: string;
}

/** Pure client-side structural linter for live feedback inside the workflow designer. */
export function lintCanvasGraph(
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
): readonly CanvasLintIssue[] {
  const issues: CanvasLintIssue[] = [];
  const steps = nodes.filter((node) => node.type !== 'note');
  const triggers = steps.filter((node) => node.type === 'trigger');

  if (steps.length > 0 && triggers.length === 0) {
    issues.push({
      id: 'no-trigger',
      severity: 'error',
      message: 'Add a Start step so the workflow knows when to run.',
    });
  }
  if (triggers.length > 1) {
    for (const trig of triggers.slice(1)) {
      issues.push({
        id: `extra-trigger:${trig.id}`,
        nodeId: trig.id,
        severity: 'error',
        message: `Extra Start step “${trig.data.title || trig.id}”. Only one trigger is allowed.`,
      });
    }
  }

  // BFS from triggers to detect unreachable steps.
  const reachable = new Set<string>(triggers.map((t) => t.id));
  const queue = [...reachable];
  while (queue.length > 0) {
    const id = queue.shift()!;
    for (const edge of edges) {
      if (edge.source === id && !reachable.has(edge.target)) {
        reachable.add(edge.target);
        queue.push(edge.target);
      }
    }
  }
  if (triggers.length > 0) {
    for (const step of steps) {
      if (!reachable.has(step.id)) {
        issues.push({
          id: `unreachable:${step.id}`,
          nodeId: step.id,
          severity: 'warn',
          message: `“${step.data.title || step.type}” is unreachable from Start.`,
        });
      }
    }
  }

  const seenTitles = new Map<string, string>();
  for (const step of steps) {
    const title = step.data.title.trim().toLowerCase();
    if (title) {
      const prior = seenTitles.get(title);
      if (prior) {
        issues.push({
          id: `dup-title:${step.id}`,
          nodeId: step.id,
          severity: 'warn',
          message: `Duplicate step name “${step.data.title.trim()}”.`,
        });
      } else {
        seenTitles.set(title, step.id);
      }
    }

    if (step.data.actionType === 'business_rule') {
      const ruleKey =
        typeof step.data.params?.['ruleKey'] === 'string' ? step.data.params['ruleKey'].trim() : '';
      if (!ruleKey) {
        issues.push({
          id: `missing-rule:${step.id}`,
          nodeId: step.id,
          severity: 'error',
          message: `“${step.data.title || 'Business rule'}” has no rule selected.`,
        });
      }
    }
    if (step.data.actionType === 'decision_table') {
      const tableId =
        typeof step.data.params?.['tableId'] === 'string' ? step.data.params['tableId'].trim() : '';
      if (!tableId) {
        issues.push({
          id: `missing-table:${step.id}`,
          nodeId: step.id,
          severity: 'error',
          message: `“${step.data.title || 'Decision table'}” has no decision table selected.`,
        });
      }
    }
  }

  return issues;
}
