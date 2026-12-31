// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { localIsoDay } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import type { BankFile, BankTransfer } from '../lib/payslip';
import { PAYSLIP_ACTIONS } from '../lib/payslipActions';
import { PayRunSheet } from './PayRunSheet';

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

function person(id: string, name: string, account: string, amount: number): BankTransfer {
  return { payslipId: id, employeeId: id, name, bank: '', account, amount, reference: '' };
}

const FILE: BankFile = {
  runNumber: 'PR-0001',
  payDate: '2026-11-30',
  currency: 'USD',
  transfers: [person('ps-1', 'Ana Ruiz', '111', 1000), person('ps-2', 'Bo Chen', '222', 700)],
  withoutAccount: [person('ps-3', 'Cy Diaz', '', 500)],
  total: 1700,
};

function sheet(unpaid: Partial<ErpResource<BankFile>> = { data: FILE }) {
  const onPaid = vi.fn();
  const onClose = vi.fn();
  render(
    <PayRunSheet
      runId="run-1"
      runName="PR-0001"
      paymentId="pay-1"
      unpaid={{
        data: undefined,
        error: null,
        errorStatus: null,
        loading: false,
        reload: vi.fn(),
        ...unpaid,
      }}
      money={(value) => `$${value}`}
      onClose={onClose}
      onPaid={onPaid}
    />,
  );
  return { onPaid, onClose };
}

afterEach(() => {
  cleanup();
  toast.mockReset();
  vi.mocked(callErpFunction).mockReset();
});

describe('PayRunSheet', () => {
  it('pays everyone from the payroll bank account today unless told otherwise', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({ paid: true });
    const { onPaid, onClose } = sheet();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Pay $2200' }));
    });
    expect(callErpFunction).toHaveBeenCalledWith('payPayrollRun', {
      payroll_run_id: 'run-1',
      payment_id: 'pay-1',
      payment_method: 'bank',
      payment_date: localIsoDay(),
      payslip_ids: ['ps-1', 'ps-2', 'ps-3'],
    });
    expect(onPaid).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('pays the people without a bank account in cash, from an account it asks for', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({ paid: false });
    sheet();
    fireEvent.click(screen.getByRole('button', { name: 'Without one' }));
    fireEvent.click(screen.getByRole('button', { name: 'Pay $500' }));
    expect(screen.getByText('Choose the account the money left.')).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText(/^Paid from/), { target: { value: 'acc-2' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Pay $500' }));
    });
    expect(vi.mocked(callErpFunction).mock.calls[0]?.[1]).toMatchObject({
      payment_method: 'cash',
      payment_account_id: 'acc-2',
      payslip_ids: ['ps-3'],
    });
  });

  it('refuses a payment of nobody, and keeps the sheet when the server refuses', async () => {
    const { onClose } = sheet({ data: { ...FILE, transfers: [], total: 0 } });
    const box = screen.getByRole('checkbox');
    fireEvent.click(box);
    fireEvent.click(screen.getByRole('button', { name: 'Pay $0' }));
    expect(screen.getByText('Choose at least one person.')).toBeTruthy();
    fireEvent.click(box);
    vi.mocked(callErpFunction).mockRejectedValue(new Error('Cy Diaz is paid already'));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Pay $500' }));
    });
    expect(screen.getByText('Cy Diaz is paid already')).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
  });

  it('shows the read of who is owed loading and failing', () => {
    sheet({});
    expect(screen.getByLabelText('Loading who is still to be paid')).toBeTruthy();
    cleanup();
    sheet({ error: 'Offline' });
    expect(screen.getByText('Could not load who is still to be paid.')).toBeTruthy();
  });

  it('marks zero-net payslips paid when the unpaid list is empty, and blocks stale lists', () => {
    sheet({ data: { ...FILE, transfers: [], withoutAccount: [], total: 0 } });
    fireEvent.click(screen.getByRole('button', { name: 'Pay $0' }));
    expect(callErpFunction).toHaveBeenCalledWith(
      'payPayrollRun',
      expect.objectContaining({ payroll_run_id: 'run-1', payment_id: 'pay-1' }),
    );
    expect(vi.mocked(callErpFunction).mock.calls[0]?.[1]).not.toHaveProperty('payslip_ids');
    vi.mocked(callErpFunction).mockClear();
    cleanup();
    sheet({ data: FILE, lastError: 'Offline' });
    expect(screen.getByRole('button', { name: 'Pay $2200' })).toHaveProperty('disabled', true);
    expect(callErpFunction).not.toHaveBeenCalled();
  });
});

describe('Payment failed', () => {
  it('sends the same return id until the server has it', async () => {
    const failed = PAYSLIP_ACTIONS.find((action) => action.id === 'payment-failed');
    const input = { reason: 'Account closed', value: '2026-12-02' };
    vi.mocked(callErpFunction).mockRejectedValueOnce(new Error('Offline')).mockResolvedValue({});
    await expect(failed?.run({ id: 'ps-1' }, input)).rejects.toThrow('Offline');
    await failed?.run({ id: 'ps-1' }, input);
    await failed?.run({ id: 'ps-1' }, input);
    const sent = vi
      .mocked(callErpFunction)
      .mock.calls.map(([, body]) => (body as Record<string, unknown>)['return_id']);
    expect(sent[0]).toBe(sent[1]);
    expect(sent[2]).not.toBe(sent[1]);
    expect(vi.mocked(callErpFunction).mock.calls[0]?.[1]).toMatchObject({
      payslip_id: 'ps-1',
      reason: 'Account closed',
      return_date: '2026-12-02',
    });
  });
});
