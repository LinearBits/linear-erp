// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { localIsoDay } from '@erp/kit/days';
import type { RefundableCredit, RefundSide } from '@erp/kit/refundCredit';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { RefundCreditSheet } from './RefundCreditSheet';

const toast = vi.hoisted(() => vi.fn());
const accounts = vi.hoisted(() => ({
  data: {
    items: [
      { id: 'acc-1', account_code: '1010', account_name: 'Bank Account' },
      { id: 'acc-2', account_code: '1000', account_name: 'Cash on Hand' },
    ],
  } as { items: Record<string, unknown>[] } | undefined,
  error: null as string | null,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: accounts.data, error: accounts.error }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
}));

const CREDIT: RefundableCredit = {
  side: 'receivable',
  party_id: 'cust-1',
  base_currency: 'USD',
  currencies: [
    {
      currency: 'USD',
      available: 150,
      sources: [
        { kind: 'credit_note', id: 'cn-1', number: 'CN-1', date: '2026-01-15', available: 100 },
        { kind: 'payment', id: 'pay-1', number: 'PAY-1', date: '2026-02-01', available: 50 },
      ],
    },
    {
      currency: 'EUR',
      available: 40,
      sources: [{ kind: 'credit_note', id: 'cn-2', number: 'CN-2', available: 40 }],
    },
  ],
};

function sheet(side: RefundSide = 'receivable', credit: RefundableCredit = CREDIT) {
  const onClose = vi.fn();
  const onRefunded = vi.fn();
  render(
    <RefundCreditSheet
      side={side}
      partyId="cust-1"
      credit={credit}
      onClose={onClose}
      onRefunded={onRefunded}
    />,
  );
  return { onClose, onRefunded };
}

afterEach(() => {
  cleanup();
  toast.mockReset();
  vi.mocked(callErpFunction).mockReset();
  vi.mocked(invalidateErpResources).mockReset();
  accounts.data = {
    items: [
      { id: 'acc-1', account_code: '1010', account_name: 'Bank Account' },
      { id: 'acc-2', account_code: '1000', account_name: 'Cash on Hand' },
    ],
  };
  accounts.error = null;
});

describe('RefundCreditSheet', () => {
  it('starts at the whole credit and shows the credits it uses, oldest first', () => {
    sheet();
    expect((screen.getByLabelText(/^Amount/) as HTMLInputElement).value).toBe('150.00');
    expect(screen.getByText(/has \$150\.00 of credit/)).toBeTruthy();
    const plan = screen.getByRole('list', { name: 'Credits this refund uses' });
    expect([...plan.querySelectorAll('li')].map((li) => li.textContent)).toEqual([
      'Credit note · CN-1 · 2026-01-15$100.00',
      'Unapplied payment · PAY-1 · 2026-02-01$50.00',
    ]);
    fireEvent.change(screen.getByLabelText(/^Amount/), { target: { value: '120' } });
    expect(plan.querySelectorAll('li')[1]?.textContent).toBe(
      'Unapplied payment · PAY-1 · 2026-02-01$20.00 of $50.00',
    );
  });

  it('pages a large allocation without changing the amount or skipping the last partial payment', async () => {
    const sources = Array.from({ length: 501 }, (_, i) => ({
      kind: 'payment' as const,
      id: `payment-${i + 1}`,
      number: `PAY-${i + 1}`,
      available: 0.03,
    }));
    sheet('receivable', {
      ...CREDIT,
      currencies: [{ currency: 'USD', available: 15.03, sources }],
    });
    const list = screen.getByRole('list', { name: 'Credits this refund uses' });
    const amount = screen.getByLabelText(/^Amount/);
    expect(list.children).toHaveLength(10);
    fireEvent.click(screen.getByRole('button', { name: 'Next credit page' }));
    expect(list.firstElementChild?.textContent).toContain('PAY-11');
    fireEvent.change(amount, { target: { value: '15.01' } });
    expect(list.firstElementChild?.textContent).toContain('PAY-1$0.03');
    fireEvent.change(screen.getByLabelText('Jump to page'), { target: { value: '50' } });
    expect(list.children).toHaveLength(1);
    expect(screen.getByText('Credit 501 of 501')).toBeTruthy();
    expect(list.textContent).toContain('PAY-501$0.01 of $0.03');
    fireEvent.change(screen.getByLabelText(/^Paid from/), { target: { value: 'acc-1' } });
    expect(list.textContent).toContain('PAY-501');
    expect(callErpFunction).not.toHaveBeenCalled();
    vi.mocked(callErpFunction).mockResolvedValue({
      payment_id: 'refund',
      currency: 'USD',
      amount: 15.01,
    });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Record refund' }));
    });
    expect(callErpFunction).toHaveBeenCalledExactlyOnceWith(
      'refundCredit',
      expect.objectContaining({ amount: 15.01, payment_account_id: 'acc-1' }),
    );
  });

  it('refuses more than the credit on the amount field', () => {
    sheet();
    const amount = screen.getByLabelText(/^Amount/);
    fireEvent.change(amount, { target: { value: '150.01' } });
    fireEvent.change(screen.getByLabelText(/^Paid from/), { target: { value: 'acc-1' } });
    fireEvent.click(screen.getByRole('button', { name: 'Record refund' }));
    expect(amount.getAttribute('aria-invalid')).toBe('true');
    expect(
      screen.getByText('The amount is more than the customer’s credit. Lower it.'),
    ).toBeTruthy();
    expect(document.activeElement).toBe(amount);
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('asks for the account the money is paid from', () => {
    sheet();
    fireEvent.click(screen.getByRole('button', { name: 'Record refund' }));
    expect(
      screen.getByText('Choose the cash or bank account the money is paid from.'),
    ).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('records the refund with a retry key and refreshes what it changes', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({
      payment_id: 'pay-r1',
      amount: 120,
      currency: 'USD',
    });
    const { onClose, onRefunded } = sheet();
    fireEvent.change(screen.getByLabelText(/^Amount/), { target: { value: '120' } });
    fireEvent.change(screen.getByLabelText(/^Paid from/), { target: { value: 'acc-1' } });
    fireEvent.click(screen.getByRole('button', { name: /Next: Details & Notes/ }));
    fireEvent.change(screen.getByLabelText(/^Reference/), { target: { value: 'TRF-1' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Record refund' }));
    });
    expect(callErpFunction).toHaveBeenCalledWith('refundCredit', {
      side: 'receivable',
      party_id: 'cust-1',
      amount: 120,
      currency: 'USD',
      payment_account_id: 'acc-1',
      date: localIsoDay(),
      reference: 'TRF-1',
      idempotency_key: expect.any(String),
    });
    expect(invalidateErpResources).toHaveBeenCalledWith('finance:refundable-credit:');
    expect(invalidateErpResources).toHaveBeenCalledWith('customers:statement:');
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:Payment:');
    expect(toast).toHaveBeenCalledWith('Refunded $120.00 to the customer', 'success');
    expect(onRefunded).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('sends a retry after a lost answer with the same key, and shows the server’s message', async () => {
    vi.mocked(callErpFunction)
      .mockRejectedValueOnce(Object.assign(new Error('Network error'), { status: 0 }))
      .mockRejectedValueOnce(
        Object.assign(new Error('This customer has no USD credit to refund.'), { status: 400 }),
      );
    const { onClose } = sheet();
    fireEvent.change(screen.getByLabelText(/^Paid from/), { target: { value: 'acc-1' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Record refund' }));
    });
    expect(screen.getByText('Network error')).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Record refund' }));
    });
    const keys = vi
      .mocked(callErpFunction)
      .mock.calls.map((call) => (call[1] as { idempotency_key: string }).idempotency_key);
    expect(keys[0]).toBe(keys[1]);
    expect(screen.getByText('This customer has no USD credit to refund.')).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
  });

  it('refunds each currency on its own', () => {
    sheet();
    fireEvent.click(screen.getByRole('radio', { name: /EUR/ }));
    expect((screen.getByLabelText(/^Amount/) as HTMLInputElement).value).toBe('40.00');
    expect(screen.getByText(/At most €40\.00/)).toBeTruthy();
  });

  it('names the account the supplier paid into', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({ payment_id: 'p', amount: 40, currency: 'EUR' });
    sheet('payable', { currencies: [CREDIT.currencies![1]!] });
    expect(screen.queryByLabelText(/^Currency/)).toBeNull();
    expect(screen.getByText(/The supplier owes back €40\.00/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/^Paid into/), { target: { value: 'acc-2' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Record refund' }));
    });
    expect(callErpFunction).toHaveBeenCalledWith(
      'refundCredit',
      expect.objectContaining({ side: 'payable', currency: 'EUR', payment_account_id: 'acc-2' }),
    );
    expect(toast).toHaveBeenCalledWith('Recorded €40.00 refunded by the supplier', 'success');
  });

  it('announces when a supplier refund is routed for payment approval', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({
      payment_id: 'p-pending',
      payment_number: 'PAY-10',
      status: 'pending',
      approval_id: 'ap-1',
      amount: 40,
      currency: 'EUR',
      remaining: 40,
    });
    const { onClose, onRefunded } = sheet('payable', { currencies: [CREDIT.currencies![1]!] });
    fireEvent.change(screen.getByLabelText(/^Paid into/), { target: { value: 'acc-2' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Record refund' }));
    });
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:Payment:');
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:ApprovalWorkflow:');
    expect(toast).toHaveBeenCalledWith('Sent €40.00 supplier refund for approval', 'success');
    expect(onRefunded).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('says how much is already in refunds waiting for approval', () => {
    sheet('receivable', {
      ...CREDIT,
      currencies: [{ ...CREDIT.currencies[0]!, awaiting_approval: 45 }],
    });
    expect(
      screen.getByText(
        'Refunds of $45.00 are waiting for approval and will use this credit when approved.',
      ),
    ).toBeTruthy();
  });

  it('says nothing of approvals when no refund waits', () => {
    sheet();
    expect(screen.queryByText(/waiting for approval/)).toBeNull();
  });

  it('says when there is no cash or bank account to pay from', () => {
    accounts.data = { items: [] };
    sheet();
    expect(screen.getByRole('option', { name: 'No active cash or bank accounts' })).toBeTruthy();
    expect(
      screen.getByText('Add an active cash or bank account to the chart of accounts, then refund.'),
    ).toBeTruthy();
  });

  it('says when the accounts did not load', () => {
    accounts.data = undefined;
    accounts.error = 'boom';
    sheet();
    expect(
      screen.getByRole('option', { name: "Couldn't load accounts. Close and try again." }),
    ).toBeTruthy();
  });
});
