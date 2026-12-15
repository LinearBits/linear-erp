import { afterEach, describe, expect, it, vi } from 'vitest';

const listEntities = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ listEntities, fetchEntitiesById: vi.fn() }));

import { dayOf, latestShown, readProductLevels, readProductVariants } from './ProductDetailParts';

const medium = new Intl.DateTimeFormat(undefined, { timeZone: 'UTC', dateStyle: 'medium' });
const nov18 = medium.format(new Date('2026-11-18T00:00:00Z'));

afterEach(() => listEntities.mockReset());

describe('product detail helpers', () => {
  it('shows a plain day as it is and a timestamp on the local calendar day', () => {
    expect(dayOf('2026-11-18')).toBe(nov18);
    expect(dayOf(new Date(2026, 10, 18, 12).toISOString())).toBe(nov18);
    expect(dayOf(new Date(2026, 10, 18, 23, 30).toISOString())).toBe(nov18);
    expect(dayOf('')).toBe('—');
    expect(dayOf('soon')).toBe('—');
  });

  it('notes how many of a capped list are shown', () => {
    expect(latestShown(8)).toBe('The latest 8 are shown');
    expect(latestShown(1)).toBe('Only the latest is shown');
  });

  it('reads every stock level and variant of a product, past the first 200', async () => {
    const rows = (prefix: string, from: number, count: number) =>
      Array.from({ length: count }, (_, i) => ({ id: `${prefix}${from + i}` }));
    listEntities
      .mockResolvedValueOnce({ items: rows('l', 0, 200), total: 450 })
      .mockResolvedValueOnce({ items: rows('l', 200, 200), total: 450 })
      .mockResolvedValueOnce({ items: rows('l', 400, 50), total: 450 });
    const signal = new AbortController().signal;
    const levels = await readProductLevels('p-many', signal);
    expect(levels.items).toHaveLength(450);
    expect(levels.truncated).toBe(false);
    expect(listEntities).toHaveBeenLastCalledWith(
      'StockLevel',
      expect.objectContaining({ page: 3, size: 200, filter: { product_id: 'p-many' } }),
    );

    listEntities
      .mockResolvedValueOnce({ items: rows('v', 0, 200), total: 201 })
      .mockResolvedValueOnce({ items: rows('v', 200, 1), total: 201 });
    const variants = await readProductVariants('p-many', signal);
    expect(variants.items).toHaveLength(201);
    expect(variants.total).toBe(201);
    expect(listEntities).toHaveBeenLastCalledWith(
      'ProductVariant',
      expect.objectContaining({ page: 2, sort: 'name', filter: { product_id: 'p-many' } }),
    );
  });
});
