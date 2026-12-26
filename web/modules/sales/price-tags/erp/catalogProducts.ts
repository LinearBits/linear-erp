import type { ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { CURRENCIES } from '../lib/pricing';
import type { CurrencyCode, Product, UnitOfMeasure } from '../lib/types';

/** Columns the import reads from the Catalog's `Product` entity. */
export const CATALOG_PRODUCT_FIELDS = [
  'id',
  'name',
  'sku',
  'barcode',
  'price',
  'product_type',
  'category_id',
  'brand_id',
  'unit_of_measure',
  'is_active',
  'available_in_pos',
] as const;

/** Columns read from `ProductVariant` for products that have variants. */
export const CATALOG_VARIANT_FIELDS = [
  'id',
  'product_id',
  'name',
  'sku',
  'barcode',
  'price',
  'price_extra',
  'pricing_mode',
  'is_active',
  'archived',
] as const;

export const CATALOG_SEARCH_FIELDS = ['name', 'sku', 'barcode'] as const;

/**
 * What the till sells, filtered as the POS search filters it; the list leaves
 * archived products out on its own.
 */
export const CATALOG_TILL_FILTER = { is_active: true, available_in_pos: true } as const;

/** The most rows one "import everything" run reads. */
export const CATALOG_IMPORT_CAP = 1000;

/** A Catalog product and the variants it prints as, when it has any. */
export interface CatalogEntry {
  readonly product: ErpRecord;
  readonly variants: readonly ErpRecord[];
}

/** Category and brand names by id, for the text fields tags print. */
export interface CatalogNames {
  readonly categories: ReadonlyMap<string, string>;
  readonly brands: ReadonlyMap<string, string>;
}

/** Stable ids, so importing again updates the same products. */
export function catalogProductId(record: ErpRecord, variant?: ErpRecord): string {
  return variant ? `erp-variant-${String(variant.id)}` : `erp-${String(record.id)}`;
}

/** Catalog product ids already in the project, counting products imported as variants. */
export function importedCatalogProducts(
  existing: Readonly<Record<string, Product>>,
): ReadonlySet<string> {
  const ids = new Set<string>();
  for (const [id, product] of Object.entries(existing)) {
    if (product.catalogProductId) ids.add(product.catalogProductId);
    else if (id.startsWith('erp-') && !id.startsWith('erp-variant-')) ids.add(id.slice(4));
  }
  return ids;
}

/** The till sells it: active, not archived and, for a product, shown in the POS. */
export function sellsAtTill(record: ErpRecord): boolean {
  return (
    record['is_active'] !== false &&
    record['archived'] !== true &&
    record['available_in_pos'] !== false
  );
}

/** The products the till sells, and how many others were left out. */
export function tillProducts(records: readonly ErpRecord[]): {
  products: ErpRecord[];
  skipped: number;
} {
  const products = records.filter(sellsAtTill);
  return { products, skipped: records.length - products.length };
}

export function hasVariants(product: ErpRecord): boolean {
  return str(product['product_type']) === 'variant';
}

/** A variant's selling price under its pricing mode. */
export function variantPrice(product: ErpRecord, variant: ErpRecord): number {
  const base = num(product['price']);
  switch (str(variant['pricing_mode'])) {
    case 'extra':
      return Math.max(0, base + num(variant['price_extra']));
    case 'fixed': {
      const fixed = num(variant['price']);
      return fixed > 0 ? fixed : base;
    }
    default:
      return base;
  }
}

/**
 * A decimal Catalog amount in the project currency's integer minor units,
 * rounded half up as the POS rounds it. The product is cut to 15 significant
 * digits first: 1.005 × 100 is 100.49999999999999 in binary floating point,
 * which would print 1.00 for a price the till charges 1.01.
 */
export function toMinor(amount: number, currency: CurrencyCode): number {
  if (!Number.isFinite(amount)) return 0;
  const factor = 10 ** CURRENCIES[currency].minorUnits;
  return Math.round(Number((amount * factor).toPrecision(15)));
}

const UNIT_ALIASES: Record<string, UnitOfMeasure> = {
  kg: 'kg',
  kgs: 'kg',
  kilogram: 'kg',
  kilograms: 'kg',
  g: 'g',
  gram: 'g',
  grams: 'g',
  l: 'l',
  litre: 'l',
  liter: 'l',
  litres: 'l',
  liters: 'l',
  ml: 'ml',
  pc: 'pc',
  pcs: 'pc',
  piece: 'pc',
  pieces: 'pc',
  each: 'pc',
  ea: 'pc',
  unit: 'pc',
  units: 'pc',
  pack: 'pack',
  pk: 'pack',
  m: 'm',
  metre: 'm',
  meter: 'm',
};

/** The Catalog's free-text unit as one the tags understand, if it is one. */
export function catalogUnit(raw: unknown): UnitOfMeasure | undefined {
  return UNIT_ALIASES[str(raw).toLowerCase()];
}

function textOrUndefined(value: unknown): string | undefined {
  const text = str(value);
  return text === '' ? undefined : text;
}

/** One tag product's Catalog source: a product, or one of its active variants. */
export interface CatalogRow {
  readonly product: ErpRecord;
  readonly variant?: ErpRecord | undefined;
}

/** The rows entries print as: one per active variant of a product that has them, else the product. */
export function catalogRows(entries: readonly CatalogEntry[]): CatalogRow[] {
  return entries.flatMap(({ product, variants }) => {
    const active = variants.filter(sellsAtTill);
    return hasVariants(product) && active.length > 0
      ? active.map((variant) => ({ product, variant }))
      : [{ product }];
  });
}

/** The name a tag prints for a Catalog row. */
export function catalogRowName({ product, variant }: CatalogRow): string {
  const productName = str(product['name']) || 'Untitled product';
  const variantName = variant ? str(variant['name']) : '';
  return variantName ? `${productName} — ${variantName}` : productName;
}

function catalogFields(
  product: ErpRecord,
  variant: ErpRecord | undefined,
  names: CatalogNames,
  currency: CurrencyCode,
  tillPrice: number | undefined,
): Pick<
  Product,
  'name' | 'price' | 'sku' | 'barcode' | 'category' | 'brand' | 'unit' | 'catalogProductId'
> {
  const catalogPrice = variant ? variantPrice(product, variant) : num(product['price']);
  return {
    name: catalogRowName({ product, variant }),
    price: toMinor(tillPrice ?? catalogPrice, currency),
    sku: textOrUndefined(variant?.['sku']) ?? textOrUndefined(product['sku']),
    barcode:
      textOrUndefined(variant?.['barcode']) ??
      (variant ? undefined : textOrUndefined(product['barcode'])),
    category: names.categories.get(str(product['category_id'])),
    brand: names.brands.get(str(product['brand_id'])),
    unit: catalogUnit(product['unit_of_measure']),
    catalogProductId: variant ? String(product.id) : undefined,
  };
}

function withoutUndefined<T extends object>(value: T): T {
  return Object.fromEntries(Object.entries(value).filter(([, field]) => field !== undefined)) as T;
}

/**
 * The fields the Catalog now leaves empty. A category or brand whose name
 * could not be read, or a unit the tags cannot print, is not one of them.
 */
function emptiedInCatalog(product: ErpRecord, variant: ErpRecord | undefined): Set<string> {
  const emptied = new Set<string>();
  const own = variant ?? product;
  if (str(own['sku']) === '' && str(product['sku']) === '') emptied.add('sku');
  if (str(own['barcode']) === '') emptied.add('barcode');
  if (str(product['category_id']) === '') emptied.add('category');
  if (str(product['brand_id']) === '') emptied.add('brand');
  if (str(product['unit_of_measure']) === '') emptied.add('unit');
  return emptied;
}

function refreshed(previous: Product, product: ErpRecord, variant: ErpRecord | undefined): Product {
  const emptied = emptiedInCatalog(product, variant);
  return Object.fromEntries(
    Object.entries(previous).filter(([field]) => !emptied.has(field)),
  ) as unknown as Product;
}

export interface CatalogImport {
  readonly products: Product[];
  readonly added: number;
  readonly updated: number;
}

/**
 * Tag products for Catalog entries: one per product, or one per active
 * variant when the product has variants. Importing again refreshes the
 * Catalog's fields (name, price, codes, category, brand, unit), clears those
 * the Catalog has emptied, and keeps what was set here: photos, offers,
 * Arabic names, notes, copies. A row's till price, by tag product id, is the
 * price it prints; without one it prints the Catalog price.
 */
export function productsFromCatalog(
  entries: readonly CatalogEntry[],
  names: CatalogNames,
  currency: CurrencyCode,
  existing: Readonly<Record<string, Product>>,
  tillPrices?: ReadonlyMap<string, number>,
): CatalogImport {
  const products: Product[] = [];
  let added = 0;
  let updated = 0;
  for (const { product, variant } of catalogRows(entries)) {
    const id = catalogProductId(product, variant);
    const tillPrice = tillPrices?.get(id);
    const fields = withoutUndefined(catalogFields(product, variant, names, currency, tillPrice));
    const previous = existing[id];
    if (previous) updated += 1;
    else added += 1;
    products.push(
      previous ? { ...refreshed(previous, product, variant), ...fields, id } : { id, ...fields },
    );
  }
  return { products, added, updated };
}

/** Why an import printed fewer products than were picked or listed. */
export function catalogSkippedNote(skipped: number): string {
  return `Skipped ${countOf(skipped, 'product')} the till does not sell (inactive, archived or hidden from the POS).`;
}

/** The line the products panel shows (with Undo) after an import. */
export function catalogImportNotice({
  added,
  updated,
  skipped = 0,
}: Pick<CatalogImport, 'added' | 'updated'> & { skipped?: number }): string {
  const done =
    added > 0 && updated > 0
      ? `Added ${countOf(added, 'product')} and updated ${countOf(updated, 'product')} from the Catalog.`
      : updated > 0
        ? `Updated ${countOf(updated, 'product')} from the Catalog.`
        : `Imported ${countOf(added, 'product')} from the Catalog.`;
  return skipped > 0 ? `${done} ${catalogSkippedNote(skipped)}` : done;
}

/** The workspace currency when the tags can print it, else null. */
export function supportedCurrency(code: string | undefined): CurrencyCode | null {
  const upper = (code ?? '').toUpperCase();
  return upper in CURRENCIES ? (upper as CurrencyCode) : null;
}

export interface CatalogCurrencyNote {
  readonly text: string;
  /** The project currency that matches the Catalog's, when the tags can print it. */
  readonly switchTo: CurrencyCode | null;
}

/**
 * What the import dialog says when the Catalog's currency is not the
 * project's. Switching after importing is not the same: a dinar price such as
 * 1.255 imported into a two-decimal project is kept as 1.26 and stays 1.260
 * when the project then moves to dinars, so the switch is offered first.
 */
export function catalogCurrencyNote(
  workspaceCurrency: string | undefined,
  projectCurrency: CurrencyCode,
): CatalogCurrencyNote | null {
  const code = (workspaceCurrency ?? '').toUpperCase();
  if (code === '' || code === projectCurrency) return null;
  const switchTo = supportedCurrency(code);
  return switchTo
    ? {
        text: `Catalog prices are in ${code}; this project prints ${projectCurrency}. Switch the project to ${code} before importing so every price prints as the Catalog has it.`,
        switchTo,
      }
    : {
        text: `Catalog prices are in ${code}; they import as ${projectCurrency} amounts.`,
        switchTo: null,
      };
}
