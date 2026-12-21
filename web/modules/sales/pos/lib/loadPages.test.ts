import { afterEach, describe, expect, it, vi } from 'vitest';
import { loadPages, READ_PAGES } from './loadPages';

const listEntities = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ listEntities }));
afterEach(() => listEntities.mockReset());

describe('POS page collection', () => {
  it('keeps selection and cancellation when the server caps the first page', async () => {
    const all = Array.from({ length: 125 }, (_, i) => ({ id: String(i) }));
    const signal = new AbortController().signal;
    const params = { fields: ['id'], sort: 'id' };
    listEntities.mockImplementation((_entity, { page, size }) => {
      const limit = Math.min(50, size);
      return Promise.resolve({ items: all.slice((page - 1) * limit, page * limit), total: 125 });
    });
    expect(await loadPages('Sale', params, signal)).toEqual({
      rows: all,
      total: 125,
      capped: false,
    });
    expect(listEntities).toHaveBeenCalledTimes(3);
    expect(listEntities).toHaveBeenNthCalledWith(2, 'Sale', {
      ...params,
      signal,
      page: 2,
      size: 50,
      countMode: 'pending',
    });
  });

  it('counts once, then reads the other pages together, in order', async () => {
    const all = Array.from({ length: 950 }, (_, i) => ({ id: String(i) }));
    let running = 0;
    let most = 0;
    let waits = 0;
    listEntities.mockImplementation(async (_entity, { page, size, countMode }) => {
      if (running === 0) waits += 1;
      running += 1;
      most = Math.max(most, running);
      // Later pages answer first: the rows still come back in list order.
      await new Promise((resolve) => setTimeout(resolve, 20 - page));
      running -= 1;
      const items = all.slice((page - 1) * size, page * size);
      return { items, total: countMode === 'exact' ? 950 : (page - 1) * size + items.length };
    });
    const read = await loadPages('Sale', {}, new AbortController().signal);
    expect(read).toEqual({ rows: all, total: 950, capped: false });
    expect(listEntities.mock.calls.map((call) => call[1].countMode)).toEqual([
      'exact',
      ...Array.from({ length: 9 }, () => 'pending'),
    ]);
    expect(most).toBe(4);
    expect(waits).toBe(4);
  });

  it('keeps the rows and says so when a later page comes back short', async () => {
    listEntities.mockImplementation(async (_entity, { page, size }) => ({
      items: Array.from({ length: page === 2 ? 40 : size }, (_, i) => ({ id: `${page}-${i}` })),
      total: 400,
    }));
    const read = await loadPages('Sale', {}, new AbortController().signal);
    expect(read.capped).toBe(true);
    expect(read.rows).toHaveLength(140);
  });

  it('says a window past the cap is cut short, with its real total', async () => {
    listEntities.mockImplementation(async (_entity, { page, size, countMode }) => ({
      items: Array.from({ length: size }, (_, i) => ({ id: `${page}-${i}` })),
      total: countMode === 'exact' ? 2500 : page * size,
    }));
    const read = await loadPages('Sale', {}, new AbortController().signal);
    expect(read.rows).toHaveLength(1000);
    expect(read).toMatchObject({ total: 2500, capped: true });
    expect(listEntities).toHaveBeenCalledTimes(READ_PAGES);
  });

  it('marks early exhaustion and the request limit as incomplete', async () => {
    listEntities
      .mockResolvedValueOnce({ items: [{ id: '1' }], total: 2 })
      .mockResolvedValueOnce({ items: [], total: 2 });
    expect((await loadPages('Sale', {}, new AbortController().signal)).capped).toBe(true);
    listEntities
      .mockReset()
      .mockImplementation((_entity, { page }) =>
        Promise.resolve({ items: [{ id: String(page) }], total: 100 }),
      );
    expect((await loadPages('Sale', {}, new AbortController().signal)).capped).toBe(true);
    expect(listEntities).toHaveBeenCalledTimes(READ_PAGES);
  });
});
