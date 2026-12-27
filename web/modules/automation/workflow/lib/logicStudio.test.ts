// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';

const erp = vi.hoisted(() => ({ callErpFunction: vi.fn(), erpRequest: vi.fn() }));
vi.mock('@erp-platform/api/client', () => erp);

import {
  parseCompanyDecisionTables,
  parseDecisionTables,
  parseLogicExecutions,
  parseLogicRevisions,
  parseValidationReport,
  publishRule,
  restoreRuleSteps,
  saveDecisionTable,
  saveRuleSteps,
  setRuleSwitch,
} from './logicStudio';

describe('parseDecisionTables', () => {
  it('reads rows, each with where its draft stands against the published copy', () => {
    const content = { inputs: ['amount'] };
    expect(
      parseDecisionTables([
        {
          id: 't1',
          name: 'Tiers',
          content,
          draftStatus: 'published',
          publishedRevisionId: 'r1',
          version: 7,
        },
        { id: 't2', name: 'Bands', draftStatus: 'draft', publishedRevisionId: 'r1' },
        { id: 't3', draftStatus: 'draft' },
        // A copy that says published with no revision behind it is not live.
        { id: 't4', draftStatus: 'published', is_active: true },
        'junk',
      ]),
    ).toEqual([
      { id: 't1', name: 'Tiers', content, state: 'published', version: 7 },
      { id: 't2', name: 'Bands', content: undefined, state: 'changed', version: null },
      { id: 't3', name: '', content: undefined, state: 'draft', version: null },
      { id: 't4', name: '', content: undefined, state: 'draft', version: null },
    ]);
  });

  it('reads the list the endpoint answers, in its envelope', () => {
    const content = { nodes: [], edges: [] };
    expect(
      parseDecisionTables({
        decisionTables: [{ id: 't1', logicKey: 'pricing.resolve', name: 'Tiers', content }],
      }),
    ).toEqual([{ id: 't1', name: 'Tiers', content, state: 'draft', version: null }]);
    expect(parseDecisionTables({ decisionTables: null })).toEqual([]);
  });

  it('reads anything but a list as empty', () => {
    expect(parseDecisionTables({ tables: [] })).toEqual([]);
    expect(parseDecisionTables(null)).toEqual([]);
  });
});

describe('saveDecisionTable', () => {
  it('updates on the version it was based on and creates without one', async () => {
    resetErpSessionForTests();
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user');
    erp.erpRequest.mockReset();
    erp.erpRequest.mockResolvedValueOnce({ data: { id: 'dt_1', version: 5 } });
    await expect(
      saveDecisionTable('pricing.resolve', 'dt_1', 'Tiers', { n: 1 }, 4),
    ).resolves.toEqual({ id: 'dt_1', version: 5 });
    expect(erp.erpRequest).toHaveBeenLastCalledWith(
      '/api/v1/workflow/tenants/t1/decision-tables/dt_1',
      { method: 'PUT', body: { name: 'Tiers', content: { n: 1 }, version: 4 } },
    );

    erp.erpRequest.mockResolvedValueOnce({ data: { id: 'dt_2', version: 1 } });
    await expect(saveDecisionTable('pricing.resolve', '', 'New', { n: 2 })).resolves.toEqual({
      id: 'dt_2',
      version: 1,
    });
    expect(erp.erpRequest).toHaveBeenLastCalledWith(
      '/api/v1/workflow/tenants/t1/logic/pricing.resolve/decision-tables',
      { method: 'POST', body: { name: 'New', content: { n: 2 } } },
    );
    resetErpSessionForTests();
  });
});

describe('parseLogicRevisions', () => {
  it('reads a bare list with its fallbacks', () => {
    expect(
      parseLogicRevisions([
        {
          id: 'abcdef1234',
          version: 3,
          status: 'published',
          change_summary: 'Raised the cap',
          created_at: '2026-11-30T10:00:00Z',
        },
        { id: '0123456789ab', summary: 'Draft' },
        { id: 'x', version: 0 },
      ]),
    ).toEqual([
      {
        id: 'abcdef1234',
        version: '3',
        status: 'published',
        summary: 'Raised the cap',
        createdAt: '2026-11-30T10:00:00Z',
      },
      {
        id: '0123456789ab',
        version: '01234567',
        status: 'revision',
        summary: 'Draft',
        createdAt: '',
      },
      {
        id: 'x',
        version: '0',
        status: 'revision',
        summary: '',
        createdAt: '',
      },
    ]);
  });

  it('reads the revision number, summary and time the API sends', () => {
    expect(
      parseLogicRevisions({
        revisions: [
          {
            id: 'abcdef1234',
            revisionNumber: 4,
            status: 'published',
            changeSummary: 'Raised the cap',
            createdAt: '2026-11-30T10:00:00Z',
          },
        ],
      }),
    ).toEqual([
      {
        id: 'abcdef1234',
        version: '4',
        status: 'published',
        summary: 'Raised the cap',
        createdAt: '2026-11-30T10:00:00Z',
      },
    ]);
  });

  it('reads a `revisions` envelope', () => {
    expect(parseLogicRevisions({ revisions: [{ id: 'r1', version: '2' }] })).toHaveLength(1);
    expect(parseLogicRevisions({})).toEqual([]);
  });
});

describe('parseLogicExecutions', () => {
  it('says who had the rule asked, or which workflow', () => {
    const askers = parseLogicExecutions({
      executions: [
        { id: 'e1', askedBy: { userId: 'u1', name: 'Ada Byron' } },
        {
          id: 'e2',
          askedBy: { name: 'Ada', workflowId: 'w1', workflowName: 'Big orders', runId: 'run1' },
        },
        { id: 'e3', askedBy: { userId: 'u9' } },
        { id: 'e4' },
      ],
    }).map((run) => run.askedBy);
    expect(askers).toEqual([
      { name: 'Ada Byron', workflowId: '', workflowName: '', runId: '' },
      { name: 'Ada', workflowId: 'w1', workflowName: 'Big orders', runId: 'run1' },
      null,
      null,
    ]);
  });
});

describe('setRuleSwitch', () => {
  it('sends the setting that holds the rule’s switch', async () => {
    erp.callErpFunction.mockResolvedValue({});
    await setRuleSwitch('pricing_rules', false);
    await setRuleSwitch('loyalty_rules', true);
    expect(erp.callErpFunction.mock.calls).toEqual([
      ['setWorkflowRuleSwitches', { pricing_rules: false }],
      ['setWorkflowRuleSwitches', { loyalty_rules: true }],
    ]);
  });
});

describe('the steps of a rule', () => {
  it('are sent with the version they were changed from, and so is the way back', async () => {
    resetErpSessionForTests();
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user');
    erp.erpRequest.mockReset().mockResolvedValue({ data: {} });
    const graph = { nodes: [], edges: [] };
    await saveRuleSteps('pricing.resolve', graph, 'v1');
    await restoreRuleSteps('pricing.resolve', ['pricing-resolve-variant'], 'v2');
    expect(
      erp.erpRequest.mock.calls.map(([path, { method, body }]) => [method, path, body]),
    ).toEqual([
      ['PUT', '/api/v1/workflow/tenants/t1/logic/pricing.resolve/graph', { graph, version: 'v1' }],
      [
        'POST',
        '/api/v1/workflow/tenants/t1/logic/pricing.resolve/steps/reset',
        { leaveOut: ['pricing-resolve-variant'], version: 'v2' },
      ],
    ]);
    resetErpSessionForTests();
    erp.erpRequest.mockReset();
  });
});

describe('publishRule', () => {
  // With the approval gate on, the revision waits for a reviewer: it is not live yet.
  it('tells a revision left for approval from one that went live', async () => {
    resetErpSessionForTests();
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user');
    erp.erpRequest.mockResolvedValueOnce({
      data: { bundle: {}, revision: { id: 'r2', status: 'pending_approval' } },
    });
    expect(await publishRule('pricing.resolve')).toBe('pending');
    erp.erpRequest.mockResolvedValueOnce({
      data: { bundle: {}, revision: { id: 'r3', status: 'published' } },
    });
    expect(await publishRule('pricing.resolve')).toBe('published');
    expect(erp.erpRequest.mock.calls[0]).toEqual([
      '/api/v1/workflow/tenants/t1/logic/pricing.resolve/publish',
      expect.objectContaining({ method: 'POST' }),
    ]);
    resetErpSessionForTests();
  });
});

describe('parseCompanyDecisionTables & parseValidationReport', () => {
  it('parses company decision table summaries with columns and publication flags', () => {
    const out = parseCompanyDecisionTables({
      decisionTables: [
        {
          id: 'dt-1',
          logicKey: 'custom.shipping_tier',
          name: 'Shipping tier',
          published: true,
          hasUnpublishedChanges: false,
          isCustom: true,
          inputs: [{ field: 'weight_kg', name: 'Weight' }],
          outputs: [{ field: 'carrier', name: 'Carrier' }],
        },
        { id: '', logicKey: 'ignored' },
      ],
    });
    expect(out).toHaveLength(1);
    expect(out[0]).toMatchObject({
      id: 'dt-1',
      logicKey: 'custom.shipping_tier',
      isCustom: true,
      published: true,
      inputs: [{ field: 'weight_kg', name: 'Weight' }],
      outputs: [{ field: 'carrier', name: 'Carrier' }],
    });
  });

  it('parses structured validation checks and row-level lint issues', () => {
    const report = parseValidationReport({
      valid: false,
      checks: [
        {
          id: 'table_lint',
          label: 'Decision table lint',
          status: 'fail',
          detail: 'collect policy',
          issues: [
            {
              code: 'unreachable_row',
              severity: 'warning',
              table: 'Rules',
              row: 2,
              message: 'Row 2 is unreachable',
            },
          ],
        },
      ],
    });
    expect(report.valid).toBe(false);
    expect(report.issues).toEqual([
      {
        code: 'unreachable_row',
        severity: 'warning',
        table: 'Rules',
        row: 2,
        message: 'Row 2 is unreachable',
      },
    ]);
    expect(parseValidationReport(true)).toEqual({ valid: true, checks: [], issues: [] });
  });
});
