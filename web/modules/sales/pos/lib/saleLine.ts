import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import type { CartLine } from './cart';
import { taxSettingsOf } from './checkout';
import { measuredUnit } from './measured';

/**
 * One unit (or weighed quantity) of a product (or one of its variants) as a
 * cart line: keyed by product and variant, so the same item adds to its line
 * instead of a new one, and taxed by the variant's own settings before the
 * product's.
 */
export function cartLineOf({
  product,
  variant,
  quantity = 1,
}: {
  readonly product: ErpRecord;
  readonly variant: ErpRecord | null;
  readonly quantity?: number | undefined;
}): CartLine {
  const productId = String(product.id ?? '');
  const variantId = typeof variant?.id === 'string' ? variant.id : undefined;
  const rawCat = product['category_id'];
  const categoryId = typeof rawCat === 'string' && rawCat.trim() ? rawCat.trim() : undefined;
  const unit = measuredUnit(product['unit_of_measure'])?.id;
  return {
    key: `${productId}:${variantId ?? ''}`,
    productId,
    variantId,
    ...(categoryId ? { categoryId } : {}),
    name: variant
      ? `${pickRecordLabel(product)} · ${pickRecordLabel(variant)}`
      : pickRecordLabel(product),
    quantity: quantity > 0 ? quantity : 1,
    ...(unit ? { unit } : {}),
    tax: taxSettingsOf(variant) ?? taxSettingsOf(product),
  };
}
