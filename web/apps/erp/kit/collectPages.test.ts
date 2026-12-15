import { describe, expect, it } from 'vitest';
import { collectPages } from './collectPages';

function source(count: number) {
  const all = Array.from({ length: count }, (_, i) => i);
  const calls: number[] = [];
  const fetchPage = async (page: number, size: number) => {
    calls.push(page);
    return { items: all.slice((page - 1) * size, page * size), total: count };
  };
  return { fetchPage, calls };
}

describe('collectPages', () => {
  it('stops at the last short page', async () => {
    const { fetchPage, calls } = source(450);
    const result = await collectPages(fetchPage, { size: 200, maxPages: 5 });
    expect(result.items).toHaveLength(450);
    expect(result.truncated).toBe(false);
    expect(calls).toEqual([1, 2, 3]);
  });

  it('stops when a full page reaches the total', async () => {
    const { fetchPage, calls } = source(400);
    const result = await collectPages(fetchPage, { size: 200, maxPages: 5 });
    expect(result.items).toHaveLength(400);
    expect(calls).toEqual([1, 2]);
  });

  it('reports a sample when the cap cuts the list short', async () => {
    const { fetchPage } = source(1000);
    const result = await collectPages(fetchPage, { size: 200, maxPages: 2 });
    expect(result.items).toHaveLength(400);
    expect(result.total).toBe(1000);
    expect(result.truncated).toBe(true);
  });

  it('never asks for more than 200 rows a page', async () => {
    const sizes: number[] = [];
    await collectPages(
      async (_page, size) => {
        sizes.push(size);
        return { items: [], total: 0 };
      },
      { size: 1000 },
    );
    expect(sizes).toEqual([200]);
  });

  it('reads on at the server cap when it serves smaller pages', async () => {
    const all = Array.from({ length: 250 }, (_, i) => i);
    const asked: number[] = [];
    const result = await collectPages(
      async (page, size) => {
        asked.push(size);
        const served = Math.min(size, 100);
        return { items: all.slice((page - 1) * served, page * served), total: all.length };
      },
      { size: 200, maxPages: 5 },
    );
    expect(result.items).toEqual(all);
    expect(result.truncated).toBe(false);
    expect(asked).toEqual([200, 100, 100]);
  });

  it('clips a smaller server page that crosses the row budget', async () => {
    const all = Array.from({ length: 300 }, (_, i) => i);
    const result = await collectPages(
      async (page, size) => {
        const served = Math.min(size, 75);
        return { items: all.slice((page - 1) * served, page * served), total: all.length };
      },
      { size: 200, maxPages: 1 },
    );
    expect(result).toEqual({ items: all.slice(0, 200), total: 300, truncated: true });
  });

  it('reports an incomplete read when an empty page contradicts the total', async () => {
    const fetchPage = async (page: number) => ({
      items: page === 1 ? [1, 2] : [],
      total: 4,
    });
    await expect(collectPages(fetchPage, { size: 2 })).resolves.toEqual({
      items: [1, 2],
      total: 4,
      truncated: true,
    });
  });
});
