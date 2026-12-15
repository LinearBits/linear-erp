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
    });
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
