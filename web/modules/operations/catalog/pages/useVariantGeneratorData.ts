import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { collectPages } from '@erp/kit/collectPages';

export async function readExistingVariants(productId: string, signal: AbortSignal) {
  let total: number | undefined;
  let changed = false;
  let hasMore = false;
  const result = await collectPages(
    async (page, size) => {
      const response = await listEntities('ProductVariant', {
        page,
        size,
        sort: 'id',
        filter: { product_id: productId },
        fields: ['id', 'attributes'],
        signal,
      });
      total ??= response.total;
      if (total !== response.total || response.page !== page) changed = true;
      hasMore = response.hasMore;
      return response;
    },
    { maxPages: Infinity },
  );
  const ids = new Set(result.items.map((item) => item.id));
  return {
    ...result,
    truncated: result.truncated || changed || hasMore || ids.size !== total || ids.has(undefined),
  };
}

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
    (signal) => readExistingVariants(productId, signal),
  );
  const attributes = useErpResource('entity:ProductAttribute:catalog-generate', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('ProductAttribute', {
          page,
          size,
          sort: 'attribute_name',
          filter: { is_active: true },
          fields: ['id', 'attribute_name', 'use_in_variants', 'values', 'display_order'],
          signal,
        }),
      { size: 200, maxPages: Infinity },
    ),
  );
  return { product, variants, attributes };
}
