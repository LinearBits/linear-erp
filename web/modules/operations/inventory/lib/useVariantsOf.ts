import { collectPages } from '@erp/kit/collectPages';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

/** Every variant of a product, by name; nothing is read until there is a product. */
export function useVariantsOf(productId: string) {
  return useErpResource(productId ? `entity:ProductVariant:of:${productId}` : null, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('ProductVariant', {
          page,
          size,
          sort: 'name',
          filter: { product_id: productId },
          signal,
        }),
      { maxPages: Infinity },
    ),
  );
}
