import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

export function useVariantGeneratorData(productId: string) {
  const product = useErpResource(
    productId ? `entity:Product:catalog-generate:${productId}` : null,
    async (signal) =>
      (
        await listEntities('Product', {
          size: 1,
          filter: { id: productId },
          fields: ['id', 'name', 'sku', 'price', 'product_type', 'updated_at'],
          signal,
        })
      ).items[0] ?? null,
  );
  const variants = useErpResource(
    productId ? `entity:ProductVariant:catalog-generate:${productId}` : null,
    (signal) =>
      listEntities('ProductVariant', {
        size: 500,
        filter: { product_id: productId },
        fields: ['id', 'name', 'attributes'],
        signal,
      }),
  );
  const attributes = useErpResource('entity:ProductAttribute:catalog-generate', (signal) =>
    listEntities('ProductAttribute', {
      size: 100,
      sort: 'name',
      filter: { is_active: true },
      fields: ['id', 'attribute_name', 'use_in_variants', 'values', 'display_order'],
      signal,
    }),
  );
  return { product, variants, attributes };
}
