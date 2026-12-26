import { describe, expect, it, vi } from 'vitest';
import { actionAvailable } from '@erp/kit/actionRules';
import { actionDoneText } from '@erp/components/entityActions';
import type { ErpEntityAction, ErpEntitySurface } from '@erp/kit/entity';

const client = vi.hoisted(() => ({
  update: vi.fn(async (): Promise<Record<string, unknown>> => ({})),
  call: vi.fn(async (): Promise<Record<string, unknown>> => ({})),
}));

vi.mock('@erp-platform/api/client', () => ({
  updateEntity: client.update,
  callErpFunction: client.call,
  listEntities: async () => ({ items: [], total: 0, hasMore: false }),
}));

import { journalsSurface } from './ledgerSurfaces';
import { signOffsSurface, transfersSurface } from './cashSurfaces';
import { billsSurface, paymentsSurface } from './moneySurfaces';

const ctx = { now: new Date('2026-12-13T10:00:00Z') };

function action(surface: ErpEntitySurface, id: string): ErpEntityAction {
  const found = surface.actions?.find((a) => a.id === id);
  if (!found) throw new Error(`no ${id} action`);
  return found;
}

const offered = (surface: ErpEntitySurface, id: string, record: Record<string, unknown>) =>
  actionAvailable(action(surface, id), { id: 'p1', ...record }, ctx);

describe('paymentsSurface', () => {
  it('voids the account settlements and store credit deposits the server voids, not till payments', () => {
    for (const type of [
      'receipt',
      'disbursement',
      'customer_refund',
      'supplier_refund',
      'customer_settlement',
      'store_credit_deposit',
    ]) {
      expect(offered(paymentsSurface, 'void', { payment_type: type })).toBe(true);
    }
    for (const type of ['sale_payment', 'return_refund', 'void_reversal', 'gift_card_load']) {
      expect(offered(paymentsSurface, 'void', { payment_type: type })).toBe(false);
    }
    expect(action(paymentsSurface, 'void').whenFields).toContain('payment_type');
  });

  it('completes only receipts and supplier payments, and cancels refunds of credit but not till refunds', () => {
    expect(offered(paymentsSurface, 'complete', { payment_type: 'receipt' })).toBe(true);
    expect(offered(paymentsSurface, 'complete', { payment_type: 'disbursement' })).toBe(true);
    for (const type of ['customer_refund', 'supplier_refund', 'return_refund', 'void_reversal']) {
      expect(offered(paymentsSurface, 'complete', { payment_type: type })).toBe(false);
    }
    expect(offered(paymentsSurface, 'cancel', { payment_type: 'supplier_refund' })).toBe(true);
    expect(offered(paymentsSurface, 'cancel', { payment_type: 'return_refund' })).toBe(false);
    expect(offered(paymentsSurface, 'cancel', { payment_type: 'void_reversal' })).toBe(false);
  });

  it('says a completed supplier payment its approval chain held went for approval', async () => {
    const complete = action(paymentsSurface, 'complete');
    client.update.mockResolvedValueOnce({ id: 'p1', status: 'pending' });
    expect(actionDoneText(complete, await complete.run({ id: 'p1' }, {}))).toBe(
      'Sent for approval',
    );
    client.update.mockResolvedValueOnce({ id: 'p1', status: 'completed' });
    expect(actionDoneText(complete, await complete.run({ id: 'p1' }, {}))).toBe(
      'Payment completed',
    );
  });
});

describe('billsSurface', () => {
  it('says an issued bill its approval chain held went for approval', async () => {
    const issue = action(billsSurface, 'issue');
    client.update.mockResolvedValueOnce({ id: 'b1', status: 'draft' });
    expect(actionDoneText(issue, await issue.run({ id: 'b1' }, {}))).toBe('Sent for approval');
    client.update.mockResolvedValueOnce({ id: 'b1', status: 'sent' });
    expect(actionDoneText(issue, await issue.run({ id: 'b1' }, {}))).toBe('Bill issued');
  });
});

describe('journalsSurface', () => {
  it('says a journal its approval chain held went for approval', async () => {
    const post = action(journalsSurface, 'post');
    client.call.mockResolvedValueOnce({ success: true, journal_id: 'j1', message: 'pending' });
    expect(actionDoneText(post, await post.run({ id: 'j1' }, {}))).toBe('Sent for approval');
    client.call.mockResolvedValueOnce({ success: true, journal_id: 'j1', message: 'JE-0007' });
    expect(actionDoneText(post, await post.run({ id: 'j1' }, {}))).toBe('Journal posted');
  });
});

describe('transfersSurface', () => {
  it('voids a posted transfer with the typed reason, and offers no edit', async () => {
    expect(offered(transfersSurface, 'void', { status: 'posted' })).toBe(true);
    expect(action(transfersSurface, 'void').from).toEqual(['posted']);
    expect(action(transfersSurface, 'void').reason).toBeTruthy();
    await action(transfersSurface, 'void').run({ id: 't1' }, { reason: 'Wrong bank' });
    expect(client.call).toHaveBeenCalledWith('voidFundTransfer', {
      transfer_id: 't1',
      reason: 'Wrong bank',
    });
    expect(transfersSurface.allowEdit).toBeFalsy();
    expect(transfersSurface.allowDelete).toBeFalsy();
  });
});

describe('signOffsSurface', () => {
  it('reopens a completed statement with a reason, and offers no edit', async () => {
    expect(action(signOffsSurface, 'reopen').from).toEqual(['completed']);
    await action(signOffsSurface, 'reopen').run({ id: 'b1' }, { reason: 'Wrong match' });
    expect(client.call).toHaveBeenCalledWith('reopenBankSignOff', {
      sign_off_id: 'b1',
      reason: 'Wrong match',
    });
    expect(signOffsSurface.allowEdit).toBeFalsy();
    expect(signOffsSurface.allowDelete).toBeFalsy();
  });
});
