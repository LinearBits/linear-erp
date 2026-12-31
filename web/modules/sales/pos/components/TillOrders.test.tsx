// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { OrderDeposits } from '@erp/kit/deposits';
import { ErpApiError } from '@erp-platform/api/http';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import type { CartLine } from '../lib/cart';
import type { TillOrder } from '../lib/tillOrders';
import { LayawaySheet } from './LayawaySheet';
import { TillOrdersSheet } from './TillOrdersSheet';

const mocks = vi.hoisted(() => ({ call: vi.fn(), denied: new Set<string>(), print: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  listEntities: vi.fn().mockResolvedValue({ items: [], total: 0 }),
  getEntity: vi.fn().mockResolvedValue({ id: 'c', name: 'The Lamp Shop' }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCompany: () => ({ id: 'c', name: 'The Lamp Shop' }),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/printFrame', () => ({ printHtml: mocks.print }));
vi.mock('./ManagerApproval', () => ({
  ManagerApproval: ({
    need,
    onApproved,
  }: {
    need: { title: string; amount: number };
    onApproved: (token: string) => void;
  }) => (
    <button type="button" tabIndex={0} onClick={() => onApproved('boss-token')}>
      {`${need.title} ${need.amount}`}
    </button>
  ),
}));

const SESSION = {
  id: 's-1',
  register_id: 'r-1',
  register_name: 'Till 1',
  cashier_name: 'Sara',
} as const;
const ACCEPTED = { cash: true, card: true, bankTransfer: true };

const order = (extra: Partial<OrderDeposits> = {}): OrderDeposits => ({
  sales_order_id: 'so-1',
  number: 'SO-9',
  status: 'confirmed',
  customer_id: 'c-1',
  customer_name: 'Mona',
  currency: 'USD',
  total: 100,
  invoiced: 0,
  paid: 0,
  held: 20,
  awaiting_refund: 0,
  left_to_pay: 80,
  asked: 20,
  asked_left: 0,
  can_take: true,
  deposits: [
    {
      id: 'd-1',
      number: 'PAY-1',
      status: 'held',
      paid_on: '2026-12-20',
      payment_method: 'cash',
      amount: 20,
      held: 20,
      uses: [],
    },
  ],
  layaway: { state: 'open', collect_by: '2099-01-22', late: false, keep_percent: 0 },
  ...extra,
});
let shown: TillOrder;
const LINE = {
  line: 0,
  product_id: 'lamp',
  name: 'Lamp',
  quantity: 4,
  unit_price: 25,
  total: 100,
  to_collect: 4,
} as const;
const answers: Record<string, unknown> = {};

const calls = (name: string) => mocks.call.mock.calls.filter(([called]) => called === name);
const button = (name: string | RegExp) => screen.getByRole('button', { name });
const type = (label: RegExp | string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

beforeEach(() => {
  resetErpResourcesForTests();
  mocks.print.mockReturnValue(true);
  shown = { order: order(), lines: [LINE], warehouse_id: 'w-1' };
  for (const key of Object.keys(answers)) delete answers[key];
  answers['findTillOrders'] = {
    items: [
      {
        document: 'order',
        id: 'so-1',
        number: 'SO-9',
        status: 'confirmed',
        customer_name: 'Mona',
        currency: 'USD',
        total: 100,
        paid: 20,
        left_to_pay: 80,
        collect_by: '2026-01-02',
        late: true,
      },
    ],
    has_more: false,
    layaway_on: true,
  };
  mocks.call.mockImplementation((name: string) => {
    const answer = name === 'getTillOrder' ? shown : answers[name];
    return answer instanceof Error ? Promise.reject(answer) : Promise.resolve(answer ?? {});
  });
});
afterEach(() => {
  cleanup();
  mocks.denied.clear();
  vi.clearAllMocks();
});

const openSheet = (props: Partial<Parameters<typeof TillOrdersSheet>[0]> = {}) =>
  render(
    <TillOrdersSheet session={SESSION} accepted={ACCEPTED} online onClose={vi.fn()} {...props} />,
  );
const onOrder = async () => {
  openSheet({ start: { document: 'order', id: 'so-1' } });
  await screen.findByText('Left to pay');
};

describe('orders at the till', () => {
  it('shows paid layaways and late pickups separately, with a warning about incomplete results', async () => {
    const rows = (answers['findTillOrders'] as { items: Record<string, unknown>[] }).items;
    answers['findTillOrders'] = {
      items: [
        ...rows,
        {
          ...rows[0],
          id: 'so-2',
          number: 'SO-10',
          customer_name: 'Sara',
          left_to_pay: 0,
          late: false,
        },
      ],
      has_more: true,
      layaway_on: true,
    };
    openSheet();
    fireEvent.click(await screen.findByRole('button', { name: /Paid layaways/ }));
    expect(screen.getByText('SO-10')).toBeTruthy();
    expect(screen.queryByText('SO-9')).toBeNull();
    fireEvent.click(button(/Past collection date/));
    expect(screen.getByText('SO-9')).toBeTruthy();
    expect(screen.queryByText('SO-10')).toBeNull();
    expect(screen.getByText(/Filters count only the orders loaded here/)).toBeTruthy();
    fireEvent.click(button('Clear filters'));
    expect(screen.getByText('SO-10')).toBeTruthy();
  });

  it('queries the server for layaways and refreshes a repeated search', async () => {
    openSheet();
    fireEvent.click(await screen.findByRole('switch', { name: 'Layaways only' }));
    await waitFor(() =>
      expect(calls('findTillOrders').at(-1)?.[1]).toEqual({
        register_id: 'r-1',
        layaways: true,
      }),
    );
    type(/Customer name, phone/, 'Mona');
    fireEvent.click(button('Find'));
    await screen.findByText('SO-9');
    const count = calls('findTillOrders').length;
    fireEvent.click(button('Find'));
    await waitFor(() => expect(calls('findTillOrders')).toHaveLength(count + 1));
    expect(calls('findTillOrders').at(-1)?.[1]).toEqual({
      register_id: 'r-1',
      layaways: true,
      query: 'Mona',
    });
    fireEvent.click(button('Clear filters'));
    expect((screen.getByLabelText(/Customer name, phone/) as HTMLInputElement).value).toBe('');
  });

  it('finds one by its customer and takes a payment for it, once for a lost answer', async () => {
    openSheet();
    expect(await screen.findByText(/Late since/)).toBeTruthy();
    type(/Customer name, phone/, ' Mona ');
    fireEvent.click(button('Find'));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith(
        'findTillOrders',
        { register_id: 'r-1', query: 'Mona' },
        expect.anything(),
      ),
    );
    fireEvent.click(await screen.findByRole('button', { name: /Mona/ }));
    fireEvent.click(await screen.findByRole('button', { name: 'Take payment' }));
    expect((screen.getByLabelText(/Amount/) as HTMLInputElement).value).toBe('80.00');
    type(/Amount/, '90');
    fireEvent.click(button('Take payment'));
    expect(await screen.findByText('At most $80.00.')).toBeTruthy();
    type(/Amount/, '30');
    fireEvent.click(
      within(screen.getByRole('radiogroup', { name: 'How it is paid' })).getByRole('radio', {
        name: 'Bank transfer',
      }),
    );
    fireEvent.click(button('Take payment'));
    expect(await screen.findByText(/Enter the number on the transfer/)).toBeTruthy();
    type(/check number/, 'TRX-5');
    answers['takeOrderDeposit'] = new Error('Network down');
    fireEvent.click(button('Take payment'));
    expect(await screen.findByText('Network down')).toBeTruthy();
    answers['takeOrderDeposit'] = { deposit: { id: 'd-2' } };
    fireEvent.click(button('Take payment'));
    expect(await screen.findByText('$30.00 taken.')).toBeTruthy();
    const [lost, sent] = calls('takeOrderDeposit').map(([, payload]) => payload);
    expect(sent).toEqual({
      register_id: 'r-1',
      session_id: 's-1',
      sales_order_id: 'so-1',
      payment_method: 'bank_transfer',
      reference: 'TRX-5',
      amount: 30,
      idempotency_key: lost.idempotency_key,
    });
    fireEvent.click(button('Print a slip'));
    await waitFor(() => expect(mocks.print).toHaveBeenCalled());
    expect(mocks.print.mock.calls[0]?.[0]).toContain('Paid now (Bank transfer)');
  });

  it('asks for a connection, and offers no money to somebody who may not take it', async () => {
    openSheet({ online: false });
    expect(screen.getByText(/need a connection/)).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    cleanup();
    mocks.denied.add('payment:create');
    await onOrder();
    expect(screen.queryByRole('button', { name: 'Take payment' })).toBeNull();
  });

  it('says why there is nothing to list, and lets a failed list be read again', async () => {
    answers['findTillOrders'] = new Error('The server did not answer');
    openSheet();
    const again = await screen.findByRole('button', { name: /again/i });
    answers['findTillOrders'] = { items: [], has_more: false, layaway_on: false };
    fireEvent.click(again);
    expect(await screen.findByText('Nothing is waiting')).toBeTruthy();
  });

  it('keeps the orders on screen when reading them again fails', async () => {
    openSheet();
    await screen.findByRole('button', { name: /Mona/ });
    answers['findTillOrders'] = new Error('The server did not answer');
    act(() => invalidateErpResources('pos:till-orders:'));
    expect(await screen.findByText(/latest orders. The server did not answer/)).toBeTruthy();
    expect(screen.getByRole('button', { name: /Mona/ })).toBeTruthy();
  });

  it('cancels goods set aside with the manager’s approval, keeping what was agreed', async () => {
    shown = {
      ...shown,
      order: order({
        layaway: { state: 'open', collect_by: '2099-01-22', late: false, keep_percent: 25 },
      }),
    };
    await onOrder();
    fireEvent.click(button('Cancel this layaway'));
    expect(screen.getByText(/the shop keeps \$5.00 \(25%/)).toBeTruthy();
    fireEvent.click(button('Cancel and pay back $15.00'));
    expect(await screen.findByText('Say why it is cancelled.')).toBeTruthy();
    type(/Reason/, 'Moved away');
    answers['cancelLayaway'] = new ErpApiError(
      'a manager must approve this refund',
      403,
      undefined,
      {
        reason: 'approval_required',
        approval_action: 'refund_deposit',
        resource_id: 'so-1',
        amount: 15,
      },
    );
    fireEvent.click(button('Cancel and pay back $15.00'));
    const approve = await screen.findByRole('button', { name: 'Money paid ahead goes back 15' });
    answers['cancelLayaway'] = {};
    fireEvent.click(approve);
    expect(
      await screen.findByText('Cancelled. The goods are back on sale. $15.00 paid back.'),
    ).toBeTruthy();
    const [asked, approved] = calls('cancelLayaway').map(([, payload]) => payload);
    expect(asked.approval_token).toBeUndefined();
    expect(approved).toEqual({ ...asked, approval_token: 'boss-token' });
    expect(approved).toMatchObject({ payment_method: 'cash', reason: 'Moved away' });
  });

  it('hands goods over once they are paid for and the buyer’s age was checked', async () => {
    shown = {
      ...shown,
      order: order({ held: 100, left_to_pay: 0, can_take: false }),
      lines: [{ ...LINE, min_age: 18 }],
    };
    await onOrder();
    fireEvent.click(button('Hand over the goods'));
    fireEvent.click(button('Hand over'));
    expect(await screen.findByText(/Check the buyer's ID first/)).toBeTruthy();
    expect(calls('collectLayaway')).toHaveLength(0);
    fireEvent.click(screen.getByLabelText('I checked the buyer is 18 or older'));
    answers['collectLayaway'] = { invoice_number: 'INV-3' };
    fireEvent.click(button('Hand over'));
    expect(await screen.findByText('Handed over. The invoice is INV-3.')).toBeTruthy();
    expect(calls('collectLayaway')[0]?.[1]).toEqual({
      register_id: 'r-1',
      session_id: 's-1',
      sales_order_id: 'so-1',
      verified_age: 18,
    });
  });

  it('asks which serial numbers leave before handing over', async () => {
    shown = {
      ...shown,
      order: order({ held: 100, left_to_pay: 0, can_take: false }),
      lines: [{ ...LINE, quantity: 1, to_collect: 1, tracks: 'serial' }],
    };
    answers['listSellableTracking'] = {
      tracks_serials: true,
      serials: ['SN-1', 'SN-2'],
      serial_count: 2,
    };
    await onOrder();
    fireEvent.click(button('Hand over the goods'));
    fireEvent.click(button('Hand over'));
    expect(await screen.findByText('Serial numbers of Lamp')).toBeTruthy();
    expect(calls('collectLayaway')).toHaveLength(0);
  });

  it('pays a deposit back from an ordinary order and leaves it open', async () => {
    shown = { ...shown, order: { ...order(), layaway: undefined } as unknown as OrderDeposits };
    await onOrder();
    expect(screen.queryByRole('button', { name: 'Cancel this layaway' })).toBeNull();
    fireEvent.click(button('Pay money back'));
    type(/Amount/, '5');
    type(/Reason/, 'Ordered less');
    fireEvent.click(button('Pay back'));
    expect(await screen.findByText('$5.00 paid back.')).toBeTruthy();
    expect(calls('refundOrderDeposit')[0]?.[1]).toMatchObject({
      amount: 5,
      sales_order_id: 'so-1',
      register_id: 'r-1',
    });
  });
});

describe('setting goods aside', () => {
  const LAMP: CartLine = { key: 'lamp:', productId: 'lamp', name: 'Lamp', quantity: 4, tax: null };
  const onDone = vi.fn();
  const setAside = (problem: string | null = null, accepted = ACCEPTED) =>
    render(
      <LayawaySheet
        session={SESSION}
        lines={[LAMP]}
        customerId="c-1"
        customerName="Mona"
        accepted={accepted}
        promotions
        problem={problem}
        onClose={vi.fn()}
        onDone={onDone}
      />,
    );

  const quote = {
    currency: 'USD',
    lines: [LINE],
    tax: 0,
    total: 100,
    first_payment: 20,
    collect_by: '2099-01-22',
    keep_percent: 0,
  };

  it('previews the remaining balance and cancellation split for the chosen payment', async () => {
    answers['quoteLayaway'] = { ...quote, keep_percent: 25 };
    setAside();
    fireEvent.click(await screen.findByRole('button', { name: 'Pay in full' }));
    expect(screen.getByText('Remaining balance $0.00')).toBeTruthy();
    expect(screen.getByText(/keeps \$25\.00 and returns \$75\.00/)).toBeTruthy();
    fireEvent.click(button(/Minimum/));
    expect(screen.getByText('Remaining balance $80.00')).toBeTruthy();
    expect(screen.getByText(/keeps \$5\.00 and returns \$15\.00/)).toBeTruthy();
    fireEvent.click(button('Today'));
    const input = screen.getByLabelText(/collect by/) as HTMLInputElement;
    expect(input.value).toBe(input.min);
    fireEvent.click(button('Latest allowed date'));
    expect(input.value).toBe(quote.collect_by);
  });

  it('does not send a fabricated cash payment when no tender is enabled', async () => {
    answers['quoteLayaway'] = quote;
    setAside(null, { cash: false, card: false, bankTransfer: false });
    expect(await screen.findByText(/No payment method is available/)).toBeTruthy();
    fireEvent.click(button('Set aside and take payment'));
    expect(calls('createLayaway')).toHaveLength(0);
  });

  it('takes at least the first payment for the server’s own total', async () => {
    answers['quoteLayaway'] = quote;
    setAside();
    expect(await screen.findByText(/Promotions are not taken off/)).toBeTruthy();
    expect(screen.getByText(/everything paid goes back/)).toBeTruthy();
    type(/First payment/, '10');
    fireEvent.click(button('Set aside and take payment'));
    expect(await screen.findByText('The first payment is at least $20.00.')).toBeTruthy();
    type(/First payment/, '20');
    type(/collect by/, '2099-02-01');
    fireEvent.click(button('Set aside and take payment'));
    expect(await screen.findByText(/Choose a day from today/)).toBeTruthy();
    type(/collect by/, '2099-01-10');
    answers['createLayaway'] = { order: { sales_order_id: 'so-2' }, deposit: { id: 'd-9' } };
    fireEvent.click(button('Set aside and take payment'));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith({ id: 'so-2', depositId: 'd-9' }));
    expect(calls('createLayaway')[0]?.[1]).toEqual({
      register_id: 'r-1',
      session_id: 's-1',
      customer_id: 'c-1',
      lines: [{ product_id: 'lamp', quantity: 4 }],
      total: 100,
      collect_by: '2099-01-10',
      amount: 20,
      payment_method: 'cash',
      idempotency_key: expect.any(String),
    });
  });

  it('says what stands in the way, and why the server refuses', async () => {
    setAside('Choose the customer the goods are for, then set them aside.');
    expect(screen.getByText(/Choose the customer/)).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    cleanup();
    answers['quoteLayaway'] = new Error('This customer is blocked.');
    setAside();
    expect(await screen.findByText(/This customer is blocked/)).toBeTruthy();
  });
});
