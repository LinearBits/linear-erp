// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { localIsoDay } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { RemitSheet } from './RemitSheet';

const toast = vi.hoisted(() => vi.fn());

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: {
      items: [
        { id: 'acc-1', account_code: '1010', account_name: 'Bank Account' },
        { id: 'acc-2', account_code: '1000', account_name: 'Cash on Hand' },
      ],
    },
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => true,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
}));

function sheet(onClose = vi.fn(), onRemitted = vi.fn()) {
  render(
    <RemitSheet
      remitting={{ id: 'rem-1', liability: 'income_tax' }}
      outstanding={250}
      currency="USD"
      busy={false}
      onBusy={vi.fn()}
      onClose={onClose}
      onRemitted={onRemitted}
    />,
  );
  return { onClose, onRemitted };
}

afterEach(() => {
  cleanup();
  toast.mockReset();
  vi.mocked(callErpFunction).mockReset();
});

describe('RemitSheet', () => {
  it('offers only the cash and bank accounts payroll pays from', () => {
    sheet();
    const paidFrom = screen.getByLabelText(/^Paid from/);
    expect([...paidFrom.querySelectorAll('option')].map((o) => o.textContent)).toEqual([
      'Choose an account…',
      '1010 · Bank Account',
      '1000 · Cash on Hand',
    ]);
  });

  it('puts a check that fails on its own field and focuses it', () => {
    sheet();
    const amount = screen.getByLabelText(/^Amount/);
    fireEvent.change(amount, { target: { value: '400' } });
    fireEvent.click(screen.getByRole('button', { name: 'Record remittance' }));
    expect(amount.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('The amount is more than payroll owes.')).toBeTruthy();
    expect(document.activeElement).toBe(amount);
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('records the remittance once every field holds', async () => {
    vi.mocked(callErpFunction).mockResolvedValue(undefined);
    const { onClose, onRemitted } = sheet();
    fireEvent.change(screen.getByLabelText(/^Paid from/), { target: { value: 'acc-1' } });
    fireEvent.change(screen.getByLabelText(/^Payment reference/), { target: { value: 'TAX-11' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Record remittance' }));
    });
    expect(callErpFunction).toHaveBeenCalledWith('remitPayrollLiability', {
      remittance_id: 'rem-1',
      liability: 'income_tax',
      amount: 250,
      payment_account_id: 'acc-1',
      payment_date: localIsoDay(),
      reference: 'TAX-11',
    });
    expect(onRemitted).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('closes at once while nothing was typed', () => {
    const { onClose } = sheet();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('disables form inputs while submitting', () => {
    render(
      <RemitSheet
        remitting={{ id: 'rem-1', liability: 'income_tax' }}
        outstanding={250}
        currency="USD"
        busy
        onBusy={vi.fn()}
        onClose={vi.fn()}
        onRemitted={vi.fn()}
      />,
    );
    expect((screen.getByLabelText(/^Amount/) as HTMLInputElement).disabled).toBe(true);
    expect((screen.getByLabelText(/^Paid from/) as HTMLSelectElement).disabled).toBe(true);
    expect((screen.getByLabelText(/^Payment date/) as HTMLInputElement).disabled).toBe(true);
    expect((screen.getByLabelText(/^Payment reference/) as HTMLInputElement).disabled).toBe(true);
  });
});
