import { collectPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { labelItemsFor, type LabelItem } from './labels';

export const LABEL_PRODUCT_FIELDS = [
  'id',
  'name',
  'sku',
  'barcode',
  'price',
  'product_type',
  'is_active',
];
const VARIANT_FIELDS = [
  'id',
  'product_id',
  'name',
  'sku',
  'barcode',
  'price',
  'price_extra',
  'pricing_mode',
];

/**
 * Products and listed variants, as label rows: a product with active variants
 * gets one row per variant whatever its type, any other product one row.
 */
export async function loadLabelItems(
  productIds: readonly string[],
  variantIds: readonly string[],
  signal?: AbortSignal,
): Promise<LabelItem[]> {
  const products = productIds.length
    ? (
        await listEntities('Product', {
          size: productIds.length,
          filter: { id: { $in: [...productIds] } },
          fields: LABEL_PRODUCT_FIELDS,
          signal,
        })
      ).items
    : [];
  const picked = products.map((p) => String(p.id));
  const [ofProducts, listed] = await Promise.all([
    picked.length
      ? collectPages(
          (page, size) =>
            listEntities('ProductVariant', {
              page,
              size,
              sort: 'name',
              filter: { product_id: { $in: picked }, is_active: true },
              fields: VARIANT_FIELDS,
              signal,
            }),
          { maxPages: Infinity },
        )
      : null,
    variantIds.length
      ? listEntities('ProductVariant', {
          size: variantIds.length,
          filter: { id: { $in: [...variantIds] } },
          fields: VARIANT_FIELDS,
          signal,
        })
      : null,
  ]);
  const known = new Set(picked);
  const parentIds = [
    ...new Set((listed?.items ?? []).map((v) => str(v['product_id'])).filter(Boolean)),
  ].filter((id) => !known.has(id));
  const parents: readonly ErpRecord[] = parentIds.length
    ? (
        await listEntities('Product', {
          size: parentIds.length,
          filter: { id: { $in: parentIds } },
          fields: LABEL_PRODUCT_FIELDS,
          signal,
        })
      ).items
    : [];
  return [
    ...labelItemsFor(products, ofProducts?.items ?? []),
    ...labelItemsFor(parents, listed?.items ?? []),
  ];
}
