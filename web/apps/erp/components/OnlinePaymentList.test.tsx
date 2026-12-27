// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { InvoiceOnlinePayments, OnlineRefundJobs } from './OnlinePaymentList';

const state = vi.hoisted(() => ({ may: new Set<string>() }));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => state.may.has(permission),
}));
const call = vi.mocked(callErpFunction);

const attempt = {
  id: 'a1',
  reference_id: 'inv-1',
  amount: '114',
  currency: 'EGP',
  status: 'paid',
  paid_at: '2026-12-20T10:00:00Z',
  refunded: '0',
  payment_id: 'pay-1',
  created_at: '2026-12-20T09:55:00Z',
};

const show = () =>
  render(
    <MemoryRouter>
      <InvoiceOnlinePayments id="inv-1" />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.may = new Set(['payment:view']);
});
afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  vi.clearAllMocks();
});

it('shows what the customer paid online, and what was given back', async () => {
  call.mockResolvedValue({
    payments: [
      attempt,
      {
        ...attempt,
        id: 'a2',
        status: 'refunded',
        refunded: '114',
        review_reason: 'refunded',
        review_note: 'Stripe gave back EGP 114.00. Your books still show the payment.',
      },
      { ...attempt, id: 'a3', status: 'expired', paid_at: undefined, payment_id: undefined },
    ],
  });
  show();
  const rows = within(await screen.findByRole('list', { name: 'Online payments' })).getAllByRole(
    'listitem',
  );
  expect(call).toHaveBeenCalledWith(
    'getOnlinePaymentAttempts',
    { invoice_id: 'inv-1' },
    expect.anything(),
  );
  expect(rows).toHaveLength(3);
  expect(within(rows[0]!).getByText('Paid')).toBeTruthy();
  expect(
    within(rows[0]!).getByRole('link', { name: 'Open the payment' }).getAttribute('href'),
  ).toContain('record=pay-1');
  expect(within(rows[1]!).getByText('Given back')).toBeTruthy();
  expect(within(rows[1]!).getByText(/Your books still show the payment/)).toBeTruthy();
  // Marking it as checked needs more than seeing payments.
  expect(within(rows[1]!).queryByRole('button', { name: 'Mark as checked' })).toBeNull();
  expect(within(rows[2]!).getByText('Closed, not paid')).toBeTruthy();
  expect(within(rows[2]!).queryByRole('link')).toBeNull();
});

it('takes no room on an invoice nobody tried to pay online', async () => {
  call.mockResolvedValue({ payments: [] });
  const view = show();
  await waitFor(() => expect(call).toHaveBeenCalled());
  expect(view.container.textContent).toBe('');
});

it('asks nothing for who may not see payments', () => {
  state.may = new Set();
  const view = show();
  expect(call).not.toHaveBeenCalled();
  expect(view.container.textContent).toBe('');
});

it('offers a retry only for a card refund nobody is sending', async () => {
  state.may = new Set(['payment:view', 'payment:edit']);
  const job = {
    purpose: 'order',
    reference_id: 'o1',
    amount: '80',
    currency: 'EGP',
    attempts: 1,
    created_at: '2026-12-20T09:55:00Z',
  };
  call.mockResolvedValue({
    jobs: [
      { ...job, id: 'j1', status: 'running' },
      { ...job, id: 'j2', status: 'failed', next_try_at: '2026-12-20T10:00:00Z' },
      { ...job, id: 'j3', status: 'failed', attempts: 10, problem: 'Stripe refused the refund.' },
      { ...job, id: 'j4', status: 'cancelled' },
      { ...job, id: 'j5', status: 'done' },
    ],
  });
  render(<OnlineRefundJobs />);
  const rows = within(
    await screen.findByRole('list', { name: 'Card refunds in queue' }),
  ).getAllByRole('listitem');
  expect(rows).toHaveLength(3);
  expect(within(rows[0]!).getByText('Being sent')).toBeTruthy();
  expect(within(rows[0]!).queryByRole('button')).toBeNull();
  expect(within(rows[1]!).getByRole('button', { name: 'Retry refund' })).toBeTruthy();
  expect(within(rows[1]!).queryByText(/no longer tried/)).toBeNull();
  expect(within(rows[2]!).getByRole('button', { name: 'Retry refund' })).toBeTruthy();
  expect(within(rows[2]!).getByText(/no longer tried/)).toBeTruthy();
});

/** Answers the list with `payments`, and each refund with the next of `refunds`. */
function answers(list: Record<string, unknown>, ...refunds: readonly unknown[]) {
  const left = [...refunds];
  call.mockImplementation((name) => {
    if (name === 'getOnlinePaymentAttempts') return Promise.resolve(list) as never;
    const next = left.shift();
    return (next instanceof Error ? Promise.reject(next) : Promise.resolve(next)) as never;
  });
}
const refundsSent = () =>
  call.mock.calls
    .filter(([name]) => name === 'refundOnlineInvoicePayment')
    .map(([, payload]) => payload as Record<string, unknown>);

it('sends the same refund again with the same key, and a new one with another', async () => {
  state.may = new Set(['payment:view', 'payment:edit']);
  const done = { payment_id: 'r-1', provider_refund_id: 're_1', amount: 40, currency: 'EGP' };
  answers(
    { payments: [attempt] },
    new ErpApiError('Card refund PAY-9 is not finished.', 409),
    done,
    new ErpApiError('The card refund was not made: Stripe refused the refund.', 422),
    done,
  );
  show();
  const open = async () => {
    fireEvent.click(await screen.findByRole('button', { name: 'Refund to card' }));
    fireEvent.change(screen.getByLabelText('Amount (EGP)'), { target: { value: '40' } });
    fireEvent.change(screen.getByLabelText('Reason'), { target: { value: 'Damaged' } });
  };
  const send = async (sent: number) => {
    fireEvent.click(screen.getByRole('button', { name: 'Send card refund' }));
    await waitFor(() => expect(refundsSent()).toHaveLength(sent));
  };
  await open();
  await send(1);
  await screen.findByText('Card refund PAY-9 is not finished.');
  // Closing the form and changing the reason do not make it another refund.
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
  await open();
  fireEvent.change(screen.getByLabelText('Reason'), { target: { value: 'Damaged box' } });
  await send(2);
  await waitFor(() => expect(screen.queryByLabelText('Reason')).toBeNull());
  await open();
  await send(3);
  await screen.findByText(/Stripe refused the refund/);
  await send(4);
  const keys = refundsSent().map((payload) => payload['idempotency_key']);
  expect(keys[0]).toBeTruthy();
  expect(keys[1]).toBe(keys[0]);
  expect(new Set(keys).size).toBe(3);
});

it('finishes a card refund that stopped half way, though nothing is left to refund', async () => {
  state.may = new Set(['payment:view', 'payment:edit']);
  answers(
    {
      payments: [{ ...attempt, status: 'refunded', refunded: '114' }],
      unfinished_refund: {
        payment_id: 'r-1',
        payment_number: 'PAY-9',
        amount: 114,
        currency: 'EGP',
      },
    },
    { payment_id: 'r-1', provider_refund_id: 're_1', amount: 114, currency: 'EGP' },
  );
  show();
  expect(await screen.findByText(/Card refund PAY-9 of .*114\.00 is not finished/)).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Refund to card' })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Finish refund' }));
  await waitFor(() => expect(refundsSent()).toHaveLength(1));
  expect(refundsSent()[0]).toMatchObject({ invoice_id: 'inv-1', amount: 114 });
});
