import { describe, expect, it } from 'vitest';
import { isOutOfStock, lowStockKey, lowStockName, shortBy, type LowStockItem } from './lowStock';

describe('low stock items', () => {
  const item: LowStockItem = {
    product_id: 'p1',
    name: 'Widget',
    sku: 'W-1',
    on_hand: 2,
    threshold: 5,
  };

  it('names and keys an item with or without its variant', () => {
    expect(lowStockKey(item)).toBe('p1:');
    expect(lowStockName(item)).toBe('Widget');
    const variant = { ...item, variant_id: 'v1', variant_name: 'Blue' };
    expect(lowStockKey(variant)).toBe('p1:v1');
    expect(lowStockName(variant)).toBe('Widget · Blue');
  });

  it('reads how short an item is and whether it is out', () => {
    expect(shortBy(item)).toBe(3);
    expect(isOutOfStock(item)).toBe(false);
    expect(shortBy({ ...item, on_hand: 9 })).toBe(0);
    expect(isOutOfStock({ ...item, on_hand: 0 })).toBe(true);
    expect(isOutOfStock({ ...item, on_hand: -1 })).toBe(true);
  });
});
