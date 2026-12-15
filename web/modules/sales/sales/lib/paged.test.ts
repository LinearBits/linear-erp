import { describe, expect, it, vi } from 'vitest';
import { collectPages } from './paged';

const all = Array.from({ length: 125 }, (_, i) => i);
function read(page: number, size: number) {
  const limit = Math.min(50, size);
  return Promise.resolve({ items: all.slice((page - 1) * limit, page * limit), total: all.length });
}

describe('sales page collection', () => {
  it('adapts to a short first page without losing or repeating records', async () => {
    const request = vi.fn(read);
    expect(await collectPages(request, 100, 5)).toEqual({ rows: all, total: 125, capped: false });
    expect(request.mock.calls).toEqual([
      [1, 100],
      [2, 50],
      [3, 50],
    ]);
  });
  it('preserves the request budget even when the server reduces page size', async () => {
    const request = vi.fn(read);
    expect(await collectPages(request, 100, 2)).toEqual({
      rows: all.slice(0, 100),
      total: 125,
      capped: true,
    });
    expect(request).toHaveBeenCalledTimes(2);
  });
  it('keeps a later empty page incomplete even if the server lowers its total', async () => {
    const request = vi
      .fn()
      .mockResolvedValueOnce({ items: [1, 2], total: 4 })
      .mockResolvedValueOnce({ items: [], total: 2 });
    expect(await collectPages(request, 2, 5)).toEqual({ rows: [1, 2], total: 4, capped: true });
    expect(request).toHaveBeenCalledTimes(2);
  });
});
