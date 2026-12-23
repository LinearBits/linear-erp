import { catalogPacks } from '@erp/kit/itemUnits';
import type { ErpRecord } from '@erp/kit/entity';

/** A pack sold at a price of its own: from `units` pieces, each costs its share of `price`. */
export interface PackTier {
  readonly units: number;
  readonly price: number;
}

/** The priced packs of a product or its variant; the variant's own replace the product's. */
export function packTiersOf(product: ErpRecord, variant: ErpRecord | null): readonly PackTier[] {
  const priced = (row: ErpRecord | null) =>
    catalogPacks(row).flatMap(({ units, price }) => (price > 0 ? [{ units, price }] : []));
  const own = priced(variant);
  return own.length > 0 ? own : priced(product);
}

/** The largest priced pack a quantity reaches, as the server picks it. */
export function reachedTier(
  tiers: readonly PackTier[] | undefined,
  quantity: number,
): PackTier | null {
  let best: PackTier | null = null;
  for (const tier of tiers ?? []) {
    if (tier.units <= quantity && (!best || tier.units > best.units)) best = tier;
  }
  return best;
}

/** Tiers read back from a parked sale. */
export function parsePackTiers(raw: unknown): readonly PackTier[] | undefined {
  if (!Array.isArray(raw)) return undefined;
  const tiers = raw.flatMap((row: unknown) => {
    const { units, price } = (row ?? {}) as Partial<Record<'units' | 'price', unknown>>;
    return typeof units === 'number' && units > 0 && typeof price === 'number' && price > 0
      ? [{ units, price }]
      : [];
  });
  return tiers.length > 0 ? tiers : undefined;
}
