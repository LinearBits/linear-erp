import { beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { actionDoneText } from '@erp/components/entityActions';
import { cashMovementsSurface, sessionsSurface } from './surfaces';

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
}));

beforeEach(() => vi.mocked(callErpFunction).mockReset());

describe('closing a till by force', () => {
  const close = sessionsSurface.actions!.find((action) => action.id === 'force-close')!;
  const closeWith = async (answer: unknown) => {
    vi.mocked(callErpFunction).mockResolvedValueOnce(answer);
    return actionDoneText(close, await close.run({ id: 's-1' }, { reason: ' Went home ' }));
  };

  it('says what the company’s close rule warns about', async () => {
    expect(
      await closeWith({
        session: { id: 's-1' },
        warning: 'Count the drawer before the next shift',
      }),
    ).toBe('Session force closed. Count the drawer before the next shift');
    expect(callErpFunction).toHaveBeenCalledWith('sessionOperations', {
      action: 'force_close_session',
      session_id: 's-1',
      updates: {
        status: 'force_closed',
        close_reason: 'force_closed',
        notes: 'Force closed: Went home',
      },
    });
  });

  it('says only that it is closed when there is nothing to warn about', async () => {
    expect(await closeWith({ session: { id: 's-1' } })).toBe('Session force closed');
  });
});

it('names every kind of cash movement the till keeps', () => {
  const type = cashMovementsSurface.fields.find((field) => field.key === 'movement_type');
  const named = new Set(type?.options?.map((option) => option.value));
  for (const kind of [
    'cash_in',
    'drop',
    'pay_in',
    'refund',
    'expense',
    'tip_payout',
    'commission_payout',
    'overage',
    'shortage',
  ]) {
    expect(named, kind).toContain(kind);
  }
});
