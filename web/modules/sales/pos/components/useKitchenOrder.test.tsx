// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CartLine } from '../lib/cart';
import { useKitchenOrder } from './useKitchenOrder';

const api = vi.hoisted(() => ({
  toast: vi.fn(),
  fire: vi.fn(),
  settle: vi.fn(),
  invalidate: vi.fn(),
  print: vi.fn(),
  service: { data: undefined as unknown, reload: vi.fn() },
}));
vi.mock('@linearbits/sdk/ui', () => ({ useToast: () => ({ push: api.toast }) }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: api.invalidate,
  useErpResource: (key: string | null) =>
    key ? api.service : { data: undefined, reload: vi.fn() },
}));
vi.mock('../lib/hardware/kitchenTicket', async (actual) => ({
  ...(await actual<typeof import('../lib/hardware/kitchenTicket')>()),
  printKitchenTicket: api.print,
}));
vi.mock('../lib/posHospitalityApi', () => ({
  fireKitchenTicket: api.fire,
  settleKitchenTickets: api.settle,
}));

const session = { id: 'sess-1', cashier_name: 'Mona' };
const line = (key: string, quantity: number, firedQuantity?: number): CartLine => ({
  key,
  productId: key,
  name: key,
  quantity,
  tax: null,
  ...(firedQuantity !== undefined ? { firedQuantity } : {}),
});

const service = {
  serviceCharge: { pct: 12, taxed: true, orderTypes: ['dine_in'] },
  kitchenPrinters: { grill: '192.168.1.60' },
  kitchenColumns: 48,
};

function order(lines: readonly CartLine[], enabled = false) {
  const onFired = vi.fn();
  const hook = renderHook(
    (props: { lines: readonly CartLine[] }) =>
      useKitchenOrder({ enabled, session, registerId: 'r1', lines: props.lines, onFired }),
    { initialProps: { lines } },
  );
  return { ...hook, onFired };
}

beforeEach(() => {
  api.toast.mockReset();
  api.fire.mockReset();
  api.settle.mockReset();
  api.invalidate.mockReset();
  api.print.mockReset();
  api.service.data = service;
});
afterEach(cleanup);

describe('the type of an order', () => {
  it('is dine in at a table and takeaway without one, until the cashier says otherwise', () => {
    const { result } = order([line('soup', 1)], true);
    expect(result.current.orderType).toBe('takeaway');
    expect(result.current.serviceCharge).toBeNull();
    act(() => result.current.setTable({ label: 'Table 4', guestCount: 2 }));
    expect(result.current.orderType).toBe('dine_in');
    expect(result.current.serviceCharge).toEqual({ pct: 12, taxed: true });
    act(() => result.current.setOrderType('delivery'));
    expect(result.current.orderType).toBe('delivery');
    expect(result.current.serviceCharge).toBeNull();
    act(() => result.current.setTable(null));
    expect(result.current.orderType).toBe('takeaway');
    act(() => result.current.restore({ orderType: 'delivery' }));
    expect(result.current.orderType).toBe('delivery');
    act(() => result.current.restore());
    expect(result.current.orderType).toBe('takeaway');
  });

  it('is not asked, charged or printed on a till that serves no tables', async () => {
    api.fire.mockResolvedValue({ ticket: { id: 'kt-1' }, items: [] });
    const { result } = order([line('soup', 1)]);
    act(() => result.current.setTable({ label: 'Table 4', guestCount: 2 }));
    expect(result.current.orderType).toBeUndefined();
    expect(result.current.serviceCharge).toBeNull();
    await act(() => result.current.fire());
    expect(api.print).not.toHaveBeenCalled();
  });

  it('goes to the kitchen and onto its paper ticket, and a ticket that did not print is not fired again', async () => {
    const ticket = { id: 'kt-1', ticket_number: 'K-7', station: 'grill', order_type: 'delivery' };
    api.fire.mockResolvedValue({ ticket, items: [{ product_name: 'Steak', quantity: 2 }] });
    api.print.mockRejectedValue(new Error('The printer does not answer.'));
    const { result, onFired } = order([line('steak', 2)], true);
    act(() => result.current.setOrderType('delivery'));
    act(() => result.current.setStation('grill'));
    await act(() => result.current.fire());
    expect(api.fire).toHaveBeenCalledWith(
      expect.objectContaining({ orderType: 'delivery', tableLabel: 'Delivery', station: 'grill' }),
    );
    expect(api.print).toHaveBeenCalledWith(
      expect.objectContaining({
        number: 'K-7',
        station: 'grill',
        orderType: 'Delivery',
        items: [expect.objectContaining({ name: 'Steak', quantity: 2 })],
      }),
      service,
    );
    expect(onFired).toHaveBeenCalledTimes(1);
    expect(result.current.ticketIds).toEqual(['kt-1']);
    expect(api.toast).toHaveBeenCalledWith(
      expect.stringMatching(/has ticket K-7, but it did not print: .*Print it again/),
      'warn',
    );
  });

  it('says the kitchen needs a connection when the order cannot be sent', async () => {
    api.fire.mockRejectedValue(new TypeError('Failed to fetch'));
    const { result, onFired } = order([line('soup', 1)], true);
    await act(() => result.current.fire());
    expect(api.toast).toHaveBeenCalledWith(
      expect.stringMatching(/Kitchen tickets need a connection/),
      'error',
    );
    expect(onFired).not.toHaveBeenCalled();
    expect(api.print).not.toHaveBeenCalled();
  });
});

describe('useKitchenOrder', () => {
  it('fires only unfired quantities to the table and reports exactly what the ticket carried', async () => {
    api.fire.mockResolvedValue({ ticket: { id: 'kt-1', ticket_number: 'K-7' }, items: [] });
    const { result, onFired } = order([line('soup', 3, 1), line('tea', 1, 1), line('cake', 2)]);
    act(() => result.current.setTable({ id: 'tbl-4', label: 'Table 4', guestCount: 3 }));
    act(() => result.current.setStation('pastry'));
    await act(() => result.current.fire());
    expect(api.fire).toHaveBeenCalledWith(
      expect.objectContaining({
        registerId: 'r1',
        sessionId: 'sess-1',
        tableLayoutId: 'tbl-4',
        tableLabel: 'Table 4',
        guestCount: 3,
        station: 'pastry',
        firedByName: 'Mona',
        items: [
          expect.objectContaining({ product_id: 'soup', quantity: 2 }),
          expect.objectContaining({ product_id: 'cake', quantity: 2 }),
        ],
      }),
    );
    expect(onFired).toHaveBeenCalledTimes(1);
    expect([...onFired.mock.calls[0]![0]]).toEqual([
      ['soup', 2],
      ['cake', 2],
    ]);
    expect(result.current.ticketIds).toEqual(['kt-1']);
    expect(api.toast).toHaveBeenCalledWith('Sent to pastry · K-7', 'success');
  });

  it('does not call the kitchen when everything is already fired', async () => {
    const { result, onFired } = order([line('soup', 1, 1)]);
    expect(result.current.pending).toEqual([]);
    await act(() => result.current.fire());
    expect(api.fire).not.toHaveBeenCalled();
    expect(onFired).not.toHaveBeenCalled();
  });

  it('does not pin a ticket on the next order when the sale changed while it was on its way', async () => {
    let arrive: (value: unknown) => void = () => undefined;
    api.fire.mockReturnValue(new Promise((resolve) => (arrive = resolve)));
    const { result, onFired } = order([line('soup', 1)]);
    let firing: Promise<void> = Promise.resolve();
    act(() => {
      firing = result.current.fire();
    });
    act(() => result.current.restore());
    await act(async () => {
      arrive({ ticket: { id: 'kt-9' }, items: [] });
      await firing;
    });
    expect(result.current.ticketIds).toEqual([]);
    expect(onFired).not.toHaveBeenCalled();
    expect(result.current.firing).toBe(false);
  });

  it('settles the order against the sale, takes on a resumed order, and warns when settling fails', async () => {
    api.settle.mockResolvedValue({ settled_count: 1, ticket_ids: ['kt-1'] });
    const { result } = order([line('soup', 1, 1)]);
    act(() => result.current.settle('sale-0'));
    expect(api.settle).not.toHaveBeenCalled();
    expect(result.current.settlement).toBeUndefined();

    const table = { id: 'tbl-4', label: 'Table 4', guestCount: 2 };
    act(() => result.current.restore({ table, ticketIds: ['kt-1'] }));
    expect(result.current.table).toEqual(table);
    expect(result.current.settlement).toEqual({
      ticketIds: ['kt-1'],
      tableLayoutId: 'tbl-4',
      tableLabel: 'Table 4',
    });
    await act(async () => result.current.settle('sale-1'));
    expect(api.settle).toHaveBeenCalledWith({
      saleId: 'sale-1',
      ticketIds: ['kt-1'],
      tableLayoutId: 'tbl-4',
      tableLabel: 'Table 4',
    });
    expect(api.invalidate).toHaveBeenCalledWith('pos:hospitality-floor');

    api.settle.mockRejectedValue(
      new Error('the sale does not cover what the kitchen sent: Ribeye'),
    );
    await act(async () => result.current.settle('sale-2'));
    expect(api.toast).toHaveBeenCalledWith(
      expect.stringMatching(
        /kitchen tickets were not closed \(the sale does not cover what the kitchen sent: Ribeye\)/,
      ),
      'warn',
    );

    act(() => result.current.restore());
    expect(result.current.table).toBeNull();
    expect(result.current.ticketIds).toEqual([]);
  });
});
