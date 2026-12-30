import { afterEach, describe, expect, it, vi } from 'vitest';

const listEntities = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ listEntities }));

import { loadLandedReceipts } from './landedCostReads';

const signal = new AbortController().signal;
const page = (items: unknown[], total = items.length) => ({ items, total, hasMore: false });

afterEach(() => listEntities.mockReset());

describe('received deliveries and their landed costs', () => {
  it('retains active bill references and flags incomplete receipt costs', async () => {
    listEntities
      .mockResolvedValueOnce(page([{ id: 'r1' }]))
      .mockResolvedValueOnce(
        page(
          [
            {
              id: 'lc1',
              goods_receipt_id: 'r1',
              status: 'allocated',
              bill_reference: ' A-1 ',
              total_cost: 1,
            },
            {
              id: 'lc2',
              goods_receipt_id: 'r1',
              status: 'reversed',
              bill_reference: 'A-2',
              total_cost: 2,
            },
          ],
          3,
        ),
      )
      .mockResolvedValueOnce(page([], 3));
    const receipts = await loadLandedReceipts(signal);
    expect(receipts.incomplete).toBe(true);
    expect(receipts.costs.get('r1')).toEqual({ count: 1, total: 1, references: ['A-1'] });
  });

  it('asks which of the listed receipts have costs, however old the allocation is', async () => {
    listEntities.mockResolvedValueOnce(page([{ id: 'r1' }, { id: 'r2' }], 2)).mockResolvedValueOnce(
      page([
        { id: 'lc1', goods_receipt_id: 'r2', total_cost: '30.5', status: 'allocated' },
        { id: 'lc2', goods_receipt_id: 'r2', total_cost: 20, status: 'allocated' },
        { id: 'lc3', goods_receipt_id: 'r2', total_cost: 9, status: 'reversed' },
        { id: 'lc4', goods_receipt_id: 'r1', total_cost: 9, status: 'reversed' },
      ]),
    );
    const receipts = await loadLandedReceipts(signal);
    expect(receipts.items.map((r) => r.id)).toEqual(['r1', 'r2']);
    expect([...receipts.costs]).toEqual([['r2', { count: 2, total: 50.5 }]]);
    expect(listEntities).toHaveBeenLastCalledWith(
      'LandedCost',
      expect.objectContaining({ filter: { goods_receipt_id: { $in: ['r1', 'r2'] } } }),
    );
  });

  it('asks for no allocations when nothing was received', async () => {
    listEntities.mockResolvedValueOnce(page([]));
    expect(await loadLandedReceipts(signal)).toEqual({ items: [], total: 0, costs: new Map() });
    expect(listEntities).toHaveBeenCalledTimes(1);
  });
});
