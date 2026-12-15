import { afterEach, describe, expect, it, vi } from 'vitest';

const listEntities = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ listEntities }));

import { listSerialMovements, TRACE_PAGES } from './serialTraceReads';

afterEach(() => listEntities.mockReset());

const fullPage = (total: number) => ({
  items: Array.from({ length: 200 }, (_, i) => ({ id: `m${i}`, serial_number: 'SN-10' })),
  total,
});

describe('the movements of one serial', () => {
  it('asks the server for the movements naming the serial, not the newest of its product', async () => {
    listEntities.mockResolvedValue({ items: [], total: 0, hasMore: false });
    await listSerialMovements('p1', 'SN-7');
    expect(listEntities).toHaveBeenCalledWith(
      'StockMovement',
      expect.objectContaining({
        filter: { product_id: 'p1' },
        q: 'SN-7',
        searchFields: ['serial_number'],
      }),
    );
  });

  it('reads past the first page, so a short serial keeps the history longer ones crowd out', async () => {
    const own = { id: 'old', serial_number: 'SN-1' };
    listEntities
      .mockResolvedValueOnce(fullPage(401))
      .mockResolvedValueOnce(fullPage(401))
      .mockResolvedValueOnce({ items: [own], total: 401 });
    const { signal } = new AbortController();
    const read = await listSerialMovements('p1', 'SN-1', signal);
    expect(read.items).toHaveLength(401);
    expect(read.items.at(-1)).toEqual(own);
    expect(read.truncated).toBe(false);
    expect(listEntities).toHaveBeenLastCalledWith(
      'StockMovement',
      expect.objectContaining({ page: 3, size: 200, sort: '-moved_at', q: 'SN-1', signal }),
    );
  });

  it('stops at its page cap and says the read was cut short', async () => {
    listEntities.mockResolvedValue(fullPage(1_000_000));
    const read = await listSerialMovements('p1', 'SN-1');
    expect(listEntities).toHaveBeenCalledTimes(TRACE_PAGES);
    expect(read.truncated).toBe(true);
  });
});
