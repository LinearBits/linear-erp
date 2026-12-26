import { describe, expect, it } from 'vitest';
import { productView } from './ProductCard';

describe('catalog product view', () => {
  it('reads a product record once for its card and row', () => {
    const view = productView(
      {
        id: 'p7',
        name: 'Tee',
        sku: 'TEE',
        price: '19.5',
        is_active: false,
        product_type: 'variant',
        track_inventory: true,
        reorder_level: 3,
        unit_of_measure: 'pcs',
      },
      'Shirts',
    );
    expect(view).toMatchObject({
      id: 'p7',
      name: 'Tee',
      active: false,
      typeLabel: 'Has variants',
      categoryName: 'Shirts',
      price: 19.5,
      stocked: true,
      reorderLevel: 3,
    });
  });

  it('names an unnamed product and hides the standard type', () => {
    const view = productView({ id: 'a', product_type: 'standard' }, undefined);
    expect(view.name).toBe('Unnamed product');
    expect(view.typeLabel).toBe('');
    expect(view.active).toBe(true);
    expect(view.categoryName).toBe('');
    expect(productView({ id: 'b', product_type: 'service' }, undefined).stocked).toBe(false);
  });
});
