// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';

const erp = vi.hoisted(() => ({ callErpFunction: vi.fn(), erpRequest: vi.fn() }));
vi.mock('@erp-platform/api/client', () => erp);

import {
  decideRuleChange,
  fetchApprovalGate,
  listPendingRuleChanges,
  setApprovalGate,
} from './logicStudioApproval';
import {
  deleteRuleDraft,
  fetchRuleBundle,
  fetchRuleGuide,
  fetchTableRule,
  unpublishRule,
} from './ruleGuide';
import { matchedRows, parseRuleAnswer, tryRule } from './ruleTrials';

const ROOT = '/api/v1/workflow/tenants/t1';
const lastCall = () => erp.erpRequest.mock.calls.at(-1) as [string, Record<string, unknown>];

beforeEach(() => {
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'me');
  erp.erpRequest.mockReset();
});

describe('a rule for its editor', () => {
  it('reads a rule nobody made yet as none, and passes any other failure on', async () => {
    erp.erpRequest.mockRejectedValueOnce(new ErpApiError('not found', 404));
    await expect(fetchRuleBundle('record.customer.create')).resolves.toBeNull();
    erp.erpRequest.mockRejectedValueOnce(new ErpApiError('down', 503));
    await expect(fetchRuleBundle('record.customer.create')).rejects.toThrow('down');
  });

  it('knows which record a rule is about from its guide', async () => {
    erp.erpRequest.mockResolvedValue({
      data: {
        reads: [
          {
            name: '',
            label: 'Sales order',
            record: 'SalesOrder',
            fields: [{ name: 'total', label: 'Total', kind: 'number' }],
          },
          { name: 'user', label: 'Who makes the change', fields: [{ name: 'role', kind: 'text' }] },
        ],
        answers: [{ name: 'allowed', label: 'Allowed', kind: 'yes_no' }],
      },
    });
    const words = await fetchRuleGuide('record.salesorder.create');
    expect(lastCall()[0]).toBe(`${ROOT}/logic/record.salesorder.create/guide`);
    expect(words.about).toBe('SalesOrder');
    expect(words.reads[0]?.record).toBe('SalesOrder');
    expect(words.readByPath.get('user.role')?.kind).toBe('role');
  });

  it('finds the rule of a table, turns a rule off, and deletes one', async () => {
    erp.erpRequest.mockResolvedValue({ data: { id: 't9', logicKey: 'sales.credit_check' } });
    await expect(fetchTableRule('t9')).resolves.toBe('sales.credit_check');
    await unpublishRule('record.salesorder.create');
    expect(lastCall()).toEqual([
      `${ROOT}/logic/record.salesorder.create/unpublish`,
      { method: 'POST', body: {} },
    ]);
    await deleteRuleDraft('record.salesorder.create');
    expect(lastCall()).toEqual([
      `${ROOT}/logic/record.salesorder.create/reset`,
      { method: 'POST', body: {} },
    ]);
  });
});

describe('trying a rule', () => {
  it('sends the rule as it stands and reads what it would have said', async () => {
    erp.erpRequest.mockResolvedValue({
      data: {
        answered: true,
        allowed: false,
        message: 'Too much',
        roles: ['store manager'],
        facts: { total: 5 },
        output: {},
        trace: [{ nodeId: 'table', name: 'Limit', type: 'decisionTableNode', matchedRules: ['a'] }],
      },
    });
    const trial = await tryRule('record.salesorder.update', {
      recordId: 'so1',
      changes: { total: 5 },
      content: { nodes: [] },
    });
    expect(lastCall()[1]).toMatchObject({
      method: 'POST',
      read: true,
      body: { recordId: 'so1', changes: { total: 5 }, content: { nodes: [] } },
    });
    expect(trial).toMatchObject({ allowed: false, message: 'Too much', roles: ['store manager'] });
    expect([...matchedRows(trial.trace)]).toEqual(['a']);
  });

  it('reads the answer of one table and of a whole rule alike', () => {
    const steps = [{ nodeId: 't', name: 'T', type: 'decisionTableNode', matchedRules: ['r'] }];
    const table = parseRuleAnswer({ result: { fee: 2 }, trace: steps });
    const whole = parseRuleAnswer({ output: { fee: 2 }, trace: { decision_path: steps } });
    expect(table).toMatchObject({ result: { fee: 2 }, steps: [], error: '' });
    expect(table.trace[0]).toMatchObject({ nodeId: 't', matchedRules: ['r'] });
    expect(whole).toEqual(table);
    expect(parseRuleAnswer({ error: 'broken' }).error).toBe('broken');
  });
});

describe('changes that wait for approval', () => {
  it('reads them with the rule each one changes', async () => {
    erp.erpRequest.mockResolvedValue({
      data: {
        revisions: [
          {
            id: 'r1',
            resourceId: 'sales.credit_check',
            revisionNumber: 4,
            changeSummary: 'Lower limit',
            submittedById: 'u1',
            submittedByName: 'Mona Adel',
            submittedAt: '2026-12-01T10:00:00Z',
            content: { tables: [] },
          },
          { id: '', resourceId: 'x' },
        ],
      },
    });
    await expect(listPendingRuleChanges()).resolves.toEqual([
      {
        id: 'r1',
        ruleKey: 'sales.credit_check',
        number: 4,
        summary: 'Lower limit',
        submittedById: 'u1',
        submittedByName: 'Mona Adel',
        submittedAt: '2026-12-01T10:00:00Z',
        content: { tables: [] },
      },
    ]);
  });

  it('sends a reason with a refusal and none with an approval', async () => {
    erp.erpRequest.mockResolvedValue({ data: {} });
    await decideRuleChange({ id: 'r1', ruleKey: 'sales.credit_check' }, 'reject', ' Too low ');
    expect(lastCall()).toEqual([
      `${ROOT}/logic/sales.credit_check/revisions/r1/reject`,
      { method: 'POST', body: { reason: 'Too low' } },
    ]);
    await decideRuleChange({ id: 'r1', ruleKey: 'sales.credit_check' }, 'approve');
    expect(lastCall()[1]).toEqual({ method: 'POST', body: {} });
  });

  it('reads and sets whether a second person has to approve', async () => {
    erp.erpRequest.mockResolvedValue({ data: { enabled: true, canChange: false } });
    await expect(fetchApprovalGate()).resolves.toEqual({ enabled: true, canChange: false });
    await setApprovalGate(false);
    expect(lastCall()).toEqual([
      `${ROOT}/logic/approval-gate`,
      { method: 'PUT', body: { enabled: false } },
    ]);
  });
});
