import { describe, expect, it } from 'vitest';
import { createWorkflowNode } from '../lib/graph';
import { lintCanvasGraph } from './canvasLint';

describe('lintCanvasGraph', () => {
  it('flags missing trigger, unreachable steps, duplicate names, and unconfigured rules', () => {
    const start = createWorkflowNode('trigger', { x: 0, y: 0 }, { title: 'Start' });
    const rule = createWorkflowNode(
      'action',
      { x: 240, y: 0 },
      { title: 'Check', actionType: 'business_rule', params: {} },
    );
    const orphan = createWorkflowNode('action', { x: 480, y: 0 }, { title: 'Check' });

    expect(lintCanvasGraph([rule], []).some((i) => i.id === 'no-trigger')).toBe(true);

    const issues = lintCanvasGraph(
      [start, rule, orphan],
      [{ id: 'e1', source: start.id, target: rule.id, type: 'workflow' }],
    );
    expect(issues.some((i) => i.id === `missing-rule:${rule.id}`)).toBe(true);
    expect(issues.some((i) => i.id === `unreachable:${orphan.id}`)).toBe(true);
    expect(issues.some((i) => i.id === `dup-title:${orphan.id}`)).toBe(true);
  });

  it('returns no issues for a clean connected workflow', () => {
    const start = createWorkflowNode('trigger', { x: 0, y: 0 }, { title: 'Start' });
    const rule = createWorkflowNode(
      'action',
      { x: 240, y: 0 },
      {
        title: 'PO policy',
        actionType: 'business_rule',
        params: { ruleKey: 'purchasing.po_policy' },
      },
    );
    expect(
      lintCanvasGraph(
        [start, rule],
        [{ id: 'e1', source: start.id, target: rule.id, type: 'workflow' }],
      ),
    ).toEqual([]);
  });
});
