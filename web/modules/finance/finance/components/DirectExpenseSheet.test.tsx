// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { DirectExpenseSheet } from './DirectExpenseSheet';

const toasts = vi.hoisted(() => ({ push: vi.fn<(message: string, tone?: string) => void>() }));

const api = vi.hoisted(() => ({
  call: vi.fn<(name: string, args: Record<string, unknown>) => Promise<unknown>>(),
  can: vi.fn<(permission: string) => boolean>(),
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (name: string, args: Record<string, unknown>) => api.call(name, args),
}));
vi.mock('@erp-platform/api/attachments', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/attachments')>()),
  addAttachment: async () => ({}),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => toasts,
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => api.can,
}));

beforeEach(() => {
  vi.clearAllMocks();
  api.call.mockResolvedValue({});
  api.can.mockImplementation((permission) => permission !== 'vendor:view');
});
afterEach(cleanup);

const type = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

it('books the supplier and the tax on the receipt, and refuses tax above the amount', async () => {
  render(
    <MemoryRouter>
      <DirectExpenseSheet
        mode="paid"
        canRecordPaid
        canRecordPetty={false}
        money={(value) => value.toFixed(2)}
        onModeChange={() => undefined}
        onClose={() => undefined}
      />
    </MemoryRouter>,
  );
  type(/^Amount/, '114');
  type(/^Description/, 'Printer ink');
  fireEvent.click(screen.getByRole('button', { name: /Next: Vendor & Tax/i }));
  type(/^Bought from/, 'Corner stationer');
  type(/^Tax included/, '200');
  const submit = () =>
    fireEvent.submit(document.querySelector('form') ?? document.createElement('form'));
  submit();
  expect(await screen.findByText(/it must be less/)).toBeTruthy();
  expect(api.call).not.toHaveBeenCalled();

  type(/^Tax included/, '14');
  submit();
  await waitFor(() => expect(api.call).toHaveBeenCalledTimes(1));
  expect(api.call.mock.calls[0]).toMatchObject([
    'recordPaidExpense',
    { amount: 114, supplier_name: 'Corner stationer', tax_amount: 14 },
  ]);
});

it('says that a receipt is at hand, and what the expense did to its budget', async () => {
  const over = 'Budget "Utilities": committed 600.00 + this document 500.00 = 1100.00';
  api.call.mockResolvedValue({ expense: { id: 'e1' }, status: 'paid', budget_warnings: [over] });
  const onClose = vi.fn();
  render(
    <MemoryRouter>
      <DirectExpenseSheet
        mode="paid"
        canRecordPaid
        canRecordPetty={false}
        money={(value) => value.toFixed(2)}
        onModeChange={() => undefined}
        onClose={onClose}
      />
    </MemoryRouter>,
  );
  type(/^Amount/, '500');
  type(/^Description/, 'Electricity');
  const submit = () =>
    fireEvent.submit(document.querySelector('form') ?? document.createElement('form'));
  submit();
  await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  expect(api.call.mock.calls[0]?.[1]).not.toHaveProperty('has_receipt');

  type(/^Amount/, '500');
  type(/^Description/, 'Electricity');
  fireEvent.click(screen.getByRole('tab', { name: /Accounting & Files/i }));
  fireEvent.change(screen.getByLabelText(/^Receipt/), {
    target: { files: [new File(['x'], 'bill.pdf', { type: 'application/pdf' })] },
  });
  submit();
  await waitFor(() => expect(onClose).toHaveBeenCalledTimes(2));
  expect(api.call.mock.calls[1]?.[1]).toMatchObject({ amount: 500, has_receipt: true });
  expect(toasts.push).toHaveBeenCalledWith('Paid expense booked to the ledger.', 'success');
  expect(toasts.push).toHaveBeenCalledWith(over, 'warn');
});
