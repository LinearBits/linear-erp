// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { formatMoney } from '@erp/kit/format';

const mocks = vi.hoisted(() => ({
  call: vi.fn<(...args: unknown[]) => Promise<unknown>>(async () => ({})),
  invalidate: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: mocks.invalidate,
  useErpResource: () => ({
    data: { items: [{ id: 'bank', account_code: '1010', account_name: 'Bank' }] },
    error: null,
    loading: false,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'USD' }));

import { taxDueRows, type TaxDueReturn } from '../lib/taxDue';
import { TaxDueSection } from './TaxDueSection';

const TODAY = '2026-05-10';
const RETURNS: readonly TaxDueReturn[] = [
  {
    id: 'q1',
    report_code: 'VAT-2026-Q1',
    report_type: 'vat_return',
    period_start: '2026-01-01',
    period_end: '2026-03-31',
    status: 'submitted',
    submitted_at: '2026-04-10T09:00:00Z',
    amount_due: 70,
    amount_paid: 30,
    due_date: '2026-04-30',
  },
];

const show = (canPay = true) =>
  render(
    <MemoryRouter>
      <TaxDueSection
        rows={taxDueRows(RETURNS, TODAY)}
        loading={false}
        failed={false}
        money={(v) => formatMoney(v, 'USD')}
        canPay={canPay}
      />
    </MemoryRouter>,
  );

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: new Date(`${TODAY}T12:00:00Z`) });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.useRealTimers();
});

describe('TaxDueSection', () => {
  it('lists what is left on a filed return and hides the payment from those who may not record it', () => {
    show(false);
    expect(screen.getByText('VAT-2026-Q1')).toBeTruthy();
    expect(screen.getByText('Overdue')).toBeTruthy();
    expect(screen.getByText(formatMoney(40, 'USD'))).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Record payment' })).toBeNull();
  });

  it('records a payment once, and keeps its key when the answer was lost', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Record payment' }));
    const sheet = within(screen.getByRole('dialog'));
    const save = sheet.getByRole('button', { name: 'Record payment' });
    fireEvent.click(save);
    expect(await sheet.findByText('Choose the account.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();

    fireEvent.change(sheet.getByLabelText(/^Paid from/), { target: { value: 'bank' } });
    fireEvent.change(sheet.getByLabelText(/^Payment reference/), { target: { value: 'P-9' } });
    mocks.call.mockRejectedValueOnce(new Error('Network dropped'));
    fireEvent.click(save);
    expect(await sheet.findByText('Network dropped')).toBeTruthy();
    fireEvent.click(save);
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());

    expect(mocks.call).toHaveBeenCalledTimes(2);
    const [first, second] = mocks.call.mock.calls.map((c) => c[1] as Record<string, unknown>);
    expect(first).toMatchObject({
      id: 'q1',
      amount: 40,
      payment_account_id: 'bank',
      payment_date: TODAY,
      reference: 'P-9',
    });
    expect(second?.['idempotency_key']).toBe(first?.['idempotency_key']);
    expect(mocks.invalidate).toHaveBeenCalledWith('entity:TaxReport:');
  });
});
