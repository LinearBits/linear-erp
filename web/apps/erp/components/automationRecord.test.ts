import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction, erpRequest } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import {
  fetchRecordRuns,
  fetchRuleRuns,
  ruleDecisions,
  startWorkflow,
  type RuleRun,
} from './automationRecord';

vi.mock('@erp-platform/api/client', () => ({
  erpRequest: vi.fn(),
  callErpFunction: vi.fn(),
}));

beforeEach(() => {
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
});
afterEach(() => resetErpSessionForTests());

const run = (entry: Partial<RuleRun>): RuleRun => ({
  id: 'd-1',
  key: 'record.salesorder.create',
  title: 'Big orders',
  when: 'When a sales order is created',
  status: 'completed',
  output: { allowed: true },
  error: '',
  at: '2026-12-20T10:00:00Z',
  ...entry,
});
const storing = (...decisions: readonly object[]) => ({
  raw_payload: { logic_applied: { decisions } },
});

describe('what rules decided about a record', () => {
  it('is none for a type no rule decides about, but a failure stays a failure', async () => {
    vi.mocked(erpRequest).mockRejectedValueOnce(new ErpApiError('unknown record type', 400));
    expect(await fetchRuleRuns('AuditLog', 'x')).toEqual([]);
    vi.mocked(erpRequest).mockRejectedValueOnce(new ErpApiError('no', 403));
    await expect(fetchRuleRuns('SalesOrder', 'o1')).rejects.toMatchObject({ status: 403 });
  });

  it('joins the runs the server keeps with what the record itself says', () => {
    const decisions = ruleDecisions(
      [
        run({}),
        run({ id: 'd-2', key: 'sales.credit_check', title: '', when: '', output: undefined }),
      ],
      storing(
        { key: 'sales.credit_check', source: 'company', revision: 4, outcome: 'manager_required' },
        { key: 'tax.determine_rate', source: 'tenant', revision: 0, outcome: 'applied' },
      ),
      'SalesOrder',
    );
    expect(decisions.map((d) => [d.title, d.label, d.version, d.at !== ''])).toEqual([
      ['Big orders', 'Allowed', '', true],
      // A built-in rule's run keeps no answer: the record does.
      ['Sales credit check', 'Needs a manager', 'your version 4', true],
      ['Tax determination policy', 'Applied', 'the workspace’s version', false],
    ]);
  });

  it('gives the record’s own answer to the latest run only', () => {
    const [latest, earlier] = ruleDecisions(
      [
        run({ id: 'd-2', key: 'sales.credit_check', when: '', output: undefined }),
        run({ id: 'd-1', key: 'sales.credit_check', when: '', output: undefined }),
      ],
      storing({ key: 'sales.credit_check', source: 'company', revision: 4, outcome: 'refused' }),
      'SalesOrder',
    );
    expect(latest?.label).toBe('Refused');
    // What it answered before is not kept, so nothing is claimed.
    expect([earlier?.label, earlier?.version]).toEqual(['Ran', '']);
  });

  it('reads a rule of the company’s own that found nothing against it as allowed', () => {
    const [decision] = ruleDecisions([run({ output: undefined })], null, 'SalesOrder');
    expect(decision?.label).toBe('Allowed');
  });
});

describe('the workflow runs of a record', () => {
  it('are read in words', async () => {
    vi.mocked(erpRequest).mockResolvedValueOnce({
      data: {
        executions: [
          {
            id: 'r-1',
            workflowName: 'Remind',
            status: 'waiting',
            startedAt: '2026-12-20T10:00:00Z',
          },
          { status: 'completed' },
        ],
      },
    });
    expect(await fetchRecordRuns('SalesOrder', 'o1')).toEqual({
      latest: [
        {
          id: 'r-1',
          name: 'Remind',
          label: 'Waiting',
          tone: 'warn',
          live: true,
          error: '',
          about: '',
          at: '2026-12-20T10:00:00Z',
        },
      ],
      total: 1,
    });
  });

  it('start for one record of the open company', async () => {
    vi.mocked(callErpFunction).mockResolvedValueOnce({ Queued: true });
    await startWorkflow('wf-1', 'SalesOrder', 'o1', 'c-1');
    expect(callErpFunction).toHaveBeenCalledWith('executeWorkflow', {
      tenant_id: 't-1',
      company_id: 'c-1',
      workflow_id: 'wf-1',
      entity_type: 'SalesOrder',
      entity_id: 'o1',
    });
  });

  it('say why one did not start, also when the server answered without an error', async () => {
    vi.mocked(callErpFunction).mockResolvedValueOnce({
      Queued: false,
      Errors: ['It is turned off'],
    });
    await expect(startWorkflow('wf-1', 'SalesOrder', 'o1', 'c-1')).rejects.toThrow(
      'It is turned off',
    );
    await expect(startWorkflow('wf-1', 'SalesOrder', 'o1', undefined)).rejects.toThrow(
      'Open a company workspace first.',
    );
  });
});
