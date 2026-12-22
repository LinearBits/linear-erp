// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { DirectExpenseSheet } from './DirectExpenseSheet';

const api = vi.hoisted(() => ({
  call: vi.fn<(name: string, args: Record<string, unknown>) => Promise<unknown>>(),
  can: vi.fn<(permission: string) => boolean>(),
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (name: string, args: Record<string, unknown>) => api.call(name, args),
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
