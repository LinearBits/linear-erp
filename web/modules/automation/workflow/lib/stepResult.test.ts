import { describe, expect, it } from 'vitest';
import type { AutomationCatalog } from './automationCatalog';
import type { ConditionList } from './conditions';
import type { RunStep } from './runTimeline';
import type { RunStepRecord } from './runs';
import { stepResult } from './stepResult';
import type { WorkflowNodeData, WorkflowNodeKind } from './types';

type Known = Pick<AutomationCatalog, 'rules' | 'decisionTables'>;

const KNOWN: Known = {
  rules: [
    {
      key: 'custom.tier',
      title: 'Customer tier',
      description: '',
      module: 'sales',
      moduleEnabled: true,
      kind: 'logic',
      representation: 'table',
      source: 'company',
      published: true,
      hasUnpublishedChanges: false,
      asks: [],
      answers: [{ name: 'tier', label: 'Customer tier' }],
      entities: [],
    },
  ],
  decisionTables: [
    {
      id: 'dt-1',
      logicKey: 'custom.discount',
      name: 'Discounts',
      description: '',
      draftStatus: 'published',
      published: true,
      hasUnpublishedChanges: false,
      isCustom: true,
      publishedRevisionId: 'r1',
      version: 1,
      inputs: [],
      outputs: [{ field: 'percent', name: 'Discount in percent' }],
      updatedAt: '',
    },
  ],
};

const ran = (
  kind: WorkflowNodeKind,
  data: Partial<WorkflowNodeData>,
  outputs: Record<string, unknown> | null,
  extra: Partial<RunStepRecord> = {},
): RunStep => ({
  key: 'n1',
  nodeId: 'n1',
  title: 'Step',
  kind,
  data: { title: 'Step', ...data },
  reported: true,
  durationMs: null,
  record: {
    nodeId: 'n1',
    status: 'completed',
    error: '',
    errorCode: '',
    errorParams: {},
    skipReason: '',
    attempt: 1,
    inputs: null,
    outputs,
    startedAt: '',
    endedAt: '',
    durationMs: null,
    itemCount: 0,
    warnings: [],
    reusedFrom: '',
    ...extra,
  },
});
const action = (
  actionType: string,
  params: Record<string, unknown>,
  outputs: Record<string, unknown> | null,
  extra: Partial<RunStepRecord> = {},
) => ran('action', { actionType, params }, outputs, extra);
const result = (step: RunStep) => stepResult(step, KNOWN);

describe('stepResult', () => {
  it('says which way a condition went, and what it asked', () => {
    const conditions: ConditionList = {
      source: '',
      match: 'all',
      lines: [{ field: 'total', compare: 'gt', value: { from: 'fixed', value: 500 } }],
    };
    expect(result(ran('condition', { conditions }, { result: true, true: {} }))).toEqual({
      label: 'Yes',
      tone: 'good',
      detail: 'Total is more than 500',
    });
    expect(result(ran('condition', { expression: 'x > 1' }, { result: false }))).toMatchObject({
      label: 'No',
      detail: 'x > 1',
    });
  });

  it('names the way a branch took and the value it went by', () => {
    const branch = {
      selector: '{{entity.status}}',
      cases: [
        { id: 'case_1', label: 'Paid', match: 'paid' },
        { id: 'case_2', label: 'Late', match: 'overdue' },
      ],
    };
    const inputs = { selector: 'overdue' };
    expect(result(ran('branch', branch, { case_2: 'overdue' }, { inputs }))).toMatchObject({
      label: 'Late',
      detail: 'By status: Overdue',
    });
    expect(result(ran('branch', branch, { default: 'draft' }))?.detail).toBe('By status');
  });

  it('says what a rule and a table answered, by the names of their answers', () => {
    expect(
      result(action('business_rule', { ruleKey: 'custom.tier' }, { output: { tier: 'gold' } })),
    ).toMatchObject({ label: 'Decided', detail: 'Customer tier: Gold' });
    expect(
      result(action('decision_table', { tableId: 'dt-1' }, { output: { percent: 5, note: '' } })),
    ).toMatchObject({ label: 'Decided', detail: 'Discount in percent: 5' });
    expect(result(action('decision_table', { tableId: 'dt-1' }, { output: {} }))?.label).toBe(
      'No row fits',
    );
  });

  it('reads the verdict of a rule that stops or allows', () => {
    const stopped = result(
      action(
        'business_rule',
        { ruleKey: 'finance.payment' },
        { output: { allowed: false, message: 'Too much' } },
      ),
    );
    expect(stopped).toMatchObject({ label: 'Refused', tone: 'bad', detail: 'Too much' });
  });

  it('says who decided an approval and why', () => {
    expect(
      result(
        action(
          'request_approval',
          {},
          {
            decision: 'rejected',
            reason: 'Over budget',
            decidedBy: 'user-7',
          },
        ),
      ),
    ).toMatchObject({ label: 'Rejected', tone: 'bad', detail: '“Over budget”', person: 'user-7' });
    expect(result(action('request_approval', {}, { decision: 'approved' }))).toMatchObject({
      label: 'Approved',
      tone: 'good',
    });
  });

  it('says whom a waiting step waits for and that they decide in the inbox', () => {
    const waiting = { status: 'waiting' };
    expect(
      result(
        action(
          'request_approval',
          {},
          { waitingFor: 'approval', approverType: 'role', approver: 'manager' },
          waiting,
        ),
      ),
    ).toMatchObject({
      label: 'Waits for a decision',
      detail: 'Somebody with the role Manager decides.',
      inbox: true,
    });
    expect(
      result(
        action(
          'request_approval',
          {},
          { waitingFor: 'approval', approverType: 'user', approver: 'user-7' },
          waiting,
        ),
      ),
    ).toMatchObject({ person: 'user-7', inbox: true, detail: '' });
    expect(
      result(ran('delay', {}, { waitingFor: 'time', resumeAt: '2026-12-27T10:00:00Z' }, waiting))
        ?.label,
    ).toMatch(/^Waits until .*2026/);
  });

  it('links to the record a step made', () => {
    expect(
      result(
        action(
          'create_record',
          { entityType: 'Invoice' },
          {
            record: { id: 'inv-9', invoice_number: 'INV-9' },
          },
        ),
      ),
    ).toMatchObject({ label: 'Created', about: { type: 'Invoice', id: 'inv-9', name: 'INV-9' } });
  });

  it('names what a step deleted, and links to nothing it cannot name', () => {
    const one = { entityType: 'Invoice' };
    expect(result(action('delete_record', one, { deleted: true }))?.label).toBe(
      'Deleted an invoice',
    );
    expect(result(action('delete_record', one, { deleted: false }))).toBeNull();
    expect(result(action('create_record', one, { record: {} }))).toBeNull();
    expect(result(action('create_record', {}, { record: { id: 'a-1' } }))).toBeNull();
  });

  it('counts what a search found and who was told', () => {
    const find = { entityType: 'Invoice' };
    expect(result(action('find_record', find, { items: [], total: 0 }))?.label).toBe(
      'Found no invoices',
    );
    expect(result(action('find_record', find, { items: [{}], total: 1 }))?.label).toBe(
      'Found 1 invoice',
    );
    expect(result(action('notify', {}, { recipients: 3 }))?.label).toBe('Told 3 people');
    expect(result(action('http_request', {}, { ok: false, status: 503 }))).toMatchObject({
      label: 'Answered with an error (503)',
      tone: 'warn',
    });
  });

  it('says nothing for a step that has not run, or that has nothing to say', () => {
    expect(result({ ...ran('condition', {}, null), record: null })).toBeNull();
    expect(result(action('business_rule', {}, { output: {} }, { status: 'error' }))).toBeNull();
    expect(result(ran('output', {}, { result: 1 }))).toBeNull();
    expect(result(ran('condition', {}, null))).toBeNull();
  });
});
