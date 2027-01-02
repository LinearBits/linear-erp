import { describe, expect, it } from 'vitest';
import { parsePortableWorkflows, slugFilename, workflowToPortable } from './workflowPortable';
import type { WorkflowDocument } from './workflowApi';

const DOC: WorkflowDocument = {
  id: 'wf-1',
  name: 'PO Approval Flow',
  enabled: false,
  updatedAt: '2027-01-01T00:00:00Z',
  draftStatus: 'draft',
  publishedRevisionId: '',
  publishedRevisionNumber: 0,
  hasUnpublishedChanges: false,
  pendingRevisionId: '',
  canChange: true,
  tags: ['entity:PurchaseOrder'],
  nodes: [{ id: 'n1', type: 'manual', name: 'Start', position: { x: 0, y: 0 }, inputs: [] }],
  edges: [],
  issues: [],
};

describe('workflowPortable', () => {
  it('round-trips single and wrapped workflow JSON exports', () => {
    const exported = workflowToPortable(DOC);
    const single = parsePortableWorkflows(JSON.stringify(exported));
    expect(single.error).toBeNull();
    expect(single.items[0]?.name).toBe('PO Approval Flow');
    expect(single.items[0]?.nodes).toHaveLength(1);

    const batch = parsePortableWorkflows(
      JSON.stringify({ workflows: [exported, { ...exported, name: 'Second' }] }),
    );
    expect(batch.error).toBeNull();
    expect(batch.items).toHaveLength(2);
    expect(slugFilename(DOC.name)).toBe('po-approval-flow.json');
  });

  it('rejects malformed or incomplete JSON', () => {
    expect(parsePortableWorkflows('{bad').error).toMatch(/valid JSON/);
    expect(parsePortableWorkflows('{"nodes":[]}').error).toMatch(/name/);
    expect(parsePortableWorkflows('{"name":"Test"}').error).toMatch(/nodes/);
  });
});
