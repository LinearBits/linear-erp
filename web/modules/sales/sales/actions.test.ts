import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';

const callErpFunction = vi.fn();
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
}));

const { CREDIT_NOTE_ACTIONS, creditNoteApplyKey } = await import('./actions');

const note: ErpRecord = { id: 'cn-1', updated_at: '2026-12-14T10:00:00Z', status: 'sent' };

describe('applying a credit note', () => {
  beforeEach(() => callErpFunction.mockReset().mockResolvedValue({ success: true }));

  it('sends an idempotency key that a retry of the same apply repeats', async () => {
    const apply = CREDIT_NOTE_ACTIONS.find((a) => a.id === 'apply');
    expect(apply).toBeDefined();
    await apply?.run(note, { value: ' inv-1 ' });
    await apply?.run(note, { value: 'inv-1' });
    const [first, second] = callErpFunction.mock.calls.map((c) => c[1] as Record<string, unknown>);
    expect(callErpFunction.mock.calls[0]?.[0]).toBe('applyCreditNote');
    expect(first).toMatchObject({ credit_note_id: 'cn-1', invoice_id: 'inv-1' });
    expect(first?.['idempotency_key']).toBeTruthy();
    expect(second?.['idempotency_key']).toBe(first?.['idempotency_key']);
  });

  it('uses a new key for another invoice or once the note has changed', () => {
    const key = creditNoteApplyKey(note, 'inv-1');
    expect(creditNoteApplyKey(note, 'inv-2')).not.toBe(key);
    expect(creditNoteApplyKey({ ...note, updated_at: '2026-12-14T11:00:00Z' }, 'inv-1')).not.toBe(
      key,
    );
  });
});
