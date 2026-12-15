import { beforeEach, describe, expect, it, vi } from 'vitest';
import { previewReceipt, printReceipt } from './posApi';
import {
  createServerParkedOrder,
  deleteServerParkedOrder,
  listServerParkedOrders,
  markServerParkedOrderRecalled,
} from './posRegisterApi';

const api = vi.hoisted(() => ({
  create: vi.fn(),
  update: vi.fn(),
  call: vi.fn(),
  list: vi.fn(),
}));
vi.mock('@erp-platform/api/client', () => ({
  createEntity: api.create,
  updateEntity: api.update,
  getEntity: vi.fn(),
  listEntities: api.list,
  callErpFunction: api.call,
}));
beforeEach(() => vi.resetAllMocks());

describe('parked cart server identity', () => {
  it('sends the persisted client identity when creating the remote cart', async () => {
    await createServerParkedOrder({
      id: 'stable-cart',
      registerId: 'register',
      sessionId: 'session',
      name: 'Order',
      total: 10,
      cart: [{ productId: 'product', quantity: 1 }],
    });
    expect(api.create).toHaveBeenCalledWith(
      'ParkedOrder',
      expect.objectContaining({ id: 'stable-cart', status: 'parked' }),
    );
  });

  it('writes the order context only for an order that has one, and reads it back in the list', async () => {
    const order = {
      id: 'stable-cart',
      registerId: 'register',
      sessionId: 'session',
      name: 'Table 4',
      total: 10,
      cart: [{ productId: 'product', quantity: 1 }],
    };
    const orderContext = { table: { label: 'Table 4', guestCount: 2 }, ticketIds: ['kt-1'] };
    await createServerParkedOrder({ ...order, orderContext });
    expect(api.create.mock.calls[0]?.[1]).toMatchObject({ order_context: orderContext });
    await createServerParkedOrder(order);
    expect(api.create.mock.calls[1]?.[1]).not.toHaveProperty('order_context');

    api.list.mockResolvedValue({ items: [] });
    await listServerParkedOrders('register');
    expect(api.list.mock.calls[0]?.[1].fields).toContain('order_context');
  });

  it('recalls only the verified server revision', async () => {
    await markServerParkedOrderRecalled('stable-cart', 'register', 'revision');
    expect(api.update).toHaveBeenCalledWith(
      'ParkedOrder',
      'stable-cart',
      expect.objectContaining({ status: 'retrieved', recalled_by_register_id: 'register' }),
      'revision',
    );
  });

  it('keeps a discarded identity occupied against delayed create requests', async () => {
    api.update.mockResolvedValue({ id: 'stable-cart', status: 'voided' });
    await deleteServerParkedOrder('stable-cart', 'revision');
    expect(api.update).toHaveBeenCalledWith(
      'ParkedOrder',
      'stable-cart',
      { status: 'voided' },
      'revision',
    );
  });

  it('rejects an unacknowledged discard', async () => {
    api.update.mockResolvedValue({ id: 'stable-cart', status: 'parked' });
    await expect(deleteServerParkedOrder('stable-cart', 'revision')).rejects.toThrow(
      'did not confirm the discard',
    );
  });

  it('forwards bilingual language on previewReceipt and printReceipt', async () => {
    api.call.mockResolvedValue({ html: '<div>ok</div>', receipt_type: '', copy_number: 0 });
    await previewReceipt('sale-1', undefined, 'bilingual');
    expect(api.call).toHaveBeenCalledWith(
      'getSaleReceipt',
      { sale_id: 'sale-1', language: 'bilingual' },
      undefined,
    );
    await printReceipt('sale-1', 'bilingual');
    expect(api.call).toHaveBeenCalledWith('printSaleReceipt', {
      sale_id: 'sale-1',
      language: 'bilingual',
    });
  });
});
