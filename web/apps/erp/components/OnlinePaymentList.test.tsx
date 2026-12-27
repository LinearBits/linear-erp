// @vitest-environment happy-dom
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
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
