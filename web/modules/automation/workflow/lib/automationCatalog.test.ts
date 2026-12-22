import { describe, expect, it } from 'vitest';
import { getAction, WORKFLOW_ACTIONS } from './actions';
import { actionInputs, matchAction } from './actionInputs';
import { parseAutomationCatalog } from './automationCatalog';
import { parseWorkflowDocument } from './workflowApi';

describe('dynamic automation catalog & actions', () => {
  it('exposes edge_function and record_action without breaking complete_task matching', () => {
    expect(getAction('edge_function')?.backendType).toBe('edge-function');
    expect(getAction('record_action')?.backendType).toBe('erp-record-action');
    expect(WORKFLOW_ACTIONS.find((a) => a.id === 'complete_task')).toBeDefined();

    // Existing complete_task nodes must keep decoding as complete_task.
    expect(
      matchAction('erp-record-action', { entityType: 'Task', action: 'complete' })?.id,
    ).toBe('complete_task');
    // Any other entity/verb decodes as record_action.
    expect(
      matchAction('erp-record-action', { entityType: 'PurchaseOrder', action: 'approve' })?.id,
    ).toBe('record_action');
    expect(matchAction('edge-function', { functionName: 'vip_score' })?.id).toBe('edge_function');
  });

  it('encodes edge_function and record_action inputs cleanly', () => {
    const fn = getAction('edge_function')!;
    expect(actionInputs(fn, { functionName: 'score_order', payload: '{"a":1}' })).toEqual([
      { name: 'functionName', value: 'score_order', type: 'string' },
      { name: 'payload', value: { a: 1 }, type: 'json' },
    ]);

    const act = getAction('record_action')!;
    expect(
      actionInputs(act, { entityType: 'Invoice', action: 'send', entityId: '{{entity.id}}' }),
    ).toEqual([
      { name: 'entityType', value: 'Invoice', type: 'string' },
      { name: 'action', value: 'send', type: 'string' },
      { name: 'entityId', value: '{{entity.id}}', type: 'string' },
    ]);
  });

  it('parses the unified AutomationCatalog payload safely', () => {
    const cat = parseAutomationCatalog({
      entities: [
        {
          type: 'PurchaseOrder',
          module: 'purchasing',
          moduleEnabled: true,
          readable: true,
          creatable: true,
          updatable: true,
          deletable: false,
        },
      ],
      actions: [
        {
          entityType: 'PurchaseOrder',
          action: 'approve',
          function: 'approvePurchaseOrder',
          reason: 'optional',
          module: 'purchasing',
          moduleEnabled: true,
        },
      ],
      triggers: [
        {
          type: 'erp',
          eventName: 'purchase_order.approved',
          label: 'Purchase order approved',
          category: 'erp',
          module: 'purchasing',
          moduleEnabled: true,
        },
      ],
      rules: [
        {
          key: 'sales.credit_check',
          title: 'Sales credit check',
          module: 'sales',
          moduleEnabled: true,
          published: true,
          outputSchema: { type: 'object', properties: { approved: { type: 'boolean' } } },
        },
      ],
      decisionTables: [
        {
          id: 'dt-1',
          logicKey: 'custom.shipping_tier',
          name: 'Shipping tier',
          published: true,
          isCustom: true,
          inputs: [{ field: 'amount', name: 'Amount' }],
          outputs: [{ field: 'tier', name: 'Tier' }],
        },
      ],
      edgeFunctions: [
        {
          id: 'ef-1',
          name: 'vip_score',
          description: 'Computes VIP tier',
          active: true,
          scriptSha256: 'deadbeef',
          updatedAt: '2026-12-22T00:00:00Z',
        },
      ],
      modules: { purchasing: true, edge_functions: true, hr: false },
      generatedAt: '2026-12-22T12:00:00Z',
    });

    expect(cat.entities[0]?.type).toBe('PurchaseOrder');
    expect(cat.actions[0]?.function).toBe('approvePurchaseOrder');
    expect(cat.triggers[0]?.eventName).toBe('purchase_order.approved');
    expect(cat.rules[0]?.outputProperties).toEqual(['approved']);
    expect(cat.decisionTables[0]?.outputs[0]?.field).toBe('tier');
    expect(cat.edgeFunctions[0]?.name).toBe('vip_score');
    expect(cat.modules['hr']).toBe(false);
  });

  it('parses workflow publication metadata', () => {
    const doc = parseWorkflowDocument({
      id: 'wf-1',
      name: 'Order router',
      enabled: true,
      updatedAt: '2026-12-22T12:00:00Z',
      draftStatus: 'draft',
      publishedRevisionId: 'rev-7',
      publishedRevisionNumber: 7,
      hasUnpublishedChanges: true,
      pendingRevisionId: '',
      nodes: [],
      edges: [],
    });
    expect(doc.draftStatus).toBe('draft');
    expect(doc.publishedRevisionId).toBe('rev-7');
    expect(doc.publishedRevisionNumber).toBe(7);
    expect(doc.hasUnpublishedChanges).toBe(true);
  });
});
