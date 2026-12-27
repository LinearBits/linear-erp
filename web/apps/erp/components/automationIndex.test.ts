import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { erpRequest, listEntities } from '@erp-platform/api/client';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import {
  APPROVED_RECORDS,
  approvedRecord,
  fetchApprovalChains,
  fetchRuleIndex,
  fetchRulePlaces,
  fetchWorkflowIndex,
  isOwnRule,
  recordDecisions,
  ruleState,
  type RuleIndexEntry,
} from './automationIndex';

vi.mock('@erp-platform/api/client', () => ({
  erpRequest: vi.fn(),
  listEntities: vi.fn(),
}));

beforeEach(() => {
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
});
afterEach(() => resetErpSessionForTests());

const rule = (entry: Partial<RuleIndexEntry>): RuleIndexEntry => ({
  key: 'sales.credit_check',
  title: 'Sales credit check',
  module: 'sales',
  description: '',
  source: 'platform',
  published: true,
  example: false,
  switch: undefined,
  unpublishedChanges: false,
  entities: [],
  when: '',
  ...entry,
});

describe('the rules of the workspace', () => {
  it('are read with whose version runs, the records they are for and where they stand', async () => {
    vi.mocked(erpRequest).mockResolvedValue({
      data: {
        entries: [
          {
            key: 'record.salesorder.create',
            title: 'Big orders',
            module: 'sales',
            source: 'company',
            published: true,
            hasUnpublishedChanges: true,
            tags: ['entity:SalesOrder', 'entity:SalesOrder:o1', 'pricing'],
            hook: { when: 'When a sales order is created' },
          },
          { title: 'Without a key' },
        ],
      },
    });
    expect(await fetchRuleIndex(undefined, 'SalesOrder')).toEqual([
      rule({
        key: 'record.salesorder.create',
        title: 'Big orders',
        source: 'company',
        unpublishedChanges: true,
        entities: ['SalesOrder'],
        when: 'When a sales order is created',
      }),
    ]);
    expect(vi.mocked(erpRequest).mock.calls[0]?.[1]).toMatchObject({
      query: { entityType: 'SalesOrder' },
    });
  });

  it('are read with their switch, and whether all there is of one is an example', async () => {
    vi.mocked(erpRequest).mockResolvedValue({
      data: {
        entries: [
          {
            key: 'pricing.resolve',
            source: 'platform_default',
            published: true,
            example: true,
            switch: { flag: 'pricing_rules', on: false, set: true },
          },
        ],
      },
    });
    expect((await fetchRuleIndex())[0]).toMatchObject({
      example: true,
      switch: { flag: 'pricing_rules', on: false, set: true },
    });
  });

  it('decide or not, and in whose version', () => {
    const own = rule({ key: 'record.salesorder.create', source: 'company', when: 'When …' });
    expect(isOwnRule(own)).toBe(true);
    expect(isOwnRule(rule({ key: 'sales.credit_check', when: 'When an order …' }))).toBe(false);
    expect(ruleState(own)).toEqual({ on: true, note: '' });
    expect(ruleState({ ...own, published: false })).toEqual({
      on: false,
      note: 'Not published, so it decides nothing',
    });
    expect(ruleState({ ...own, unpublishedChanges: true }).note).toBe(
      'Has changes that are not published',
    );
    expect(ruleState(rule({}))).toEqual({ on: true, note: 'Standard version' });
    expect(ruleState(rule({ source: 'tenant' }))).toEqual({
      on: true,
      note: 'The workspace’s version',
    });
    // The company's draft changes nothing: the standard version goes on deciding.
    expect(ruleState(rule({ source: 'company', published: false }))).toEqual({
      on: true,
      note: 'Standard version; yours is not published',
    });
    expect(ruleState(rule({ source: 'company' })).note).toBe('Your version');
  });

  it('decide nothing while all there is of one is an example', () => {
    const tips = { key: 'tips.guard_policy', example: true } as const;
    expect(ruleState(rule(tips))).toEqual({
      on: false,
      note: 'Comes as an example: a version of your own decides once you publish it',
    });
    expect(ruleState(rule({ ...tips, source: 'company', published: false }))).toEqual({
      on: false,
      note: 'Comes as an example; yours is not published',
    });
    expect(ruleState(rule({ ...tips, source: 'company' }))).toEqual({
      on: true,
      note: 'Your version',
    });
  });

  it('are off when the company switched them off, and only in the standard version when nobody did', () => {
    const own = { key: 'pricing.resolve', source: 'company' } as const;
    const off = { switch: { flag: 'pricing_rules', on: false, set: true } };
    expect(ruleState(rule({ ...own, ...off }))).toEqual({
      on: false,
      note: 'Your company switched it off',
    });
    const nobodySetIt = { switch: { flag: 'pricing_rules', on: false, set: false } };
    expect(ruleState(rule({ ...own, ...nobodySetIt })).on).toBe(true);
    expect(ruleState(rule({ key: own.key, ...nobodySetIt }))).toEqual({
      on: false,
      note: 'Only a version of your own is asked',
    });
    const on = { switch: { flag: 'pricing_rules', on: true, set: true } };
    expect(ruleState(rule({ key: own.key, ...on })).on).toBe(true);
  });

  it('can stand at the places the server names', async () => {
    vi.mocked(erpRequest).mockResolvedValue({
      data: {
        records: [
          {
            type: 'SalesOrder',
            title: 'Sales order',
            module: 'sales',
            moments: [
              {
                moment: 'create',
                key: 'record.salesorder.create',
                when: 'When a sales order is created',
              },
            ],
          },
        ],
        actions: [
          {
            function: 'openTill',
            key: 'action.openTill',
            title: 'Open till',
            when: 'Before “Open till”',
          },
        ],
      },
    });
    expect(await fetchRulePlaces()).toEqual({
      records: [
        {
          type: 'SalesOrder',
          title: 'Sales order',
          module: 'sales',
          moments: [{ key: 'record.salesorder.create', when: 'When a sales order is created' }],
        },
      ],
      actions: [
        {
          key: 'action.openTill',
          title: 'Open till',
          when: 'Before “Open till”',
          module: '',
          record: '',
        },
      ],
    });
  });
});

describe('the workflows of a record', () => {
  it('are asked for by type and record, and read as on or off', async () => {
    vi.mocked(erpRequest).mockResolvedValue({
      data: {
        documents: [
          {
            id: 'wf-1',
            name: 'Tell the kitchen',
            enabled: true,
            trigger: 'sales_order.created',
            triggerEntityType: 'SalesOrder',
            canChange: false,
            lastRun: { status: 'completed' },
          },
        ],
      },
    });
    expect(await fetchWorkflowIndex(undefined, 'SalesOrder', 'o1')).toEqual([
      {
        id: 'wf-1',
        name: 'Tell the kitchen',
        enabled: true,
        trigger: 'sales_order.created',
        entity: 'SalesOrder',
        canChange: false,
        lastRunStatus: 'completed',
      },
    ]);
    expect(vi.mocked(erpRequest).mock.lastCall?.[1]).toMatchObject({
      query: { kind: 'workflow', entityType: 'SalesOrder', entityId: 'o1' },
    });
  });
});

describe('approval chains', () => {
  it('cover every kind of record the server lets a chain approve', () => {
    const chains = readFileSync(
      resolve(__dirname, '../../../../backend/internal/platform/approvalchain/chain.go'),
      'utf8',
    );
    const named = Object.fromEntries(
      [...chains.matchAll(/^\s*(Record\w+)\s*=\s*"([^"]+)"/gm)].map(([, name, type]) => [
        name,
        type,
      ]),
    );
    const listed = /RecordTypes = \[\]string\{([^}]+)\}/.exec(chains)?.[1] ?? '';
    const types = listed.split(',').map((name) => named[name.trim()]);
    expect(types.length).toBeGreaterThan(10);
    expect(Object.values(APPROVED_RECORDS).flat().sort()).toEqual(types.sort());
    expect(approvedRecord('supplier_bill')).toBe('Invoice');
    expect(approvedRecord('workflow_run')).toBeUndefined();
  });

  it('are read with their range and steps, however the steps are stored', async () => {
    vi.mocked(listEntities).mockResolvedValue({
      items: [
        {
          id: 'c-1',
          name: 'Large orders',
          record_type: 'purchase_order',
          min_amount: '500.00',
          max_amount: null,
          is_active: true,
          stages: [{}, {}],
        },
        { id: 'c-2', record_type: 'purchase_order', is_active: false, stages: '[{}]' },
      ],
      total: 2,
    } as never);
    expect(await fetchApprovalChains(undefined, ['purchase_order'])).toEqual([
      {
        id: 'c-1',
        name: 'Large orders',
        recordType: 'purchase_order',
        from: 500,
        upTo: null,
        active: true,
        steps: 2,
      },
      {
        id: 'c-2',
        name: 'Approval chain',
        recordType: 'purchase_order',
        from: null,
        upTo: null,
        active: false,
        steps: 1,
      },
    ]);
  });
});

describe('the decisions a record stores', () => {
  const stored = {
    decisions: [{ key: 'tax.determine_rate', source: 'company', revision: 3, outcome: 'applied' }],
  };
  it('are read from its payload, as an object or as text', () => {
    const read = [
      { key: 'tax.determine_rate', source: 'company', revision: 3, outcome: 'applied' },
    ];
    expect(recordDecisions({ raw_payload: { logic_applied: stored } })).toEqual(read);
    expect(recordDecisions({ raw_payload: JSON.stringify({ logic_applied: stored }) })).toEqual(
      read,
    );
    expect(recordDecisions({ raw_payload: '{broken' })).toEqual([]);
    expect(recordDecisions(null)).toEqual([]);
  });
});
