import { useMemo } from 'react';
import { pickRecordLabel } from '@erp/kit/entity';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { num, text } from '../lib/documents';
import type { ItemDraft } from '../lib/priceListItems';
import type { CatalogProduct } from './PriceListItemRow';

/** The catalog name, SKU, and price of each product on the list, by product id. */
export function useCatalogProducts(current: readonly ItemDraft[]) {
  const productIds = useMemo(
    () => [...new Set(current.map((r) => r.productId).filter(Boolean))].sort(),
    [current],
  );
  const products = useErpResource(
    productIds.length ? `refs:sales-pricelist-products:${productIds.join(',')}` : null,
    async (signal) => {
      const map = new Map<string, CatalogProduct>();
      for (const product of await fetchEntitiesById('Product', productIds, signal).catch(
        () => [],
      )) {
        if (typeof product.id === 'string') {
          map.set(product.id, {
            name: pickRecordLabel(product),
            sku: text(product['sku']),
            price: num(product['price']),
          });
        }
      }
      return map as ReadonlyMap<string, CatalogProduct>;
    },
  );
  return products.data;
}
