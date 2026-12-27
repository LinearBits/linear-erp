import { describe, expect, it, vi } from 'vitest';
import { evaluateCartPromotions } from './cartPromotions';

const api = vi.hoisted(() => ({ call: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: api.call }));

describe('evaluateCartPromotions', () => {
  it('reads how much of the promotions the server places on each line', async () => {
    api.call.mockResolvedValueOnce({
      total_discount: 47,
      applied_promotions: [
        {
          promotion_id: 'feet',
          discount: 7,
          lines: [
            { index: 0, discount: 6 },
            { index: 2, discount: 1 },
          ],
        },
        {
          promotion_id: 'shirts',
          discount: 40,
          lines: [
            { index: 1, discount: 40 },
            { index: 9, discount: 5 },
          ],
        },
      ],
    });
    const res = await evaluateCartPromotions({
      total: 150,
      items: [
        { productId: 'shoes', quantity: 1, unitPrice: 60 },
        { productId: 'shirt', quantity: 2, unitPrice: 40 },
        { productId: 'socks', quantity: 1, unitPrice: 10 },
      ],
    });
    expect(res.lineDiscounts).toEqual([6, 40, 1]);
    expect(res.totalDiscount).toBe(47);
  });
});
