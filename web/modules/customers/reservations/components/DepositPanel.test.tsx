// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({
  deposit: undefined as unknown,
  error: null as string | null,
  tills: [] as unknown[],
  denied: new Set<string>(),
  call: vi.fn(),
  reload: vi.fn(),
  toast: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: api.call, listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key?.startsWith('entity:CashierSession:')
      ? { data: { items: api.tills }, error: null, lastError: null, loading: false }
      : {
          data: api.deposit,
          error: api.error,
          lastError: null,
          loading: false,
          reload: api.reload,
        },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !api.denied.has(permission),
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<object>()),
  useToast: () => ({ push: api.toast }),
}));

import { DepositPanel } from './DepositPanel';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  api.deposit = undefined;
  api.error = null;
  api.tills = [];
  api.denied.clear();
});

const show = () => {
  const onChanged = vi.fn();
  render(<DepositPanel recordId="v1" onChanged={onChanged} />);
  return onChanged;
};
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

describe('DepositPanel', () => {
  it('shows it is loading, then a failure that can be tried again', () => {
    show();
    expect(screen.getByLabelText('Loading the deposit')).toBeTruthy();
    cleanup();
    api.error = 'The server is away.';
    show();
    fireEvent.click(screen.getByRole('button', { name: /try again|retry/i }));
    expect(api.reload).toHaveBeenCalled();
  });

  it('takes a cash deposit into the only open till', async () => {
    api.deposit = { status: 'due', amount: 120, currency: 'USD' };
    api.tills = [{ id: 's1', register_id: 'r1', register_name: 'Front' }];
    api.call.mockResolvedValue({});
    const onChanged = show();
    press('Take the deposit');
    fireEvent.click(screen.getByRole('button', { name: 'Cash' }));
    await waitFor(() =>
      expect((screen.getByRole('combobox') as HTMLSelectElement).value).toBe('s1'),
    );
    press('Take the deposit');
    await waitFor(() => expect(onChanged).toHaveBeenCalled());
    expect(api.call).toHaveBeenCalledWith('takeReservationDeposit', {
      id: 'v1',
      payment_method: 'cash',
      session_id: 's1',
      register_id: 'r1',
      idempotency_key: expect.any(String),
    });
  });

  it('asks why when a late deposit goes back, and keeps the refusal on screen', async () => {
    api.deposit = {
      status: 'held',
      amount: 120,
      currency: 'USD',
      paid_with: 'card',
      outcome: 'keep',
      outcome_reason: 'The guest did not come.',
    };
    show();
    expect(screen.getByText('The guest did not come. Your terms say to keep it.')).toBeTruthy();
    press('Return it');
    press('Return it');
    expect(await screen.findByText('Say why.')).toBeTruthy();
    expect(api.call).not.toHaveBeenCalled();
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Was ill' } });
    api.call.mockRejectedValue(new Error('The period is closed.'));
    press('Return it');
    expect(await screen.findByText('The period is closed.')).toBeTruthy();
    const first = api.call.mock.calls[0]?.[1] as { idempotency_key: string };
    press('Return it');
    await waitFor(() => expect(api.call).toHaveBeenCalledTimes(2));
    expect((api.call.mock.calls[1]?.[1] as { idempotency_key: string }).idempotency_key).toBe(
      first.idempotency_key,
    );
  });

  it('offers no money step to somebody who may not record payments', () => {
    api.deposit = { status: 'due', amount: 120, currency: 'USD' };
    api.denied.add('payment:create');
    show();
    expect(screen.queryByRole('button', { name: 'Take the deposit' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Book without it' })).toBeTruthy();
  });

  it('disables payment method, till selector, and note while saving', async () => {
    let finish: () => void = () => {};
    api.deposit = { status: 'due', amount: 120, currency: 'USD', paid_with: 'cash' };
    api.tills = [{ id: 's1', register_id: 'r1', register_name: 'Front' }];
    api.call.mockReturnValue(
      new Promise((resolve) => {
        finish = () => resolve({});
      }),
    );
    show();
    press('Take the deposit');
    const till = await waitFor(() => {
      const sel = screen.getByRole('combobox') as HTMLSelectElement;
      expect(sel.value).toBe('s1');
      return sel;
    });
    press('Take the deposit');
    expect(till.disabled).toBe(true);
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Cash' }).disabled).toBe(true);
    finish();

    cleanup();
    api.deposit = {
      status: 'held',
      amount: 120,
      currency: 'USD',
      paid_with: 'card',
      outcome: 'keep',
      outcome_reason: 'Late cancel',
    };
    api.call.mockReturnValue(
      new Promise((resolve) => {
        finish = () => resolve({});
      }),
    );
    show();
    press('Return it');
    const note = screen.getByRole('textbox') as HTMLTextAreaElement;
    fireEvent.change(note, { target: { value: 'Exception granted' } });
    press('Return it');
    expect(note.disabled).toBe(true);
    finish();
  });
});
