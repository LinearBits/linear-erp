import { describe, expect, it } from 'vitest';
import {
  accountName,
  activeStages,
  customerPath,
  daysLabel,
  payInvoicePath,
  policyNote,
  stageCopy,
  type CollectionSummary,
} from './collections';

const summary: CollectionSummary = {
  outstanding: 8650,
  overdue: 5300,
  overdue_share: 61.3,
  accounts: 4,
  overdue_accounts: 2,
  average_days_overdue: 25.7,
  stages: [
    { stage: 'current', accounts: 2, overdue: 0 },
    { stage: 'reminder', accounts: 0, overdue: 0 },
    { stage: 'second_notice', accounts: 1, overdue: 5000 },
    { stage: 'final_notice', accounts: 0, overdue: 0 },
    { stage: 'escalate', accounts: 1, overdue: 300 },
  ],
};

describe('collections copy', () => {
  it('names each stage with what to do', () => {
    expect(stageCopy('reminder')).toMatchObject({ label: 'Reminder', tone: 'accent' });
    expect(stageCopy('escalate').action).toMatch(/on hold/);
    // Overdue under a policy that waits before it reminds.
    expect(stageCopy('grace')).toMatchObject({ label: 'Just past due', tone: 'muted' });
    expect(accountName({ party_id: 'c1', name: 'Nile Trading' })).toBe('Nile Trading');
    expect(accountName({ party_id: 'c1', name: '' })).toBe('Unnamed customer');
    expect(accountName({ party_id: '', name: '' })).toBe('No customer on the invoice');
    expect(stageCopy('a_future_stage')).toEqual({
      label: 'a_future_stage',
      action: '',
      tone: 'muted',
    });
  });

  it('keeps the stages that need someone to act', () => {
    expect(activeStages(summary).map((s) => s.stage)).toEqual(['second_notice', 'escalate']);
    expect(activeStages({ ...summary, stages: [] })).toEqual([]);
  });

  it('reads days and the policy', () => {
    expect(daysLabel(1)).toBe('1 day');
    expect(daysLabel(20)).toBe('20 days');
    expect(
      policyNote({
        reminder_days: 1,
        second_notice_days: 15,
        final_notice_days: 45,
        escalate_days: 90,
      }),
    ).toBe(
      'Reminder from day 1 past due, second notice from day 15, final notice from day 45, escalation from day 90.',
    );
  });

  it('links to the customer and to a payment for the invoice, with no amount filled in', () => {
    expect(customerPath('c 1')).toBe('/erp/customers/profile?id=c%201');
    const path = payInvoicePath(
      { party_id: 'c1' },
      { id: 'inv-1', number: 'INV-1', due: '2026-11-11', days_overdue: 20, amount: 5000 },
    );
    expect(path.startsWith('/erp/finance/record-payment?')).toBe(true);
    const query = new URLSearchParams(path.split('?')[1]);
    expect(Object.fromEntries(query)).toEqual({
      kind: 'receipt',
      party: 'c1',
      invoice: 'inv-1',
    });
  });
});
