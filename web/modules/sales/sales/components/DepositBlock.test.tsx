// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { OrderDeposits } from '@erp/kit/deposits';
import type { ErpRecord } from '@erp/kit/entity';
import { DepositBlock } from './DepositBlock';

const { call, denied, toast, update } = vi.hoisted(() => ({
  call: vi.fn(),
  denied: new Set<string>(),
  toast: vi.fn(),
  update: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: call,
  updateEntity: update,
  listEntities: vi.fn(),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data:
      key === 'entity:Account:deposit-income'
        ? { items: [{ id: 'inc', account_code: '4900', account_name: 'Other income' }] }
        : { items: [{ id: 'bank', account_code: '1010', account_name: 'Bank' }] },
    error: null,
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !denied.has(permission),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
}));

const RECORD: ErpRecord = { id: 'so-1', status: 'confirmed', total: 100, updated_at: 'v1' };
const DATA: OrderDeposits = {
  sales_order_id: 'so-1',
  number: 'SO-1',
  status: 'confirmed',
  customer_id: 'c-1',
  customer_name: 'Acme',
  currency: 'USD',
  total: 100,
  invoiced: 40,
  paid: 40,
  held: 20,
  awaiting_refund: 5,
  left_to_pay: 40,
  asked: 70,
  asked_percent: 70,
  asked_left: 10,
  can_take: true,
  deposits: [
    {
      id: 'd-1',
      number: 'PAY-7',
      status: 'held',
      paid_on: '2026-12-20',
      payment_method: 'bank_transfer',
      reference: 'TRX-1',
      amount: 70,
      held: 20,
      uses: [
        { id: 'u-1', kind: 'applied', amount: 40, day: '2026-12-21', invoice_number: 'INV-3' },
        {
          id: 'u-2',
          kind: 'kept',
          amount: 10,
          day: '2026-12-21',
          reason: 'Cutting',
          account_name: 'Other income',
        },
      ],
    },
    {
      id: 'd-2',
      number: 'PAY-8',
      status: 'voided',
      paid_on: '2026-12-20',
      payment_method: 'cash',
      amount: 9,
      held: 0,
      uses: [],
    },
  ],
};

function show(data: Partial<OrderDeposits> = {}, record: ErpRecord = RECORD) {
  render(
    <DepositBlock
      document="order"
      record={record}
      read={
        {
          data: { ...DATA, ...data },
          error: null,
          loading: false,
          reload: vi.fn(),
        } as unknown as Parameters<typeof DepositBlock>[0]['read']
      }
    />,
  );
}

beforeEach(() => {
  call.mockResolvedValue({ release: { status: 'completed' } });
  update.mockResolvedValue({});
});
afterEach(() => {
  cleanup();
  denied.clear();
  vi.clearAllMocks();
});

const button = (name: string) => screen.getByRole('button', { name });
const type = (label: RegExp | string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

describe('the deposit of an order', () => {
  it('shows what is asked, held, used and left, and leaves out a voided one', () => {
    show();
    const text = document.body.textContent ?? '';
    for (const part of ['70% · $70.00', 'Held$20.00', 'Left to pay$40.00', 'PAY-7', 'TRX-1'])
      expect(text).toContain(part);
    expect(text).toContain('$40.00 used on invoice INV-3');
    expect(text).toContain('$10.00 kept: Cutting');
    expect(text).not.toContain('PAY-8');
  });

  it('takes a deposit, starting from the rest of what was asked', async () => {
    show();
    fireEvent.click(button('Take deposit'));
    expect((screen.getByLabelText(/Amount/) as HTMLInputElement).value).toBe('10.00');
    type(/Amount/, '50');
    fireEvent.click(button('Record deposit'));
    expect(screen.getByText('At most $40.00.')).toBeTruthy();
    expect(call).not.toHaveBeenCalled();
    type(/Amount/, '25');
    fireEvent.click(button('Record deposit'));
    await waitFor(() => expect(toast).toHaveBeenCalledWith('Took $25.00 for SO-1', 'success'));
    expect(call).toHaveBeenCalledWith(
      'takeOrderDeposit',
      expect.objectContaining({
        sales_order_id: 'so-1',
        amount: 25,
        payment_method: 'bank_transfer',
        idempotency_key: expect.any(String),
      }),
    );
  });

  it('sends the same key again after an answer was lost', async () => {
    call.mockRejectedValueOnce(new Error('Network down'));
    show();
    fireEvent.click(button('Take deposit'));
    fireEvent.click(button('Record deposit'));
    expect(await screen.findByText('Network down')).toBeTruthy();
    fireEvent.click(button('Record deposit'));
    await waitFor(() => expect(call).toHaveBeenCalledTimes(2));
    expect(call.mock.calls[1]?.[1].idempotency_key).toBe(call.mock.calls[0]?.[1].idempotency_key);
  });

  it('refunds at most what is not already waiting to be refunded', async () => {
    show();
    fireEvent.click(button('Refund'));
    expect((screen.getByLabelText(/Amount/) as HTMLInputElement).value).toBe('15.00');
    fireEvent.click(button('Record refund'));
    expect(
      screen.getByText('Choose the cash or bank account the money is paid from.'),
    ).toBeTruthy();
    type(/Paid from/, 'bank');
    call.mockResolvedValue({ release: { status: 'pending' } });
    fireEvent.click(button('Record refund'));
    await waitFor(() =>
      expect(toast).toHaveBeenCalledWith('Sent the $15.00 refund for approval', 'success'),
    );
    expect(call).toHaveBeenCalledWith(
      'refundOrderDeposit',
      expect.objectContaining({ amount: 15, payment_account_id: 'bank' }),
    );
  });

  it('keeps it only for a reason and on an income account, and can undo it', async () => {
    show();
    fireEvent.click(button('Keep'));
    type(/Income account/, 'inc');
    fireEvent.click(button('Keep it'));
    expect(screen.getByText('Say why the deposit is kept.')).toBeTruthy();
    type(/Reason/, 'Made to size');
    fireEvent.click(button('Keep it'));
    await waitFor(() => expect(toast).toHaveBeenCalledWith('Kept $15.00', 'success'));
    expect(call).toHaveBeenCalledWith(
      'keepOrderDeposit',
      expect.objectContaining({ account_id: 'inc', reason: 'Made to size' }),
    );
    fireEvent.click(button('Undo keeping $10.00'));
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Hold it again' }),
    );
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith('returnKeptDeposit', {
        sales_order_id: 'so-1',
        use_id: 'u-2',
      }),
    );
  });

  it('puts a deposit on an invoice left unpaid, and offers it only then', async () => {
    show();
    expect(screen.queryByRole('button', { name: 'Use on its invoices' })).toBeNull();
    cleanup();
    show({ paid: 0 });
    fireEvent.click(button('Use on its invoices'));
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith(
        'applyOrderDeposits',
        { sales_order_id: 'so-1' },
        undefined,
        expect.objectContaining({ idempotencyKey: expect.any(String) }),
      ),
    );
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('unpaid invoices'), 'success');
  });

  it('says the goods are set aside at the till, and until when', () => {
    show({ layaway: { state: 'open', collect_by: '2026-12-30', late: true, keep_percent: 0 } });
    expect(document.body.textContent).toMatch(/Goods set aside at the tillUntil .*late/);
  });

  it('gives the customer more time, and says why the server refuses a day', async () => {
    const layaway = { state: 'open', collect_by: '2026-12-30', late: false, keep_percent: 0 };
    show({ layaway });
    fireEvent.click(button('Change the last day'));
    type(/Collect by/, '');
    fireEvent.click(button('Save'));
    expect(screen.getByText('Choose the last day to collect.')).toBeTruthy();
    expect(call).not.toHaveBeenCalled();
    call.mockRejectedValueOnce(new Error('The last day to collect is today or later.'));
    type(/Collect by/, '2020-01-01');
    fireEvent.click(button('Save'));
    expect(await screen.findByText('The last day to collect is today or later.')).toBeTruthy();
    type(/Collect by/, '2027-02-10');
    fireEvent.click(button('Save'));
    await waitFor(() => expect(toast).toHaveBeenCalledTimes(1));
    expect(call).toHaveBeenLastCalledWith('changeLayawayDate', {
      sales_order_id: 'so-1',
      collect_by: '2027-02-10',
    });
    cleanup();
    denied.add('sales_orders:edit');
    show({ layaway });
    expect(screen.queryByRole('button', { name: 'Change the last day' })).toBeNull();
    cleanup();
    denied.clear();
    show({ layaway: { ...layaway, state: 'collected' } });
    expect(screen.queryByRole('button', { name: 'Change the last day' })).toBeNull();
  });

  it('asks for an amount instead of a share', async () => {
    show();
    fireEvent.click(button('Change'));
    fireEvent.click(button('Amount'));
    type(/^Amount/, '45');
    fireEvent.click(button('Save'));
    await waitFor(() =>
      expect(update).toHaveBeenCalledWith(
        'SalesOrder',
        'so-1',
        { deposit_percent: null, deposit_amount: 45 },
        'v1',
      ),
    );
  });

  it('offers a reader nothing, and says why no deposit can be taken', () => {
    denied.add('payment:create');
    denied.add('sales_orders:edit');
    show();
    // Only the section's own fold is left to press.
    expect(screen.getAllByRole('button').map((b) => b.textContent)).toEqual(['Deposit']);
    cleanup();
    denied.clear();
    show(
      {
        can_take: false,
        take_refusal: 'This sales order is cancelled.',
        held: 0,
        awaiting_refund: 0,
      },
      { ...RECORD, status: 'cancelled' },
    );
    expect(screen.getByText('This sales order is cancelled.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Take deposit' })).toBeNull();
  });
});
