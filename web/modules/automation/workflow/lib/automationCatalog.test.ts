import { describe, expect, it, vi } from 'vitest';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { getAction, WORKFLOW_ACTIONS } from './actions';
import { actionInputs, matchAction } from './actionInputs';
import { isKeptType, parseAutomationCatalog, refreshWorkflows } from './automationCatalog';
import { parseWorkflowDocument, WORKFLOWS_KEY } from './workflowApi';

vi.mock('@erp-platform/api/useErpResource', { spy: true });

describe('dynamic automation catalog & actions', () => {
  it('exposes edge_function and record_action without breaking complete_task matching', () => {
    expect(getAction('edge_function')?.backendType).toBe('edge-function');
    expect(getAction('record_action')?.backendType).toBe('erp-record-action');
    expect(WORKFLOW_ACTIONS.find((a) => a.id === 'complete_task')).toBeDefined();

    // Existing complete_task nodes must keep decoding as complete_task.
    expect(matchAction('erp-record-action', { entityType: 'Task', action: 'complete' })?.id).toBe(
      'complete_task',
    );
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
        { type: 'Invitation', module: 'invitations', readable: false, announced: true },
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
          tags: ['credit', 'entity:SalesOrder', 'entity:Customer:c-1'],
          outputSchema: {
            type: 'object',
            properties: {
              approved: { type: 'boolean' },
              outcome: { type: 'string', enum: ['allow', 'refuse'] },
              approver_role: { type: 'string' },
            },
          },
        },
        {
          key: 'record.salesorder.create',
          title: 'Large orders',
          module: 'sales',
          hook: { when: 'When a sales order is created', entity: 'SalesOrder', moment: 'create' },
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
    expect(isKeptType(cat.entities, 'invitation')).toBe(true);
    expect(isKeptType(cat.entities, 'PurchaseOrder')).toBe(false);
    expect(isKeptType(undefined, 'Invitation')).toBe(false);
    expect(cat.actions[0]?.function).toBe('approvePurchaseOrder');
    expect(cat.triggers[0]?.eventName).toBe('purchase_order.approved');
    expect(cat.rules[0]?.answers).toEqual([
      { name: 'approved', label: 'Approved', kind: 'yes_no' },
      { name: 'outcome', label: 'Outcome', kind: 'text', options: ['allow', 'refuse'] },
      { name: 'approver_role', label: 'Approver role', kind: 'text' },
    ]);
    expect(cat.rules[0]?.entities).toEqual(['SalesOrder', 'Customer']);
    expect(cat.rules[0]?.hook).toBeUndefined();
    expect(cat.rules[1]?.hook).toEqual({
      when: 'When a sales order is created',
      entity: 'SalesOrder',
      moment: 'create',
      function: '',
    });
    expect(cat.decisionTables[0]?.outputs[0]?.field).toBe('tier');
    expect(cat.edgeFunctions[0]?.name).toBe('vip_score');
    expect(cat.modules['hr']).toBe(false);
  });

  it('reads what is turned off and what may be done, and takes nothing for allowed that is not said', () => {
    const catalog = parseAutomationCatalog({
      entities: [
        { type: 'Lead' },
        { type: 'Invoice', moduleEnabled: false, readable: false },
        { type: 'Task', creatable: true, updatable: true, deletable: true },
      ],
      actions: [
        { entityType: 'Invoice', action: 'void', reason: 'required', moduleEnabled: false },
        { entityType: 'Lead', action: 'convert' },
        { entityType: 'Lead' },
      ],
      triggers: [{ eventName: 'lead.won' }, { type: 'pos', moduleEnabled: false }],
      rules: [
        { key: 'custom.a', moduleEnabled: false },
        { key: 'custom.b', published: true, hasUnpublishedChanges: true },
      ],
      decisionTables: [
        { id: 't-1', logicKey: 'custom.bands', published: true, version: 3 },
        { id: 't-2', name: 'Prices', isCustom: true, version: '3' },
        { id: 't-3' },
      ],
      edgeFunctions: [{ name: 'vip_score', active: true }, { name: 'old_score' }],
    });
    const { entities, actions, triggers, rules, decisionTables, edgeFunctions } = catalog;
    const nothing = { creatable: false, updatable: false, deletable: false };
    expect(entities).toEqual([
      { type: 'Lead', module: '', moduleEnabled: true, readable: true, ...nothing },
      { type: 'Invoice', module: '', moduleEnabled: false, readable: false, ...nothing },
      {
        type: 'Task',
        module: '',
        moduleEnabled: true,
        readable: true,
        creatable: true,
        updatable: true,
        deletable: true,
      },
    ]);
    expect(actions.map((each) => [each.action, each.moduleEnabled])).toEqual([
      ['void', false],
      ['convert', true],
    ]);
    expect(triggers.map((each) => [each.label, each.moduleEnabled])).toEqual([
      ['lead.won', true],
      ['pos', false],
    ]);
    expect(
      rules.map((each) => [each.moduleEnabled, each.published, each.hasUnpublishedChanges]),
    ).toEqual([
      [false, false, false],
      [true, true, true],
    ]);
    expect(
      decisionTables.map((each) => [each.name, each.published, each.isCustom, each.version]),
    ).toEqual([
      ['custom.bands', true, true, 3],
      ['Prices', false, true, null],
      ['t-3', false, false, null],
    ]);
    expect(edgeFunctions.map((each) => each.active)).toEqual([true, false]);
  });

  it('reads the workflows again when one of them or an app changed elsewhere, not for a rule', () => {
    refreshWorkflows({ kind: 'logic' });
    expect(vi.mocked(invalidateErpResources)).not.toHaveBeenCalled();
    refreshWorkflows({ kind: 'workflow' });
    refreshWorkflows({ kind: 'module' });
    expect(vi.mocked(invalidateErpResources).mock.calls).toEqual([
      [WORKFLOWS_KEY],
      [WORKFLOWS_KEY],
    ]);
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
