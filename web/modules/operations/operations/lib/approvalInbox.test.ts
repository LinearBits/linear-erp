import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  approverLabel,
  dueText,
  readChainProgress,
  recordPath,
  requestLabel,
} from './approvalChain';
import {
  inboxEmptyReason,
  inboxSummary,
  isOverdue,
  kindCounts,
  kindMix,
  newestFirst,
  toRequests,
} from './approvalInbox';
import {
  applyRememberedMapping,
  encodeMapping,
  forgetRememberedMapping,
  loadRememberedMapping,
  saveRememberedMapping,
} from './mappingMemory';
import type { ImportField } from './importCatalog';

const now = new Date('2026-11-28T12:00:00Z');

const chain = {
  id: 'c1',
  name: 'Big purchases',
  stages: [
    { name: 'Manager', approver: { type: 'role', role: 'manager' }, required_approvals: 1 },
    {
      name: 'Finance',
      approver: { type: 'role', role: 'accountant' },
      required_approvals: 2,
      sla_hours: 24,
    },
    { name: 'Owner', approver: { type: 'user', user_id: 'u9' }, required_approvals: 1 },
  ],
  stage_due_at: '2026-11-28T10:00:00Z',
};

describe('approval chain progress', () => {
  it('marks done, current and waiting stages with approvals so far', () => {
    const p = readChainProgress(
      {
        status: 'pending',
        current_level: 2,
        chain: JSON.stringify(chain),
        approvals: [
          { decision: 'approved', stage: 1, approver_user_id: 'a', decided_at: '2026-11-27' },
          { decision: 'approved', stage: 2, approver_user_id: 'b', decided_at: '2026-11-28' },
        ],
      },
      now,
    );
    expect(p.byChain).toBe(true);
    expect(p.chainName).toBe('Big purchases');
    expect(p.stages.map((s) => s.state)).toEqual(['done', 'current', 'waiting']);
    expect(p.current).toBe(1);
    expect(p.stages[1]).toMatchObject({ approvals: 1, required: 2, overdue: true });
    expect(p.stages[2]!.approver).toBe('A named person');
    expect(dueText(p.stages[1]!, now)).toBe('2 h overdue');
  });

  it('closes on the stage that rejected', () => {
    const p = readChainProgress(
      {
        status: 'rejected',
        current_level: 2,
        chain,
        approvals: [
          { decision: 'approved', stage: 1 },
          { decision: 'rejected', stage: 2, reason: 'Too much' },
        ],
      },
      now,
    );
    expect(p.stages.map((s) => s.state)).toEqual(['done', 'rejected', 'waiting']);
    expect(p.current).toBe(-1);
    expect(p.decisions.at(-1)!.reason).toBe('Too much');
  });

  it('reads a request without a chain as one stage of its approvers', () => {
    const p = readChainProgress(
      { status: 'approved', required_approvers: ['company_admin', 'user:x'] },
      now,
    );
    expect(p.byChain).toBe(false);
    expect(p.stages).toHaveLength(1);
    expect(p.stages[0]).toMatchObject({
      approver: 'Company admin or A named person',
      state: 'done',
    });
  });

  it('names everybody a rule sends its request to', () => {
    const p = readChainProgress(
      {
        status: 'pending',
        chain: {
          id: 'rule:approval.route',
          name: "Your company's rule",
          stages: [
            {
              name: 'Approval',
              approver: { type: 'role', role: 'company_admin' },
              others: [
                { type: 'role', role: 'finance_manager' },
                { type: 'user', user_id: 'u9' },
              ],
              required_approvals: 1,
            },
          ],
        },
      },
      now,
    );
    expect(p.stages[0]!.approver).toBe('Company admin or Finance manager or A named person');
  });

  it('labels approvers, requests and links records', () => {
    expect(approverLabel({ type: 'role', role: 'x', name: 'Floor lead' })).toBe('Floor lead');
    expect(requestLabel('POSApproval')).toBe('Till approval');
    expect(requestLabel('leave_request')).toBe('Leave request');
    expect(recordPath('expense', 'e1')).toBe('/erp/finance/expenses?record=e1');
    expect(recordPath('supplier_bill', 'b1')).toBe('/erp/finance/bills?record=b1');
    expect(recordPath('supplier_payment', 'p1')).toBe('/erp/finance/payments?record=p1');
    expect(recordPath('customer_refund', 'p2')).toBe('/erp/finance/payments?record=p2');
    expect(recordPath('workflow_run', 'w1')).toBeNull();
  });
});

describe('approvals inbox', () => {
  it('reads rows as requests and drops rows without an id', () => {
    const requests = toRequests(
      [
        {
          id: 'a1',
          entity_type: 'Expense',
          entity_id: 'e1',
          status: 'APPROVED',
          created_at: 'x',
          raw_payload: { reference: 'EXP-7' },
        },
        { id: '', entity_type: 'Expense' },
      ],
      now,
      false,
    );
    expect(requests).toEqual([
      {
        id: 'a1',
        type: 'Expense',
        recordId: 'e1',
        reference: 'EXP-7',
        message: '',
        source: null,
        status: 'approved',
        createdAt: 'x',
        progress: null,
        decidesFor: '',
      },
    ]);
    expect(toRequests(undefined, now, true)).toEqual([]);
  });

  it('sorts the viewer requests newest first', () => {
    const rows = [{ created_at: '2026-11-01' }, { created_at: '2026-11-20' }, {}];
    expect(newestFirst(rows).map((r) => r['created_at'])).toEqual([
      '2026-11-20',
      '2026-11-01',
      undefined,
    ]);
  });

  it('sums what waits: overdue, escalated, chained, oldest', () => {
    const requests = toRequests(
      [
        {
          id: 'r1',
          entity_type: 'PurchaseOrder',
          status: 'pending',
          current_level: 2,
          chain,
          created_at: '2026-11-27T09:00:00Z',
        },
        {
          id: 'r2',
          entity_type: 'leave_request',
          status: 'pending',
          required_approvers: ['company_admin'],
          created_at: '2026-11-26T09:00:00Z',
        },
        { id: 'r3', entity_type: 'leave_request', status: 'pending', created_at: '' },
      ],
      now,
      true,
    );
    expect(inboxSummary(requests)).toMatchObject({
      overdue: 1,
      chained: 1,
      oldest: '2026-11-26T09:00:00Z',
    });
    expect(inboxSummary([])).toEqual({ overdue: 0, escalated: 0, chained: 0, oldest: '' });
    expect(requests.map(isOverdue)).toEqual([true, false, false]);
  });

  it('says why the shown list is empty', () => {
    const base = { kindPicked: false, listed: 0, overdueOnly: false, waiting: 0 };
    expect(inboxEmptyReason(base)).toBe('box');
    expect(inboxEmptyReason({ ...base, kindPicked: true, listed: 3 })).toBe('kind');
    expect(inboxEmptyReason({ ...base, kindPicked: true })).toBe('box');
    expect(inboxEmptyReason({ ...base, overdueOnly: true, waiting: 4 })).toBe('overdue');
    expect(inboxEmptyReason({ ...base, overdueOnly: true })).toBe('box');
  });

  it('counts kinds, most first, and tones the six largest', () => {
    const requests = toRequests(
      [
        { id: '1', entity_type: 'Expense' },
        { id: '2', entity_type: 'leave_request' },
        { id: '3', entity_type: 'leave_request' },
      ],
      now,
      false,
    );
    const kinds = kindCounts(requests);
    expect(kinds).toEqual([
      ['leave_request', 2],
      ['Expense', 1],
    ]);
    expect(kindMix(kinds)).toEqual([
      { key: 'leave_request', label: 'Leave request', count: 2, tone: 'accent' },
      { key: 'Expense', label: 'Expense', count: 1, tone: 'warn' },
    ]);
  });
});

describe('import mapping memory', () => {
  const fields: ImportField[] = [
    { key: 'name', label: 'Name', type: 'text', required: true },
    { key: 'email', label: 'Email', type: 'email' },
    { key: 'phone', label: 'Phone', type: 'text' },
  ];

  beforeEach(() => {
    const data = new Map<string, string>();
    vi.stubGlobal('window', {
      localStorage: {
        getItem: (k: string) => data.get(k) ?? null,
        setItem: (k: string, v: string) => void data.set(k, v),
        removeItem: (k: string) => void data.delete(k),
      },
    });
  });
  afterEach(() => vi.unstubAllGlobals());

  it('remembers by header name and finds moved columns', () => {
    const memory = encodeMapping(['Client', 'E-mail address', 'Tel'], { name: 0, email: 1 });
    expect(memory).toEqual({ name: 'Client', email: 'E-mail address' });
    const next = applyRememberedMapping(memory, ['Tel', 'e-mail address', 'client'], fields, {
      phone: 0,
    });
    expect(next.mapping).toEqual({ phone: 0, name: 2, email: 1 });
    expect(next.recalled).toEqual(['name', 'email']);
  });

  it('lets a remembered choice take a column the automatic match gave another field', () => {
    const next = applyRememberedMapping({ phone: 'Mobile' }, ['Name', 'Mobile'], fields, {
      name: 0,
      email: 1,
    });
    expect(next.mapping).toEqual({ name: 0, phone: 1 });
  });

  it('keeps the automatic match with nothing remembered', () => {
    expect(applyRememberedMapping(null, ['Name'], fields, { name: 0 })).toEqual({
      mapping: { name: 0 },
      recalled: [],
    });
  });

  it('stores per workspace and target, and forgets', () => {
    saveRememberedMapping('t1', 'customers', { name: 'Client' });
    expect(loadRememberedMapping('t1', 'customers')).toEqual({ name: 'Client' });
    expect(loadRememberedMapping('t2', 'customers')).toBeNull();
    forgetRememberedMapping('t1', 'customers');
    expect(loadRememberedMapping('t1', 'customers')).toBeNull();
  });
});
