import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import type { ErpRecord } from './entity';
import { formatQuantity } from './format';
import { num, str } from './supplyStock';

/** A unit an item can be entered in, and how many of the item's own unit one holds. */
export interface ItemUnit {
  readonly name: string;
  readonly units: number;
  /** A pack of the item, rather than a measure of the same kind (a dozen, a gram). */
  readonly pack?: boolean | undefined;
  readonly barcode?: string | undefined;
}

interface ItemUnits {
  readonly product_id: string;
  readonly product_variant_id?: string | undefined;
  /** The unit the item is stocked in. */
  readonly unit?: string | undefined;
  readonly units: readonly ItemUnit[];
}

interface UnitItem {
  readonly product: string;
  readonly variant?: string | undefined;
}

const MAX_ITEMS = 500;
const keyOf = (product: string, variant = '') => `${product}|${variant}`;

/** Stock is kept to four decimals of the item's own unit. */
export const unitsIn = (packs: number, size: number): number =>
  Math.round((packs * size + Number.EPSILON) * 10_000) / 10_000;

/** "Case of 12"; a unit that holds less than one ("Gram") by its name. */
export const packLabel = (unit: Pick<ItemUnit, 'name' | 'units'>): string =>
  unit.units > 1 ? `${unit.name} of ${formatQuantity(unit.units)}` : unit.name;

/** A typed price for one of `from`, for one of `to` instead; what is not a price stays as typed. */
export function priceIn(price: string, from: ItemUnit | null, to: ItemUnit | null): string {
  const value = Number(price);
  if (!price.trim() || !Number.isFinite(value)) return price;
  return String(Math.round((value / (from?.units ?? 1)) * (to?.units ?? 1) * 10_000) / 10_000);
}

/** The packs a saved line was entered in, or null for a line by the unit. */
export function packsOfLine(
  line: ErpRecord,
): { readonly unit: ItemUnit; readonly count: number; readonly price: number } | null {
  const count = num(line['pack_quantity']);
  const units = num(line['units_per_pack']);
  const name = str(line['unit_of_measure']);
  if (!(count > 0) || !(units > 0) || !name) return null;
  return { unit: { name, units }, count, price: num(line['pack_price']) };
}

/** A pack in a product's catalog row, with the price one sells at when it has its own. */
export interface CatalogPack extends ItemUnit {
  readonly price: number;
}

const objectOf = (raw: unknown): Readonly<Record<string, unknown>> => {
  if (typeof raw === 'string' && raw.trim().startsWith('{')) {
    try {
      return objectOf(JSON.parse(raw));
    } catch {
      return {};
    }
  }
  return raw && typeof raw === 'object' && !Array.isArray(raw)
    ? (raw as Record<string, unknown>)
    : {};
};

const rowsOf = (raw: unknown): readonly Readonly<Record<string, unknown>>[] => {
  if (typeof raw === 'string' && raw.trim().startsWith('[')) {
    try {
      return rowsOf(JSON.parse(raw));
    } catch {
      return [];
    }
  }
  return Array.isArray(raw) ? raw.map(objectOf) : [];
};

/** The packs of a product, the variant's own first, as the server reads them (`catalogrow.Packs`). */
export function catalogPacks(
  product: ErpRecord | null | undefined,
  variant?: ErpRecord | null | undefined,
): readonly CatalogPack[] {
  const found = new Map<string, CatalogPack>();
  for (const row of [variant, product]) {
    if (!row) continue;
    const packaging = objectOf(row['packaging']);
    const lists = [
      row['additional_packages'],
      packaging['additional_packages'],
      packaging['inner_packages'],
    ];
    for (const pack of [packaging, ...lists.flatMap(rowsOf)]) {
      const name = str(pack['package_name'] ?? pack['name']);
      const units = num(pack['units_per_package']);
      if (!name || !(units > 0) || found.has(name.toLowerCase())) continue;
      found.set(name.toLowerCase(), {
        name,
        units,
        pack: true,
        barcode: str(pack['package_barcode'] ?? pack['barcode']),
        price: Math.max(0, num(pack['package_price'] ?? pack['price'])),
      });
    }
  }
  return [...found.values()];
}

/**
 * What a line entered as `count` of `unit` sends: the pack, how many, and what
 * that comes to, so the server can refuse a pack that changed since the page
 * was opened. Without a unit it is a quantity of the item's own.
 */
export const packValues = (count: number, unit: ItemUnit | null): Record<string, unknown> =>
  unit
    ? { unit_of_measure: unit.name, pack_quantity: count, quantity: unitsIn(count, unit.units) }
    : { quantity: count };

/**
 * The units each item can be entered in. A failed read leaves only the item's
 * own unit, which is always right.
 */
export function useItemUnits(items: readonly UnitItem[]) {
  const wanted = [
    ...new Map(
      items.filter((i) => i.product).map((i) => [keyOf(i.product, i.variant), i] as const),
    ).entries(),
  ]
    .sort(([a], [b]) => a.localeCompare(b))
    .slice(0, MAX_ITEMS)
    .map(([, item]) => item);
  const read = useErpResource(
    wanted.length
      ? `entity:Product:units:${wanted.map((i) => keyOf(i.product, i.variant)).join(',')}`
      : null,
    async (signal) => {
      const answer = await callErpFunction<{ items?: readonly ItemUnits[] } | null>(
        'getItemUnits',
        {
          items: wanted.map((i) => ({
            product_id: i.product,
            ...(i.variant ? { product_variant_id: i.variant } : {}),
          })),
        },
        signal,
      );
      return new Map(
        (answer?.items ?? []).map((i) => [keyOf(i.product_id, i.product_variant_id), i]),
      );
    },
    { keepPrevious: 'item-units' },
  );
  const of = (product: string, variant = '') => read.data?.get(keyOf(product, variant));
  return {
    unitsOf: (product: string, variant?: string): readonly ItemUnit[] =>
      of(product, variant)?.units ?? [],
    ownUnitOf: (product: string, variant?: string): string => of(product, variant)?.unit ?? '',
    unitOf: (product: string, variant: string | undefined, name: string): ItemUnit | null =>
      (name && of(product, variant)?.units.find((u) => u.name === name)) || null,
  };
}
