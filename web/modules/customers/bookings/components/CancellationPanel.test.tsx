// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({
  cancellation: undefined as unknown,
  credit: undefined as unknown,
  error: null as string | null,
  denied: new Set<string>(),
  call: vi.fn(),
  reload: vi.fn(),
  toast: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: api.call, listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const rest = { error: null, lastError: null, loading: false, reload: api.reload };
    if (key?.startsWith('entity:CashierSession:')) {
      return {
        ...rest,
        data: { items: [{ id: 's1', register_id: 'r1', register_name: 'Front' }] },
      };
    }
    if (key?.startsWith('finance:refundable-credit:')) return { ...rest, data: api.credit };
    return { ...rest, data: api.cancellation, error: api.error };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !api.denied.has(permission),
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<object>()),
  useToast: () => ({ push: api.toast }),
}));

import { CancellationPanel } from './CancellationPanel';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  api.cancellation = undefined;
  api.credit = undefined;
  api.error = null;
  api.denied.clear();
});

const show = () => {
  const onChanged = vi.fn();
  render(
    <MemoryRouter>
      <CancellationPanel recordId="a1" onChanged={onChanged} />
    </MemoryRouter>,
  );
  return onChanged;
};
const press = (name: string | RegExp) => fireEvent.click(screen.getByRole('button', { name }));

const fee = {
  status: 'open',
  way: 'fee_invoice',
  billed: 0,
  keep: 25,
  give_back: 0,
  currency: 'USD',
};
const sold = {
  ...fee,
  way: 'sale_return',
  billed: 100,
  keep: 60,
  give_back: 40,
  document_number: 'S-1',
};

describe('CancellationPanel', () => {
  it('shows it is loading, then a failure that can be tried again', () => {
    show();
    expect(screen.getByLabelText('Loading the fee and refund of this booking')).toBeTruthy();
    cleanup();
    api.error = 'The server is away.';
    show();
    press(/try again|retry/i);
    expect(api.reload).toHaveBeenCalled();
  });

  it('says why the rule asks a fee', () => {
    api.cancellation = { ...fee, by_rule: true, reason: 'late cancellation' };
    show();
    expect(screen.getByText('Reason: late cancellation.')).toBeTruthy();
  });

  it('charges the fee once it is confirmed', async () => {
    api.cancellation = fee;
    api.call.mockResolvedValue({});
    const onChanged = show();
    press(/^Charge/);
    expect(api.call).not.toHaveBeenCalled();
    press(/^Charge/);
    await waitFor(() => expect(onChanged).toHaveBeenCalled());
    expect(api.call).toHaveBeenCalledWith('settleBookingCancellation', {
      id: 'a1',
      outcome: 'apply_cancellation',
    });
  });

  it('lets a fee go only with a reason, and keeps what was typed when it fails', async () => {
    api.cancellation = fee;
    api.call.mockRejectedValue(new Error('No connection.'));
    show();
    press('Let the fee go');
    press('Let the fee go');
    expect(await screen.findByText('Say why.')).toBeTruthy();
    expect(api.call).not.toHaveBeenCalled();
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'First time' } });
    press('Let the fee go');
    expect(await screen.findByText('No connection.')).toBeTruthy();
    expect((screen.getByRole('textbox') as HTMLTextAreaElement).value).toBe('First time');
  });

  it('gives till money back out of the open till', async () => {
    api.cancellation = sold;
    api.call.mockResolvedValue({});
    show();
    press(/^Give .*40.* back$/);
    await waitFor(() =>
      expect((screen.getByRole('combobox') as HTMLSelectElement).value).toBe('s1'),
    );
    press(/^Give .*40.* back$/);
    await waitFor(() =>
      expect(api.call).toHaveBeenCalledWith('settleBookingCancellation', {
        id: 'a1',
        outcome: 'apply_cancellation',
        session_id: 's1',
        register_id: 'r1',
      }),
    );
  });

  it('offers only what the person may do', () => {
    api.cancellation = fee;
    api.denied.add('invoices:create');
    show();
    expect(screen.queryByRole('button', { name: /^Charge/ })).toBeNull();
    expect(screen.getByRole('button', { name: 'Let the fee go' })).toBeTruthy();
    cleanup();
    api.denied.add('appointments:edit');
    show();
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('pays the credit back after a credit note, when the customer has some', () => {
    api.cancellation = {
      ...sold,
      way: undefined,
      status: 'settled',
      settled_by: 'credit_note',
      settled_number: 'CN-1',
      customer_id: 'c1',
    };
    show();
    expect(screen.queryByRole('button', { name: 'Refund credit' })).toBeNull();
    cleanup();
    api.credit = { currencies: [{ currency: 'USD', available: 40, sources: [] }] };
    show();
    expect(screen.getByRole('button', { name: 'Refund credit' })).toBeTruthy();
  });

  it('disables the till picker and waiver note while a settlement is saving', async () => {
    let finish: () => void = () => {};
    api.cancellation = sold;
    api.call.mockReturnValue(
      new Promise((resolve) => {
        finish = () => resolve({});
      }),
    );
    show();
    press(/^Give .*40.* back$/);
    const till = await waitFor(() => {
      const sel = screen.getByRole('combobox') as HTMLSelectElement;
      expect(sel.value).toBe('s1');
      return sel;
    });
    press(/^Give .*40.* back$/);
    expect(till.disabled).toBe(true);
    finish();

    cleanup();
    api.cancellation = fee;
    api.call.mockReturnValue(
      new Promise((resolve) => {
        finish = () => resolve({});
      }),
    );
    show();
    press('Let the fee go');
    const note = screen.getByRole('textbox') as HTMLTextAreaElement;
    fireEvent.change(note, { target: { value: 'Staff approved' } });
    press('Let the fee go');
    expect(note.disabled).toBe(true);
    finish();
  });
});
