import { num } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

/** The product's (or variant's) cost price, offered as the line's default unit cost. */
export function useDefaultCost(productId: string, variantId: string): number | null {
  const record = useErpResource(
    productId ? `entity:Product:cost:${productId}:${variantId}` : null,
    async (signal) => {
      const entity = variantId ? 'ProductVariant' : 'Product';
      const page = await listEntities(entity, {
        size: 1,
        filter: { id: variantId || productId },
        fields: ['id', 'cost_price'],
        signal,
      });
      return page.items[0] ?? null;
    },
  );
  const cost = record.data ? num(record.data['cost_price']) : 0;
  return cost > 0 ? cost : null;
}
