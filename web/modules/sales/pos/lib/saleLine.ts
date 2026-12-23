import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { requiredAge } from './ageCheck';
import type { CartLine } from './cart';
import { taxSettingsOf } from './checkout';
import { tracksOf } from './lineTracking';
import { measuredUnit } from './measured';
import { packTiersOf } from './packTiers';

const catalogPrice = (raw: unknown): number | undefined => {
  if (raw == null || String(raw).trim() === '') return undefined;
  const price = Number(raw);
  return Number.isFinite(price) && price >= 0 ? price : undefined;
};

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
  serial,
}: {
  readonly product: ErpRecord;
  readonly variant: ErpRecord | null;
  readonly quantity?: number | undefined;
  /** The serial number scanned: the unit the line takes. */
  readonly serial?: string | undefined;
}): CartLine {
  const productId = String(product.id ?? '');
  const variantId = typeof variant?.id === 'string' ? variant.id : undefined;
  const rawCat = product['category_id'];
  const categoryId = typeof rawCat === 'string' && rawCat.trim() ? rawCat.trim() : undefined;
  const unit = measuredUnit(product['unit_of_measure'])?.id;
  const listPrice = catalogPrice(variant?.['price']) ?? catalogPrice(product['price']);
  const packTiers = packTiersOf(product, variant);
  const minAge = requiredAge(product);
  const tracks = tracksOf(product, variant);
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
    ...(listPrice !== undefined ? { listPrice } : {}),
    ...(packTiers.length > 0 ? { packTiers } : {}),
    ...(minAge ? { minAge } : {}),
    ...(tracks ? { tracks } : {}),
    ...(tracks === 'serial' && serial ? { picks: { serials: [serial], batches: null } } : {}),
    tax: taxSettingsOf(variant) ?? taxSettingsOf(product),
  };
}
